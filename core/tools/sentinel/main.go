// Command sentinel is the sentinel-home check. It lays out the fixture, lists
// every file under the fixture's home, harness home and workspace (path,
// size, modification time and content hash), runs a built bunki-core against
// them with its data directory outside them, makes the page's requests (the
// start-code exchange, one task list, three conversations and one sent
// message), and lists the files again.
//
// By default it fails when anything changed. With -expect-change it fails
// when nothing changed, which is how CI shows the check catches a writing
// build.
package main

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/tsukumogami/bunki/core/tools/fixture"
)

func main() {
	bin := flag.String("bin", "", "the bunki-core binary to run")
	expectChange := flag.Bool("expect-change", false, "fail unless the run changes a watched file")
	var extraEnv []string
	flag.Func("env", "extra KEY=VALUE for the binary's environment (repeatable)", func(kv string) error {
		if !strings.Contains(kv, "=") {
			return errors.New("want KEY=VALUE")
		}
		extraEnv = append(extraEnv, kv)
		return nil
	})
	flag.Parse()
	if *bin == "" {
		fmt.Fprintln(os.Stderr, "sentinel: -bin is required")
		os.Exit(2)
	}
	changes, err := check(*bin, extraEnv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "sentinel: %v\n", err)
		os.Exit(1)
	}
	switch {
	case *expectChange && len(changes) == 0:
		fmt.Println("sentinel: FAIL: the writing build changed nothing the check could see")
		os.Exit(1)
	case *expectChange:
		for _, c := range changes {
			fmt.Printf("sentinel: caught the writing build: %s\n", c)
		}
	case len(changes) > 0:
		for _, c := range changes {
			fmt.Printf("sentinel: FAIL: %s\n", c)
		}
		os.Exit(1)
	default:
		fmt.Println("sentinel: no file under the fixture home, harness home or workspace changed")
	}
}

func check(bin string, extraEnv []string) ([]string, error) {
	bin, err := filepath.Abs(bin)
	if err != nil {
		return nil, err
	}
	root, err := os.MkdirTemp("", "bunki-sentinel-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(root)

	l, err := fixture.Create(root)
	if err != nil {
		return nil, err
	}
	before, err := snapshot(l.Watched())
	if err != nil {
		return nil, err
	}
	if err := exercise(bin, l, extraEnv); err != nil {
		return nil, err
	}
	after, err := snapshot(l.Watched())
	if err != nil {
		return nil, err
	}
	return diff(before, after), nil
}

// exercise starts bin, makes the requests and stops it.
func exercise(bin string, l fixture.Layout, extraEnv []string) error {
	// The data directory is outside every watched directory: writing there
	// is the one write bunki-core is allowed.
	cmd := exec.Command(bin, "--port", "0", "--data-dir", filepath.Join(l.Root, "data"))
	cmd.Env = append([]string{
		"HOME=" + l.Home,
		"CLAUDE_CONFIG_DIR=" + l.ClaudeHome,
		"PATH=" + l.NiwaDir,
	}, extraEnv...)
	cmd.Stderr = os.Stderr
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		_ = cmd.Process.Signal(os.Interrupt)
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case <-done:
		case <-time.After(10 * time.Second):
			_ = cmd.Process.Kill()
			<-done
		}
	}()

	link, err := firstLine(stdout)
	if err != nil {
		return err
	}
	go func() { _, _ = io.Copy(io.Discard, stdout) }()
	base, code, ok := strings.Cut(link, "#")
	if !ok {
		return fmt.Errorf("bunki-core printed %q, with no start code", link)
	}
	c := client{origin: strings.TrimSuffix(base, "/")}
	var session struct {
		Credential string `json:"credential"`
	}
	if err := c.do("POST", base+"api/session", `{"code":"`+code+`"}`, &session); err != nil {
		return err
	}
	c.credential = session.Credential

	var list struct {
		Tasks []struct {
			ID string `json:"id"`
		} `json:"tasks"`
	}
	if err := c.do("GET", base+"api/tasks", "", &list); err != nil {
		return err
	}
	if len(list.Tasks) != 1 {
		return fmt.Errorf("task list has %d tasks, want 1", len(list.Tasks))
	}
	for range 3 {
		var conv struct {
			Status string `json:"status"`
		}
		if err := c.do("GET", base+"api/tasks/"+list.Tasks[0].ID+"/conversation", "", &conv); err != nil {
			return err
		}
		if conv.Status != "ok" {
			return fmt.Errorf("conversation status %q, want ok", conv.Status)
		}
	}
	var sent struct {
		Result string `json:"result"`
	}
	if err := c.do("POST", base+"api/tasks/"+list.Tasks[0].ID+"/messages", `{"text":"heron","mode":"now"}`, &sent); err != nil {
		return err
	}
	if sent.Result != "delivered" {
		return fmt.Errorf("send result %q, want delivered", sent.Result)
	}
	// A held message is written under the data directory only. The
	// fixture's process is idle, so the delivery loop sends it once the
	// turn counts as ended; the held message is then cleared, as the page
	// clears a delivered notice. While an attempt is in flight the clear
	// is refused, so it's tried again.
	if err := c.do("POST", base+"api/tasks/"+list.Tasks[0].ID+"/messages", `{"text":"osprey","mode":"hold"}`, &sent); err != nil {
		return err
	}
	if sent.Result != "held" {
		return fmt.Errorf("hold result %q, want held", sent.Result)
	}
	var withdrawn struct {
		Text string `json:"text"`
	}
	for range 20 {
		time.Sleep(500 * time.Millisecond)
		if err = c.do("DELETE", base+"api/tasks/"+list.Tasks[0].ID+"/held", "", &withdrawn); err == nil {
			return nil
		}
	}
	return err
}

