// Package nettest names the net/http values the tests of a program that serves
// or fetches over HTTP use, and the one server they start, so no test file
// imports net/http or net/http/httptest beside the fetch's owner
// (arch.shared.8). A test imports it from _test.go files only.
package nettest

import (
	"net"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

type (
	// Handler is net/http's Handler.
	Handler = http.Handler
	// HandlerFunc is net/http's HandlerFunc.
	HandlerFunc = http.HandlerFunc
	// ResponseWriter is net/http's ResponseWriter.
	ResponseWriter = http.ResponseWriter
	// Request is net/http's Request.
	Request = http.Request
	// ServeMux is net/http's ServeMux.
	ServeMux = http.ServeMux
	// TestServer is httptest's Server.
	TestServer = httptest.Server
)

// The statuses the tests answer with.
const (
	StatusOK                  = http.StatusOK
	StatusFound               = http.StatusFound
	StatusUnauthorized        = http.StatusUnauthorized
	StatusForbidden           = http.StatusForbidden
	StatusInternalServerError = http.StatusInternalServerError
)

// NewServeMux is a mux of its own.
func NewServeMux() *ServeMux { return http.NewServeMux() }

// Error answers with msg and code.
func Error(w ResponseWriter, msg string, code int) { http.Error(w, msg, code) }

// Redirect answers with a redirect to url.
func Redirect(w ResponseWriter, r *Request, url string, code int) { http.Redirect(w, r, url, code) }

// NewUnstartedServer is a test server that serves h once started.
func NewUnstartedServer(h Handler) *TestServer { return httptest.NewUnstartedServer(h) }

// Serve serves h on ln until the test ends. The test server of the standard library
// takes ln over and starts and ends the serving itself, so no goroutine of this
// package is left to a test that forgets the cleanup (go.concurrency.6).
func Serve(t testing.TB, ln net.Listener, h Handler) {
	t.Helper()
	s := httptest.NewUnstartedServer(h)
	if err := s.Listener.Close(); err != nil {
		t.Fatalf("closing the test server's own listener: %v", err)
	}
	s.Listener = ln
	s.Config.ReadHeaderTimeout = 10 * time.Second
	s.Start()
	t.Cleanup(s.Close)
}
