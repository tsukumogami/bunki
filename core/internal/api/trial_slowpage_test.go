package api

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// trialWorker reads the feed in a shared worker as bunki's page will: it takes
// what's there, parses each line and passes it on.
const trialWorker = `
let began, end = "still open", bytes = 0, longest = 0, lines = 0;
onconnect = async ({ ports: [port] }) => {
  port.onmessage = () => port.postMessage({ said: { kib: Math.round(bytes / 1024), lines, longestGapSeconds: Math.round(longest / 100) / 10, seconds: Math.round((performance.now() - began) / 100) / 10, end } });
  const r = await fetch("/api/feed", { method: "POST", headers: { "Content-Type": "application/json" }, body: '{"windows":[{"workspace":"/ws","open":"x"}]}' });
  began = performance.now();
  port.postMessage({ open: r.status });
  const reader = r.body.getReader(), text = new TextDecoder();
  let rest = "", before = began;
  for (;;) {
    let got;
    try { got = await reader.read(); } catch (e) { end = String(e); return; }
    if (got.done) { end = "ended after " + (performance.now() - began); return; }
    longest = Math.max(longest, performance.now() - before);
    before = performance.now();
    bytes += got.value.length;
    const parts = (rest + text.decode(got.value, { stream: true })).split("\n");
    rest = parts.pop();
    for (const part of parts) { lines++; port.postMessage({ line: JSON.parse(part) }); }
  }
};`

// TestTrialSlowPage has hidden Electron pages read a feed with a 16 MB
// conversation waiting, and says how long each kept it. TRIAL_LOOKS lists how
// they read and how often. It judges nothing but its two controls: a page that
// keeps up keeps its feed, and one that stops loses it.
func TestTrialSlowPage(t *testing.T) {
	electron, script := os.Getenv("TRIAL_ELECTRON"), os.Getenv("TRIAL_SCRIPT")
	if electron == "" {
		t.Skip("TRIAL_ELECTRON names no Electron")
	}
	number := func(text string) int {
		n, err := strconv.Atoi(text)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	limit, watched := time.Duration(number(os.Getenv("TRIAL_LIMIT")))*time.Second, number(os.Getenv("TRIAL_SECONDS"))

	look := func(how string, long, try int) {
		f := newFeeding(t, testServer(nil, &source{}, &longTalk{}, nil), func(f *feeding) {
			f.srv.feeds.stall = limit
			next := f.http.Handler
			f.http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/look":
					w.Header().Set("Content-Type", "text/html")
					_, _ = fmt.Fprint(w, "<title>x</title>")
					return
				case "/worker.js":
					w.Header().Set("Content-Type", "text/javascript")
					_, _ = fmt.Fprint(w, trialWorker)
					return
				}
				r.Host = addr
				r.Header.Set("Origin", "http://"+addr)
				r.Header.Set("Accept", "application/json")
				r.Header.Set(guard.CredentialHeader, cred)
				next.ServeHTTP(w, r)
			})
		})
		f.commits(nil, store.ListKey)
		f.commits(map[store.Key]store.Value{"talk/x": big("a")})
		dir, home := t.TempDir(), t.TempDir()

		ctx, stop := context.WithCancel(t.Context())
		defer stop()
		said := make(chan string, 1)
		go func() {
			cmd := exec.CommandContext(ctx, electron, script, dir, f.origin, fmt.Sprint(long), how, fmt.Sprint(watched))
			cmd.Env = append(os.Environ(), "HOME="+home, "XDG_CONFIG_HOME="+home, "XDG_CACHE_HOME="+home, "XDG_RUNTIME_DIR="+home, "ELECTRON_ENABLE_LOGGING=1")
			cmd.WaitDelay = 5 * time.Second
			out, err := cmd.CombinedOutput()
			if page := regexp.MustCompile("PAGE.*").Find(out); page != nil {
				said <- string(page)
			} else {
				said <- fmt.Sprintf("NO PAGE %v: %.2000s", err, out)
			}
		}()
		for end := time.Now().Add(60 * time.Second); f.open() == 0; time.Sleep(10 * time.Millisecond) {
			if time.Now().After(end) {
				stop()
				t.Fatalf("%s, %d long answers, try %d: no feed opened; %s", how, long, try, <-said)
			}
		}
		began := time.Now()
		for f.open() == 1 && time.Since(began) < time.Duration(watched-1)*time.Second {
			time.Sleep(20 * time.Millisecond)
		}
		took, kept := time.Since(began).Round(100*time.Millisecond), f.open() == 1
		t.Logf("SEEN %s, limit %s, %s, %d long answers, try %d: kept %v after %s; %s", runtime.GOOS, limit, how, long, try, kept, took, <-said)
		if how == "fast" && !kept || how == "stops" && kept {
			t.Errorf("the control %q, with %d long answers: kept %v", how, long, kept)
		}
	}
	for _, long := range []int{0, 3} {
		for _, part := range strings.Fields(os.Getenv("TRIAL_LOOKS")) {
			how, tries, _ := strings.Cut(part, ":")
			for try := range number(tries) {
				look(how, long, try)
			}
		}
	}
}
