package api

import (
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/guard"
	"github.com/tsukumogami/bunki/core/internal/store"
)

// TestTrialSlowPage has hidden Electron pages read a feed with a 16 MB
// conversation waiting, and says how long each kept it. It judges nothing but its
// two controls: a page that keeps up keeps its feed, and one that stops loses it.
func TestTrialSlowPage(t *testing.T) {
	electron, script := os.Getenv("TRIAL_ELECTRON"), os.Getenv("TRIAL_SCRIPT")
	if electron == "" {
		t.Skip("TRIAL_ELECTRON names no Electron")
	}
	number := func(name string) int {
		n, err := strconv.Atoi(os.Getenv(name))
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	limit, watched, tries := time.Duration(number("TRIAL_LIMIT"))*time.Second, number("TRIAL_SECONDS"), number("TRIAL_TRIES")

	var all sync.WaitGroup
	defer all.Wait()
	slots := make(chan struct{}, 2)
	look := func(how string, long, try int) {
		f := newFeeding(t, testServer(nil, &source{}, &longTalk{}, nil), func(f *feeding) {
			f.srv.feeds.stall = limit
			next := f.http.Handler
			f.http.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/look" {
					w.Header().Set("Content-Type", "text/html")
					_, _ = fmt.Fprint(w, "<title>x</title>")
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
		dir := t.TempDir()
		all.Go(func() {
			slots <- struct{}{}
			defer func() { <-slots }()
			said := make(chan string, 1)
			go func() {
				out, err := exec.Command(electron, script, dir, f.origin, fmt.Sprint(long), how, fmt.Sprint(watched)).CombinedOutput()
				if page := regexp.MustCompile("PAGE.*").Find(out); page != nil {
					said <- string(page)
				} else {
					said <- fmt.Sprintf("NO PAGE %v: %.2000s", err, out)
				}
			}()
			for end := time.Now().Add(60 * time.Second); f.open() == 0; time.Sleep(10 * time.Millisecond) {
				if time.Now().After(end) {
					t.Errorf("%s, %d long answers, try %d: no feed opened", how, long, try)
					return
				}
			}
			began, buffers := time.Now(), ""
			for f.open() == 1 && time.Since(began) < time.Duration(watched-1)*time.Second {
				if buffers == "" && time.Since(began) > 2*time.Second {
					port := f.origin[strings.LastIndex(f.origin, ":")+1:]
					out, _ := exec.Command("ss", "-tmnH", "( sport = :"+port+" or dport = :"+port+" )").CombinedOutput()
					buffers = strings.Join(strings.Fields(string(out)), " ") + " "
				}
				time.Sleep(20 * time.Millisecond)
			}
			took, kept := time.Since(began).Round(100*time.Millisecond), f.open() == 1
			t.Logf("SEEN limit %s, %s, %d long answers, try %d: kept %v after %s; %s; at 2 s %s", limit, how, long, try, kept, took, <-said, buffers)
			if how == "fast" && !kept || how == "stops" && kept {
				t.Errorf("the control %q, with %d long answers: kept %v", how, long, kept)
			}
		})
	}
	for _, long := range []int{0, 3} {
		for try := range tries {
			look("busy", long, try)
			look("waits", long, try)
		}
		look("fast", long, 0)
		look("stops", long, 0)
	}
}
