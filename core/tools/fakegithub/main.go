// Command fakegithub stands in for GitHub so a test can run
// `tsuku install tsukumogami/bunki` against release files a build just made,
// before any release exists. tsuku has no setting that points a recipe's
// downloads or its version lookups anywhere but github.com and
// api.github.com, but it honours HTTPS_PROXY, so this is an HTTPS proxy that
// answers for GitHub itself:
//
//	fakegithub -repo <owner/repo> -tag <tag> -release <folder> -recipes <folder> -ca <file> [-log <file>]
//
// It makes a certificate authority for the run, writes its certificate to
// -ca, and prints the proxy's address (127.0.0.1:<port>) on a line of its own
// once it is listening. A client given HTTPS_PROXY=http://<address> and the
// certificate as a trusted root (SSL_CERT_FILE on Linux, the system keychain
// on macOS) then reaches this program for github.com, api.github.com and
// raw.githubusercontent.com. A CONNECT to any other host is refused with 403,
// and so is a plain HTTP request, so nothing the client sends leaves the
// machine.
//
// It serves one repository with one release:
//
//   - api.github.com: the repository, its contents listing of
//     .tsuku-recipes (the files in -recipes), its releases (one, -tag, with
//     every regular file in -release as an asset), the latest release, the
//     release by tag, its tags and the tag's git ref.
//   - raw.githubusercontent.com: the files in -recipes, on branch main.
//   - github.com: releases/download/<tag>/<file>, a regular file in -release.
//
// Files are read when asked for, so a test can change -release between
// installs. Anything else is a 404. Every request is appended to -log as
// "<host> <method> <path> <status>", so a test can see what was asked.
//
// It runs until SIGINT or SIGTERM.
package main

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

// hosts are the names the run's certificate covers and the only ones the
// proxy tunnels.
var hosts = []string{"github.com", "api.github.com", "raw.githubusercontent.com"}

// safeName is a file name the server will open: no separators, no leading
// dot, nothing a path could be built from.
var safeName = regexp.MustCompile(`^[A-Za-z0-9_+~-][A-Za-z0-9._+~-]*$`)

type server struct {
	repo    string
	tag     string
	release string
	recipes string
	sha     string

	logMu sync.Mutex
	logW  io.Writer
}

func main() {
	repo := flag.String("repo", "", "the repository served, owner/repo")
	tag := flag.String("tag", "", "the one release's tag")
	release := flag.String("release", "", "folder whose files are the release's assets")
	recipes := flag.String("recipes", "", "folder served as the repository's .tsuku-recipes")
	caPath := flag.String("ca", "", "file the run's CA certificate is written to")
	logPath := flag.String("log", "", "file each request is appended to")
	flag.Parse()
	if flag.NArg() != 0 || *repo == "" || *tag == "" || *release == "" || *recipes == "" || *caPath == "" {
		fmt.Fprintln(os.Stderr, "usage: fakegithub -repo <owner/repo> -tag <tag> -release <folder> -recipes <folder> -ca <file> [-log <file>]")
		os.Exit(2)
	}
	if strings.Count(*repo, "/") != 1 || !safeName.MatchString(strings.Replace(*repo, "/", "", 1)) || !safeName.MatchString(*tag) {
		log.Fatalf("fakegithub: repo %q or tag %q isn't plain", *repo, *tag)
	}

	s := &server{repo: *repo, tag: *tag, release: *release, recipes: *recipes, logW: io.Discard}
	s.sha = strings.Repeat("0", 39) + "1"
	if *logPath != "" {
		f, err := os.OpenFile(*logPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
		if err != nil {
			log.Fatalf("fakegithub: %v", err)
		}
		defer f.Close()
		s.logW = f
	}

	certPEM, cert, err := makeCerts()
	if err != nil {
		log.Fatalf("fakegithub: %v", err)
	}
	if err := os.WriteFile(*caPath, certPEM, 0o600); err != nil {
		log.Fatalf("fakegithub: %v", err)
	}

	// The TLS server GitHub's names are tunnelled to.
	tlsLn, err := tls.Listen("tcp", "127.0.0.1:0", &tls.Config{
		Certificates: []tls.Certificate{cert},
		MinVersion:   tls.VersionTLS12,
		NextProtos:   []string{"http/1.1"},
	})
	if err != nil {
		log.Fatalf("fakegithub: %v", err)
	}
	gh := &http.Server{Handler: s, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = gh.Serve(tlsLn) }()

	// The proxy itself.
	proxyLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		log.Fatalf("fakegithub: %v", err)
	}
	proxy := &http.Server{Handler: tunnel{s: s, to: tlsLn.Addr().String()}, ReadHeaderTimeout: 10 * time.Second}
	go func() { _ = proxy.Serve(proxyLn) }()

	fmt.Println(proxyLn.Addr().String())

	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGINT, syscall.SIGTERM)
	<-sig
	_ = proxy.Close()
	_ = gh.Close()
}

