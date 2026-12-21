package api

import (
	"bufio"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tsukumogami/bunki/core/internal/pagedata"
	"github.com/tsukumogami/bunki/core/internal/permreq"
)

// heldTable serves a real permreq table on a fresh socket, its lookup
// knowing session s1 as task d1, and returns it and the socket's path.
func heldTable(t *testing.T) (*permreq.Table, string) {
	t.Helper()
	dir, err := os.MkdirTemp("", "answer")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	path := filepath.Join(dir, "hook.sock")
	ln, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	tb := permreq.New(func(_ context.Context, session string) (string, bool) {
		return "d1", session == "s1"
	}, 0)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		tb.Serve(ctx, ln)
	}()
	t.Cleanup(func() {
		cancel()
		<-done
	})
	return tb, path
}

// raiseBash connects as task d1's hook and asks to run command.
func raiseBash(t *testing.T, path, command string) net.Conn {
	t.Helper()
	conn, err := net.Dial("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	input, err := json.Marshal(map[string]string{"command": command})
	if err != nil {
		t.Fatal(err)
	}
	line := `{"v":1,"session_id":"s1","tool_name":"Bash","tool_input":` + string(input) + "}\n"
	if _, err := conn.Write([]byte(line)); err != nil {
		t.Fatal(err)
	}
	return conn
}

// heldCard waits for task d1's card.
func heldCard(t *testing.T, tb *permreq.Table) *pagedata.Card {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if c := tb.Card("d1"); c != nil {
			return c
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("no card for d1")
	return nil
}

// hookAnswer reads what the table wrote back to the hook within wait: a
// line, or "" when nothing came.
func hookAnswer(t *testing.T, conn net.Conn, wait time.Duration) string {
	t.Helper()
	_ = conn.SetReadDeadline(time.Now().Add(wait))
	line, err := bufio.NewReader(conn).ReadString('\n')
	if err != nil && err != io.EOF {
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() {
			return ""
		}
		t.Fatal(err)
	}
	return line
}

func digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// An allow for a shortened request is applied only when it carries the
// digest of the whole text; without it, or with the digest of the shortened
// text alone, it's refused 409 not_shown and the request keeps waiting.
// Deny never waits on the whole text.
func TestAnswerShortenedNeedsWholeText(t *testing.T) {
	command := "echo start; " + strings.Repeat("x", 2500) + "; rm -rf /tmp/hidden-end"
	for _, c := range []struct {
		name     string
		body     func(card *pagedata.Card) string
		want     int
		wantBody string
		hook     string
	}{
		{"an allow without a digest", func(*pagedata.Card) string { return `{"answer":"allow"}` },
			409, `{"applied":false,"reason":"not_shown"}`, ""},
		{"an allow with the shortened text's digest", func(card *pagedata.Card) string {
			return `{"answer":"allow","shown_sha256":"` + digest(card.Text) + `"}`
		}, 409, `{"applied":false,"reason":"not_shown"}`, ""},
		{"an allow with the whole text's digest", func(card *pagedata.Card) string {
			return `{"answer":"allow","shown_sha256":"` + digest(card.FullText) + `"}`
		}, 200, `{"applied":true}`, `"decision":"allow"`},
		{"a deny without a digest", func(*pagedata.Card) string { return `{"answer":"deny"}` },
			200, `{"applied":true}`, `"decision":"deny"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			tb, path := heldTable(t)
			conn := raiseBash(t, path, command)
			card := heldCard(t, tb)
			if !card.Shortened {
				t.Fatalf("the card isn't shortened: %d characters", len(card.Text))
			}
			srv := testServer(nil, &source{sessionID: "s1"}, &conversations{}, nil)
			srv.SetRequests(tb)
			rec := send(t, srv.Handler(), "POST", "/api/tasks/d1/requests/"+card.ID, c.body(card), acting)
			if rec.Code == 200 && c.want == 409 {
				t.Fatalf("bunki-core accepts an allow for a shortened request whether or not the whole text was shown: %d %s", rec.Code, rec.Body.String())
			}
			if rec.Code != c.want || rec.Body.String() != c.wantBody+"\n" {
				t.Fatalf("%d %s, want %d %s", rec.Code, rec.Body.String(), c.want, c.wantBody)
			}
			got := hookAnswer(t, conn, 300*time.Millisecond)
			if c.hook == "" {
				if got != "" {
					t.Fatalf("the hook got %q, want nothing", got)
				}
				if tb.Pending("d1") != card.ID {
					t.Fatal("the request stopped waiting")
				}
				return
			}
			if !strings.Contains(got, c.hook) {
				t.Fatalf("the hook got %q, want %s", got, c.hook)
			}
		})
	}
}
