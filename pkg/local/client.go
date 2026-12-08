package local

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"syscall"
	"time"
)

// ErrNotRunning is returned when nothing listens on the socket.
var ErrNotRunning = errors.New("the local environment is not running — open Cipi Desktop (it starts cipid)")

// Client speaks to cipid over its Unix socket.
type Client struct {
	Socket string
	http   *http.Client
}

// NewClient returns a client for SocketPath().
func NewClient() *Client {
	return NewClientFor(SocketPath())
}

// NewClientFor returns a client for the socket at path.
func NewClientFor(path string) *Client {
	return &Client{
		Socket: path,
		http: &http.Client{
			Timeout: 5 * time.Minute, // installing a PHP version is a download
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					var d net.Dialer
					return d.DialContext(ctx, "unix", path)
				},
			},
		},
	}
}

func (c *Client) do(method, path string, body, result interface{}) error {
	var reader io.Reader
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(data)
	}
	req, err := http.NewRequest(method, "http://cipid"+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	req.Header.Set("Accept", "application/json")

	resp, err := c.http.Do(req)
	if err != nil {
		if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
			return ErrNotRunning
		}
		var opErr *net.OpError
		if errors.As(err, &opErr) && opErr.Op == "dial" {
			return ErrNotRunning
		}
		return err
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return err
	}
	if resp.StatusCode >= 400 {
		var e Error
		if json.Unmarshal(data, &e) == nil && e.Message != "" {
			return &e
		}
		return fmt.Errorf("cipid answered %d", resp.StatusCode)
	}
	if result != nil && len(data) > 0 {
		return json.Unmarshal(data, result)
	}
	return nil
}

func (c *Client) Status() (*Status, error) {
	var s Status
	return &s, c.do("GET", "/v1/status", nil, &s)
}

func (c *Client) Sites() ([]Site, error) {
	var s []Site
	return s, c.do("GET", "/v1/sites", nil, &s)
}

// Site finds a site by name, or — name empty — the one that contains dir.
func (c *Client) Site(name, dir string) (*Site, error) {
	var s Site
	if name != "" {
		return &s, c.do("GET", "/v1/sites/"+url.PathEscape(name), nil, &s)
	}
	return &s, c.do("GET", "/v1/sites/at?path="+url.QueryEscape(dir), nil, &s)
}

func (c *Client) Link(req LinkRequest) (*Site, error) {
	var s Site
	return &s, c.do("POST", "/v1/sites", req, &s)
}

func (c *Client) Unlink(name string) error {
	return c.do("DELETE", "/v1/sites/"+url.PathEscape(name), nil, nil)
}

func (c *Client) UpdateSite(name string, u SiteUpdate) (*Site, error) {
	var s Site
	return &s, c.do("PATCH", "/v1/sites/"+url.PathEscape(name), u, &s)
}

func (c *Client) Parked() ([]string, error) {
	var p []string
	return p, c.do("GET", "/v1/parked", nil, &p)
}

func (c *Client) Park(dir string) error {
	return c.do("POST", "/v1/parked", map[string]string{"path": dir}, nil)
}

func (c *Client) Forget(dir string) error {
	return c.do("DELETE", "/v1/parked?path="+url.QueryEscape(dir), nil, nil)
}

func (c *Client) PHP() (*PHPState, error) {
	var p PHPState
	return &p, c.do("GET", "/v1/php", nil, &p)
}

func (c *Client) UsePHP(version string) (*PHPState, error) {
	var p PHPState
	return &p, c.do("PUT", "/v1/php/default", map[string]string{"version": version}, &p)
}

func (c *Client) Services() ([]Service, error) {
	var s []Service
	return s, c.do("GET", "/v1/services", nil, &s)
}

// ServiceAction is start, stop or restart.
func (c *Client) ServiceAction(name, action string) (*Service, error) {
	var s Service
	return &s, c.do("POST", "/v1/services/"+url.PathEscape(name)+"/"+url.PathEscape(action), nil, &s)
}

func (c *Client) CreateDatabase(engine, name string) (*Database, error) {
	var d Database
	return &d, c.do("POST", "/v1/databases", Database{Engine: engine, Name: name}, &d)
}