// makeCerts makes a CA and a leaf for hosts signed by it, valid for a day.
// It returns the CA certificate as PEM and the leaf for the TLS server.
func makeCerts() ([]byte, tls.Certificate, error) {
	now := time.Now()
	caKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, tls.Certificate{}, err
	}
	caTmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "bunki test CA (fakegithub)"},
		NotBefore:             now.Add(-time.Hour),
		NotAfter:              now.Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageCRLSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
		MaxPathLenZero:        true,
		// The authority can vouch for GitHub's names alone, so trusting it
		// (on macOS, in the System keychain) opens nothing else.
		PermittedDNSDomainsCritical: true,
		PermittedDNSDomains:         hosts,
	}
	caDER, err := x509.CreateCertificate(rand.Reader, caTmpl, caTmpl, &caKey.PublicKey, caKey)
	if err != nil {
		return nil, tls.Certificate{}, err
	}
	caCert, err := x509.ParseCertificate(caDER)
	if err != nil {
		return nil, tls.Certificate{}, err
	}

	leafKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, tls.Certificate{}, err
	}
	leafTmpl := &x509.Certificate{
		SerialNumber: big.NewInt(2),
		Subject:      pkix.Name{CommonName: hosts[0]},
		DNSNames:     hosts,
		NotBefore:    now.Add(-time.Hour),
		NotAfter:     now.Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	leafDER, err := x509.CreateCertificate(rand.Reader, leafTmpl, caCert, &leafKey.PublicKey, caKey)
	if err != nil {
		return nil, tls.Certificate{}, err
	}
	caPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: caDER})
	return caPEM, tls.Certificate{Certificate: [][]byte{leafDER, caDER}, PrivateKey: leafKey}, nil
}

// tunnel is the proxy: a CONNECT to one of hosts on 443 is joined to the TLS
// server; everything else is refused.
type tunnel struct {
	s  *server
	to string
}

func (t tunnel) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodConnect {
		t.s.logf("%s %s %s 403", r.Host, r.Method, r.URL.Path)
		http.Error(w, "fakegithub only tunnels", http.StatusForbidden)
		return
	}
	host, port, err := net.SplitHostPort(r.Host)
	if err != nil || port != "443" || !known(host) {
		t.s.logf("%s CONNECT - 403", r.Host)
		http.Error(w, "fakegithub doesn't serve "+r.Host, http.StatusForbidden)
		return
	}
	back, err := net.DialTimeout("tcp", t.to, 5*time.Second)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		_ = back.Close()
		http.Error(w, "can't hijack", http.StatusInternalServerError)
		return
	}
	front, rw, err := hj.Hijack()
	if err != nil {
		_ = back.Close()
		return
	}
	_, _ = rw.WriteString("HTTP/1.1 200 Connection established\r\n\r\n")
	_ = rw.Flush()
	go func() {
		// Bytes the client sent after the CONNECT, already buffered.
		if n := rw.Reader.Buffered(); n > 0 {
			b, _ := rw.Peek(n)
			_, _ = back.Write(b)
		}
		_, _ = io.Copy(back, front)
		_ = back.Close()
	}()
	go func() {
		_, _ = io.Copy(front, back)
		_ = front.Close()
	}()
}

func known(host string) bool {
	for _, h := range hosts {
		if strings.EqualFold(host, h) {
			return true
		}
	}
	return false
}

func (s *server) logf(format string, args ...any) {
	s.logMu.Lock()
	defer s.logMu.Unlock()
	fmt.Fprintf(s.logW, format+"\n", args...)
}

// status records the code a handler wrote, for the log.
type status struct {
	http.ResponseWriter
	code int
}

func (st *status) WriteHeader(code int) {
	st.code = code
	st.ResponseWriter.WriteHeader(code)
}

