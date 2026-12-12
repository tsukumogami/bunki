package guard

import (
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const addr = "127.0.0.1:7471"

func newGuard(t *testing.T) (*Guard, string) {
	t.Helper()
	g, err := New(addr)
	if err != nil {
		t.Fatal(err)
	}
	link := g.Link()
	base, code, ok := strings.Cut(link, "#")
	if !ok || base != "http://"+addr+"/" || len(code) != 43 {
		t.Fatalf("link = %q", link)
	}
	return g, code
}

func TestTheCodeIsSpentOnce(t *testing.T) {
	g, code := newGuard(t)
	if _, ok := g.Exchange("wrong"); ok {
		t.Fatal("a wrong code was exchanged")
	}
	cred, ok := g.Exchange(code)
	if !ok || len(cred) != 43 || cred == code {
		t.Fatalf("exchange = %q, %v", cred, ok)
	}
	if _, ok := g.Exchange(code); ok {
		t.Fatal("the code was exchanged twice")
	}
}

func TestConcurrentExchangesSpendTheCodeOnce(t *testing.T) {
	g, code := newGuard(t)
	var wg sync.WaitGroup
	var mu sync.Mutex
	wins := 0
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, ok := g.Exchange(code); ok {
				mu.Lock()
				wins++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if wins != 1 {
		t.Fatalf("%d exchanges won, want 1", wins)
	}
}

func TestEachStartHasItsOwnValues(t *testing.T) {
	a, codeA := newGuard(t)
	b, codeB := newGuard(t)
	credA, _ := a.Exchange(codeA)
	credB, _ := b.Exchange(codeB)
	if codeA == codeB || credA == credB {
		t.Fatal("two starts share a value")
	}
	req := httptest.NewRequest("GET", "http://"+addr+"/api/tasks", nil)
	req.Header.Set(CredentialHeader, credA)
	if got := b.Check(req, Read); got != ReasonCredential {
		t.Fatalf("an earlier start's credential got %q", got)
	}
}

func TestCheck(t *testing.T) {
	g, code := newGuard(t)
	cred, _ := g.Exchange(code)
	own := "http://" + addr
	cases := []struct {
		name    string
		kind    Kind
		host    string
		headers map[string]string
		want    string
	}{
		{"page", Open, "", nil, ""},
		{"page from another host", Open, "localhost:7471", nil, ReasonHost},
		{"read with the credential", Read, "", map[string]string{CredentialHeader: cred}, ""},
		{"read with the credential and own origin", Read, "", map[string]string{CredentialHeader: cred, "Origin": own, "Sec-Fetch-Site": "same-origin"}, ""},
		{"read without the credential", Read, "", nil, ReasonCredential},
		{"read with a wrong credential", Read, "", map[string]string{CredentialHeader: "x"}, ReasonCredential},
		{"read from another host", Read, "evil.example:7471", map[string]string{CredentialHeader: cred}, ReasonHost},
		{"read from a sibling port", Read, "", map[string]string{CredentialHeader: cred, "Origin": "http://127.0.0.1:7472"}, ReasonOrigin},
		{"read from a null origin", Read, "", map[string]string{CredentialHeader: cred, "Origin": "null"}, ReasonOrigin},
		{"read same-site", Read, "", map[string]string{CredentialHeader: cred, "Sec-Fetch-Site": "same-site"}, ReasonOrigin},
		{"read cross-site", Read, "", map[string]string{CredentialHeader: cred, "Sec-Fetch-Site": "cross-site"}, ReasonOrigin},
		{"act with the credential and own origin", Act, "", map[string]string{CredentialHeader: cred, "Origin": own}, ""},
		{"act with no origin", Act, "", map[string]string{CredentialHeader: cred}, ReasonOrigin},
		{"act from a sibling port", Act, "", map[string]string{CredentialHeader: cred, "Origin": "http://127.0.0.1:7472"}, ReasonOrigin},
		{"act from a null origin", Act, "", map[string]string{CredentialHeader: cred, "Origin": "null"}, ReasonOrigin},
		{"act same-site", Act, "", map[string]string{CredentialHeader: cred, "Origin": own, "Sec-Fetch-Site": "same-site"}, ReasonOrigin},
		{"act without the credential", Act, "", map[string]string{"Origin": own}, ReasonCredential},
		{"exchange from own origin", Exchange, "", map[string]string{"Origin": own}, ""},
		{"exchange with no origin", Exchange, "", nil, ReasonOrigin},
		{"exchange from a sibling port", Exchange, "", map[string]string{"Origin": "http://127.0.0.1:7472"}, ReasonOrigin},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := httptest.NewRequest("GET", "http://"+addr+"/", nil)
			if c.host != "" {
				req.Host = c.host
			}
			for k, v := range c.headers {
				req.Header.Set(k, v)
			}
			if got := g.Check(req, c.kind); got != c.want {
				t.Fatalf("Check = %q, want %q", got, c.want)
			}
		})
	}
}
