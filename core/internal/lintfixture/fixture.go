//go:build lintfixture

// Package lintfixture breaks the read-only lint rules on purpose. It's built
// only with the lintfixture tag, so it never reaches bunki-core, and CI runs
// golangci-lint on it through core/tools/lintfixture, which fails unless
// forbidigo or depguard reports every line marked "want".
package lintfixture

import (
	"context"
	"net"
	"net/http"
	"os"

	"os/exec" // want

	"syscall" // want

	"unsafe" // want
)

// Writes calls every banned file, environment and process function.
func Writes() {
	_, _ = os.Create("x") // want

	_ = os.WriteFile("x", nil, 0o600) // want

	_, _ = os.OpenFile("x", os.O_WRONLY, 0o600) // want

	_, _ = os.OpenFile("x", os.O_RDWR, 0o600) // want

	_, _ = os.OpenFile("x", os.O_CREATE, 0o600) // want

	_, _ = os.OpenFile("x", os.O_APPEND, 0o600) // want

	_ = os.Remove("x") // want

	_ = os.Rename("a", "b") // want

	_ = os.Mkdir("x", 0o700) // want

	_ = os.Chmod("x", 0o777) // want

	_ = os.Link("a", "b") // want

	_ = os.Symlink("a", "b") // want

	_ = os.Truncate("x", 0) // want

	_ = os.Setenv("A", "b") // want

	_, _ = os.StartProcess("/bin/sh", nil, &os.ProcAttr{}) // want

	_ = exec.Command("sh") // want

	_ = syscall.Exec("/bin/sh", nil, nil) // want

	_ = unsafe.Sizeof(0)
}

// Network uses every banned outbound network client.
func Network(ctx context.Context) {
	_, _ = net.Dial("tcp", "example.com:80") // want

	var d net.Dialer // want

	_, _ = d.DialContext(ctx, "tcp", "example.com:80") // want

	_, _ = http.Get("http://example.com/") // want

	_, _ = http.Post("http://example.com/", "text/plain", nil) // want

	client := &http.Client{} // want

	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, "http://example.com/", nil)

	_, _ = client.Do(req) // want

	_, _ = http.DefaultClient.Get("http://example.com/") // want
}
