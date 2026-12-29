package main

import (
	"fmt"
	"net"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// traceCalls are the system calls the end-to-end test's strace records:
// every program start, every socket made, connect, bind and listen, and
// every new thread or process, so each call is told apart as bunki-core's
// own or a program's it started (niwa's or koto's).
const traceCalls = "trace=execve,socket,connect,bind,listen,clone,clone3,fork,vfork"

// traceRule is what a trace of a bunki-core run is held to: the binary that
// ran, the niwa and the koto it may start, the hook socket it listens on and
// the port it was told to listen on.
type traceRule struct {
	bin, niwa, koto, hookSock, port string
}

// probeBinds are the binds Go's net package makes once, on loopback and
// port 0, to learn whether the system supports IPv6 and IPv4-mapped
// addresses. Nothing listens on them or connects through them.
var probeBinds = map[string]bool{"inet6 [::1]:0": true, "inet6 [::ffff:127.0.0.1]:0": true}

// joinResumed splits an strace log into lines, putting back together each
// call strace -f split because another thread made a call meanwhile:
// "<pid> name(... <unfinished ...>" and, later, "<pid> <... name resumed>
// ...) = 0". Without it a split call, an execve of niwa or of any other
// program, a connect or a bind, would go unread.
func joinResumed(trace string) []string {
	const unfinished = " <unfinished ...>"
	pending := map[string]string{}
	var out []string
	for _, line := range strings.Split(trace, "\n") {
		pid, _, _ := strings.Cut(line, " ")
		switch {
		case strings.HasSuffix(line, unfinished):
			pending[pid] = strings.TrimSuffix(line, unfinished)
		case resumedRe.MatchString(line):
			head, ok := pending[pid]
			if !ok {
				continue
			}
			delete(pending, pid)
			loc := resumedRe.FindStringIndex(line)
			out = append(out, head+line[loc[1]:])
		default:
			out = append(out, line)
		}
	}
	return out
}

// resumedRe matches the marker strace puts where a split call resumes.
var resumedRe = regexp.MustCompile(`<\.\.\. \w+ resumed>`)

// callRe matches one traced call: the thread id, the call's name, its
// arguments and its result.
var callRe = regexp.MustCompile(`^(\d+)\s+(\w+)\((.*)\)\s+= (-?\d+|\?)`)

// spawnRe names the calls that make a thread or a process.
var spawnRe = regexp.MustCompile(`^(clone|clone3|fork|vfork)$`)

// call is one traced call.
type call struct {
	tid    string
	name   string
	args   string
	result string
	line   string
}

// parseCalls reads the calls in a joined trace, in order.
func parseCalls(lines []string) []call {
	var out []call
	for _, line := range lines {
		m := callRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		out = append(out, call{tid: m[1], name: m[2], args: m[3], result: m[4], line: line})
	}
	return out
}

// owners works out whose each thread is: niwa's or koto's once it, or the
// thread or process that made it, ran that program, and otherwise
// bunki-core's, the binary strace started. A thread's parent comes from the
// result of the clone, fork or vfork that made it, wherever in the trace
// that result is.
func owners(calls []call, programs map[string]string) func(tid string) string {
	parent := map[string]string{}
	ran := map[string]string{}
	for _, c := range calls {
		if spawnRe.MatchString(c.name) && c.result != "?" && !strings.HasPrefix(c.result, "-") {
			parent[c.result] = c.tid
		}
		if c.name == "execve" {
			if path, _, ok := parseExecve(c.line); ok && programs[path] != "" {
				ran[c.tid] = programs[path]
			}
		}
	}
	return func(tid string) string {
		for seen := 0; tid != "" && seen < 1<<16; seen++ {
			if name := ran[tid]; name != "" {
				return name
			}
			tid = parent[tid]
		}
		return "core"
	}
}

// sockaddr reads the address a bind or connect names, as
// "unix <path>", "inet <ip:port>" or "inet6 [<ip>]:<port>"; anything else
// is returned as strace printed it.
func sockaddr(args string) string {
	_, rest, ok := strings.Cut(args, ", {")
	if !ok {
		return args
	}
	rest, _, _ = strings.Cut(rest, "}")
	switch {
	case strings.Contains(rest, "sa_family=AF_UNIX"):
		if m := sunPathRe.FindStringSubmatch(rest); m != nil {
			p, err := strconv.Unquote(`"` + m[1] + `"`)
			if err != nil {
				p = m[1]
			}
			return "unix " + p
		}
	case strings.Contains(rest, "sa_family=AF_INET6"):
		ip, port := inet6Re.FindStringSubmatch(rest), portRe.FindStringSubmatch(rest)
		if ip != nil && port != nil {
			return "inet6 " + net.JoinHostPort(ip[1], port[1])
		}
	case strings.Contains(rest, "sa_family=AF_INET"):
		ip, port := inetRe.FindStringSubmatch(rest), portRe.FindStringSubmatch(rest)
		if ip != nil && port != nil {
			return "inet " + net.JoinHostPort(ip[1], port[1])
		}
	}
	return rest
}

var (
	sunPathRe = regexp.MustCompile(`sun_path=@?"((?:[^"\\]|\\.)*)"`)
	inetRe    = regexp.MustCompile(`sin_addr=inet_addr\("([^"]*)"\)`)
	inet6Re   = regexp.MustCompile(`inet_pton\(AF_INET6, "([^"]*)"`)
	portRe    = regexp.MustCompile(`sin6?_port=htons\((\d+)\)`)
)

// storeNames are the names of the settings koto reaches a session's store with.
var storeNames = []string{
	"KOTO_SESSION_BACKEND", "KOTO_SESSION_CLOUD_ENDPOINT", "KOTO_SESSION_CLOUD_BUCKET", "KOTO_SESSION_CLOUD_REGION",
	"KOTO_SESSION_CLOUD_PATH_STYLE", "KOTO_SESSION_CLOUD_ACCESS_KEY", "KOTO_SESSION_CLOUD_SECRET_KEY",
}

// kotoEnvProblems lists what in one koto run's environment, as strace -v
// printed it, could make koto act for a session other than the one its
// arguments name: the harness's session id, an anchor, or a KOTO_SESSION_
// variable other than KOTO_SESSION_BACKEND=local. A person's answer runs with the
// asking session's store settings, so it may have the seven names of those, and
// is listed when it has the local backend instead. No value is listed. A trace
// without -v has no environment to read, and nothing is listed.
func kotoEnvProblems(args, env []string) []string {
	var problems []string
	answer := kotoShape(args) == answerShape
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		switch {
		case answer && slices.Contains(storeNames, name) && kv != "KOTO_SESSION_BACKEND=local":
		case answer && name == "KOTO_SESSION_BACKEND":
			problems = append(problems, fmt.Sprintf("koto was started with %q on the local backend", args))
		case kv == "KOTO_SESSION_BACKEND=local":
		case name == "CLAUDE_CODE_SESSION_ID", name == "KOTO_ANCHOR",
			strings.HasPrefix(name, "KOTO_SESSION_"):
			problems = append(problems, fmt.Sprintf("koto was started with %q under %s in its environment", args, name))
		}
	}
	return problems
}