func firstLine(r io.Reader) (string, error) {
	line := make(chan string, 1)
	go func() {
		s := bufio.NewScanner(r)
		if s.Scan() {
			line <- s.Text()
		}
		close(line)
	}()
	select {
	case l, ok := <-line:
		if !ok || !strings.HasPrefix(l, "http://127.0.0.1:") {
			return "", fmt.Errorf("bunki-core didn't print its address (got %q)", l)
		}
		return l, nil
	case <-time.After(20 * time.Second):
		return "", errors.New("bunki-core didn't print its address within 20s")
	}
}

// client makes the page's requests: from its origin, with its credential.
type client struct {
	origin     string
	credential string
}

func (c client) do(method, url, body string, v any) error {
	req, err := http.NewRequest(method, url, strings.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Origin", c.origin)
	if c.credential != "" {
		req.Header.Set("X-Bunki-Credential", c.credential)
	}
	resp, err := (&http.Client{Timeout: 30 * time.Second}).Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("%s %s: %s", method, url, resp.Status)
	}
	return json.NewDecoder(resp.Body).Decode(v)
}

// snapshot describes every entry under each watched directory, keyed by
// "<label>/<relative path>".
func snapshot(watched map[string]string) (map[string]string, error) {
	out := map[string]string{}
	for label, dir := range watched {
		err := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(dir, path)
			if err != nil {
				return err
			}
			info, err := os.Lstat(path)
			if err != nil {
				return err
			}
			desc := fmt.Sprintf("%s size=%d mtime=%d", info.Mode(), info.Size(), info.ModTime().UnixNano())
			switch {
			case info.Mode().IsRegular():
				sum, err := hashFile(path)
				if err != nil {
					return err
				}
				desc += " sha256=" + sum
			case info.Mode()&fs.ModeSymlink != 0:
				target, err := os.Readlink(path)
				if err != nil {
					return err
				}
				desc += " target=" + target
			}
			out[filepath.ToSlash(filepath.Join(label, rel))] = desc
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

func hashFile(path string) (string, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func diff(before, after map[string]string) []string {
	var changes []string
	for path, desc := range after {
		old, ok := before[path]
		switch {
		case !ok:
			changes = append(changes, "created "+path)
		case old != desc:
			changes = append(changes, "changed "+path+" ("+old+" -> "+desc+")")
		}
	}
	for path := range before {
		if _, ok := after[path]; !ok {
			changes = append(changes, "removed "+path)
		}
	}
	sort.Strings(changes)
	return changes
}
