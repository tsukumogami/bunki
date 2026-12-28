// Package guard decides which requests bunki-core answers. At start it makes
// two random values, kept in memory only: a per-start credential and a
// single-use start code. bunki-core prints the code in its address's
// fragment, which never reaches a server, a proxy or a Referer; the page
// exchanges it once for the credential and sends the credential as the
// X-Bunki-Credential header on every data request.
//
// Every request must name the printed address as its Host. Every /api/
// request must come from no other origin, and Sec-Fetch-Site, when sent, must
// be same-origin, which shuts out a page on a sibling loopback port. Every
// /api/ request but the exchange needs the credential, and a request that
// changes something, the exchange included, needs the exact Origin.
package guard

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"sync"
)

// CredentialHeader carries the credential on each data request.
const CredentialHeader = "X-Bunki-Credential"

// ContentSecurityPolicy is sent on every answer.
const ContentSecurityPolicy = "default-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'none'"

// Reason words for a refused request, as the answer's reason.
const (
	ReasonHost       = "host-refused"
	ReasonOrigin     = "origin-refused"
	ReasonCredential = "credential-refused"
	ReasonLinkUsed   = "link-used"
)

// Kind is what a request may do, which sets the checks it must pass.
type Kind int

// The kinds of request.
const (
	// Open is the page and its assets: they hold no data, and the page must
	// load before it can read the fragment.
	Open Kind = iota
	// Read is an /api/ request that changes nothing.
	Read
	// Act is an /api/ request that changes something.
	Act
	// Exchange is the request that spends the start code.
	Exchange
)

// Guard holds one start's credential and start code.
type Guard struct {
	addr       string
	origin     string
	credential []byte
	code       []byte

	mu    sync.Mutex
	spent bool
}

// New makes a guard for addr, the "127.0.0.1:<port>" bunki-core listens on,
// with a fresh 32-byte credential and start code.
func New(addr string) (*Guard, error) {
	credential, err := token()
	if err != nil {
		return nil, err
	}
	code, err := token()
	if err != nil {
		return nil, err
	}
	return &Guard{addr: addr, origin: "http://" + addr, credential: credential, code: code}, nil
}

func token() ([]byte, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return []byte(base64.RawURLEncoding.EncodeToString(b)), nil
}

// Link is the address bunki-core prints, with the start code as its fragment.
func (g *Guard) Link() string {
	return g.origin + "/#" + string(g.code)
}

// Credential is the credential, for bunki-core itself: it has to know it to keep
// it out of the sessions it starts. It spends no code. Never print it, and never
// answer a request with it; Exchange does that.
func (g *Guard) Credential() string { return string(g.credential) }

// Exchange spends the start code and returns the credential. The first valid
// exchange spends it; after that, and for any other code, it returns false.
// There's no failure cap or expiry, since either would let a local user who
// read the code lock the person out.
func (g *Guard) Exchange(code string) (string, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.spent || subtle.ConstantTimeCompare([]byte(code), g.code) != 1 {
		return "", false
	}
	g.spent = true
	return string(g.credential), true
}

// Check returns "" when r may go on as a request of kind k, or the reason
// word it's refused with.
func (g *Guard) Check(r *http.Request, k Kind) string {
	if r.Host != g.addr {
		return ReasonHost
	}
	if k == Open {
		return ""
	}
	origin := r.Header.Get("Origin")
	if origin != "" && origin != g.origin {
		// Includes "null", which a sandboxed frame or a file sends.
		return ReasonOrigin
	}
	if site := r.Header.Get("Sec-Fetch-Site"); site != "" && site != "same-origin" {
		return ReasonOrigin
	}
	if (k == Act || k == Exchange) && origin != g.origin {
		return ReasonOrigin
	}
	if k != Exchange && subtle.ConstantTimeCompare([]byte(r.Header.Get(CredentialHeader)), g.credential) != 1 {
		return ReasonCredential
	}
	return ""
}

// SetHeaders sets the headers every answer carries.
func SetHeaders(h http.Header) {
	h.Set("Content-Security-Policy", ContentSecurityPolicy)
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "no-referrer")
}