func (s *server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	st := &status{ResponseWriter: w, code: http.StatusOK}
	host, _, err := net.SplitHostPort(r.Host)
	if err != nil {
		host = r.Host
	}
	switch {
	case r.Method != http.MethodGet && r.Method != http.MethodHead:
		http.Error(st, "read only", http.StatusMethodNotAllowed)
	case strings.EqualFold(host, "api.github.com"):
		s.api(st, r)
	case strings.EqualFold(host, "raw.githubusercontent.com"):
		s.raw(st, r)
	case strings.EqualFold(host, "github.com"):
		s.download(st, r)
	default:
		http.NotFound(st, r)
	}
	s.logf("%s %s %s %d", host, r.Method, r.URL.Path, st.code)
}

func (s *server) api(w http.ResponseWriter, r *http.Request) {
	base := "/repos/" + s.repo
	p := r.URL.Path
	switch p {
	case base:
		owner, name, _ := strings.Cut(s.repo, "/")
		writeJSON(w, map[string]any{
			"name":           name,
			"full_name":      s.repo,
			"owner":          map[string]any{"login": owner},
			"default_branch": "main",
			"private":        false,
			"html_url":       "https://github.com/" + s.repo,
		})
	case base + "/contents/.tsuku-recipes":
		s.contents(w, r)
	case base + "/releases":
		rel, err := s.releaseJSON()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, []any{rel})
	case base + "/releases/latest", base + "/releases/tags/" + s.tag:
		rel, err := s.releaseJSON()
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		writeJSON(w, rel)
	case base + "/tags":
		writeJSON(w, []any{map[string]any{
			"name":   s.tag,
			"commit": map[string]any{"sha": s.sha},
		}})
	case base + "/git/ref/tags/" + s.tag, base + "/git/refs/tags/" + s.tag:
		writeJSON(w, map[string]any{
			"ref":    "refs/tags/" + s.tag,
			"object": map[string]any{"sha": s.sha, "type": "commit"},
		})
	default:
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusNotFound)
		_, _ = io.WriteString(w, `{"message":"Not Found"}`)
	}
}

func (s *server) contents(w http.ResponseWriter, r *http.Request) {
	entries, err := os.ReadDir(s.recipes)
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	list := []any{}
	for _, e := range entries {
		if !e.Type().IsRegular() || !safeName.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		path := ".tsuku-recipes/" + e.Name()
		list = append(list, map[string]any{
			"name":         e.Name(),
			"path":         path,
			"type":         "file",
			"size":         info.Size(),
			"sha":          s.sha,
			"download_url": "https://raw.githubusercontent.com/" + s.repo + "/main/" + path,
		})
	}
	writeJSON(w, list)
}

func (s *server) releaseJSON() (map[string]any, error) {
	entries, err := os.ReadDir(s.release)
	if err != nil {
		return nil, err
	}
	assets := []any{}
	for i, e := range entries {
		if !e.Type().IsRegular() || !safeName.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			return nil, err
		}
		assets = append(assets, map[string]any{
			"id":                   i + 1,
			"name":                 e.Name(),
			"size":                 info.Size(),
			"state":                "uploaded",
			"content_type":         "application/octet-stream",
			"browser_download_url": "https://github.com/" + s.repo + "/releases/download/" + s.tag + "/" + e.Name(),
		})
	}
	return map[string]any{
		"id":           1,
		"tag_name":     s.tag,
		"name":         s.tag,
		"draft":        false,
		"prerelease":   false,
		"published_at": "2026-01-01T00:00:00Z",
		"assets":       assets,
	}, nil
}

func (s *server) raw(w http.ResponseWriter, r *http.Request) {
	name, ok := strings.CutPrefix(r.URL.Path, "/"+s.repo+"/main/.tsuku-recipes/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	serveFile(w, r, s.recipes, name)
}

func (s *server) download(w http.ResponseWriter, r *http.Request) {
	name, ok := strings.CutPrefix(r.URL.Path, "/"+s.repo+"/releases/download/"+s.tag+"/")
	if !ok {
		http.NotFound(w, r)
		return
	}
	serveFile(w, r, s.release, name)
}

// serveFile serves dir/name when name is a plain file name and the file is a
// regular file, not a link.
func serveFile(w http.ResponseWriter, r *http.Request, dir, name string) {
	if !safeName.MatchString(name) {
		http.NotFound(w, r)
		return
	}
	path := filepath.Join(dir, name)
	info, err := os.Lstat(path)
	if err != nil || !info.Mode().IsRegular() {
		http.NotFound(w, r)
		return
	}
	f, err := os.Open(path)
	if err != nil {
		http.NotFound(w, r)
		return
	}
	defer f.Close()
	w.Header().Set("Content-Type", "application/octet-stream")
	http.ServeContent(w, r, name, info.ModTime(), f)
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(v)
}
