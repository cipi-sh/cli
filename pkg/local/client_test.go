package local

import (
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"path/filepath"
	"testing"
)

func serve(t *testing.T, h http.Handler) *Client {
	t.Helper()
	sock := filepath.Join(t.TempDir(), "cipid.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: h}
	go srv.Serve(ln)
	t.Cleanup(func() { srv.Close() })
	return NewClientFor(sock)
}

func TestLinkAndErrors(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/sites", func(w http.ResponseWriter, r *http.Request) {
		var req LinkRequest
		json.NewDecoder(r.Body).Decode(&req)
		if req.Path == "" {
			w.WriteHeader(422)
			json.NewEncoder(w).Encode(Error{Message: "path is required"})
			return
		}
		json.NewEncoder(w).Encode(Site{Name: "shop", Domain: "shop.test", Path: req.Path, PHP: "8.6", Secure: true})
	})
	c := serve(t, mux)

	site, err := c.Link(LinkRequest{Path: "/Users/a/Code/shop"})
	if err != nil || site.Domain != "shop.test" || site.PHP != "8.6" {
		t.Fatalf("Link = %+v, %v", site, err)
	}

	_, err = c.Link(LinkRequest{})
	var e *Error
	if !errors.As(err, &e) || e.Message != "path is required" {
		t.Fatalf("want cipid's message, got %v", err)
	}
}

func TestNotRunning(t *testing.T) {
	c := NewClientFor(filepath.Join(t.TempDir(), "missing.sock"))
	if _, err := c.Status(); !errors.Is(err, ErrNotRunning) {
		t.Fatalf("want ErrNotRunning, got %v", err)
	}
}