// traceProblems reads an strace log of a bunki-core run and lists what
// breaks the rule. Programs: one other than the binary, niwa and koto
// started, any of them never started, niwa run with arguments of no shape in
// niwaShapes, koto with arguments of no shape in kotoShapes, or koto with
// an environment kotoEnvProblems lists. Network: any connect by bunki-core's own threads, a bind by
// them to anything but the hook socket, 127.0.0.1 on the port it was given
// and Go's loopback probes, and a listen on anything but the hook socket
// and that port. niwa's and koto's threads may connect, bind and listen as
// they like. It also returns the shapes niwa and koto ran, sorted.
func traceProblems(trace string, r traceRule) (problems, shapes []string) {
	calls := parseCalls(joinResumed(trace))
	owner := owners(calls, map[string]string{r.niwa: "niwa", r.koto: "koto"})
	started := map[string]bool{}
	seen := map[string]bool{}
	bound := map[string]string{}
	allowedBind := map[string]bool{"unix " + r.hookSock: true, "inet " + net.JoinHostPort("127.0.0.1", r.port): true}
	for _, c := range calls {
		switch c.name {
		case "execve":
			path, args, env, ok := parseExecveEnv(c.line)
			if !ok {
				continue
			}
			if path == r.koto {
				problems = append(problems, kotoEnvProblems(args, env)...)
			}
			started[path] = true
			var shape, name string
			switch path {
			case r.niwa:
				shape, name = niwaShape(args), "niwa"
			case r.koto:
				shape, name = kotoShape(args), "koto"
			default:
				continue
			}
			if shape == "" {
				problems = append(problems, fmt.Sprintf("%s was started with %q, a shape not on the allow-list", name, args))
				continue
			}
			seen[shape] = true
		case "socket", "connect", "bind", "listen":
			if owner(c.tid) != "core" {
				continue
			}
			fd, _, _ := strings.Cut(c.args, ",")
			switch c.name {
			case "socket":
				// A new socket reuses a closed one's number; it's bound to
				// nothing yet.
				delete(bound, c.result)
			case "connect":
				problems = append(problems, fmt.Sprintf("the core connected to %s (thread %s, result %s)", sockaddr(c.args), c.tid, c.result))
			case "bind":
				addr := sockaddr(c.args)
				bound[fd] = addr
				if !allowedBind[addr] && !probeBinds[addr] {
					problems = append(problems, fmt.Sprintf("the core bound %s (thread %s)", addr, c.tid))
				}
			case "listen":
				addr, ok := bound[fd]
				if !ok {
					problems = append(problems, fmt.Sprintf("the core listened on fd %s, never bound, so on any address (thread %s)", fd, c.tid))
				} else if !allowedBind[addr] {
					problems = append(problems, fmt.Sprintf("the core listened on %s (thread %s)", addr, c.tid))
				}
			}
		}
	}
	want := map[string]bool{r.bin: true, r.niwa: true, r.koto: true}
	for path := range started {
		if !want[path] {
			problems = append(problems, "the core started "+path)
		}
	}
	for path := range want {
		if !started[path] {
			problems = append(problems, path+" never started")
		}
	}
	for s := range seen {
		shapes = append(shapes, s)
	}
	sort.Strings(problems)
	sort.Strings(shapes)
	return problems, shapes
}
