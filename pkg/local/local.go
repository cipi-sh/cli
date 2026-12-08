// Package local is the contract between cipi-cli and cipid, the daemon of
// Cipi Desktop that runs the local environment (.test sites, PHP, databases,
// mail). cipid serves it on a Unix socket; cipi-cli's "local" commands and
// Cipi Desktop's interface are its clients.
//
// The package has no dependencies besides the standard library, so cipid
// imports the very same types it answers with.
package local

import (
	"os"
	"path/filepath"
)

// APIVersion is the version of the socket API. A breaking change bumps it;
// cipid answers it at GET /v1/status.
const APIVersion = 1

// SocketPath is where cipid listens: $CIPI_LOCAL_SOCKET, else
// ~/.cipi/local/cipid.sock (short enough for macOS's 104-byte limit).
func SocketPath() string {
	if p := os.Getenv("CIPI_LOCAL_SOCKET"); p != "" {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".cipi", "local", "cipid.sock")
}

// Status is GET /v1/status.
type Status struct {
	APIVersion int       `json:"api_version"`
	Version    string    `json:"version"`
	TLD        string    `json:"tld"`
	DNS        Check     `json:"dns"`
	CA         Check     `json:"ca"`
	Proxy      Check     `json:"proxy"`
	PHP        PHPState  `json:"php"`
	Services   []Service `json:"services"`
	Sites      int       `json:"sites"`
	DataVolume Check     `json:"data_volume"`
}

// Check is the state of one part of the environment.
type Check struct {
	OK     bool   `json:"ok"`
	Detail string `json:"detail,omitempty"`
}

// PHPState is GET /v1/php.
type PHPState struct {
	Default   string   `json:"default"`
	Installed []string `json:"installed"`
	Available []string `json:"available"`
}

// Site is a project served on <name>.<tld>.
type Site struct {
	Name    string   `json:"name"`
	Domain  string   `json:"domain"`
	Aliases []string `json:"aliases,omitempty"`
	Path    string   `json:"path"`
	// Kind is laravel, symfony, wordpress, laravel-go, laravel-rust, node,
	// static or php — the app types of Cipi.
	Kind    string `json:"kind"`
	PHP     string `json:"php,omitempty"`
	Runtime string `json:"runtime"` // fpm or octane
	Secure  bool   `json:"secure"`
	Parked  bool   `json:"parked"`
	// PHPFrom says where the PHP version comes from: cipi.yml, .php-version,
	// pinned (cipi-cli local php) or default.
	PHPFrom string   `json:"php_from,omitempty"`
	Workers []string `json:"workers,omitempty"`
	Cipi    *Binding `json:"cipi,omitempty"`
}

// Binding ties a local site to an app on a Cipi server.
type Binding struct {
	Profile string `json:"profile"`
	App     string `json:"app"`
}

// Service is a database or another daemon of the environment.
type Service struct {
	Name    string `json:"name"` // mariadb, mysql, pgsql, valkey, meilisearch, mail
	Version string `json:"version"`
	Running bool   `json:"running"`
	Port    int    `json:"port"`
	// Matches is the server version it was installed to match, when known.
	Matches string `json:"matches,omitempty"`
}

// Database is POST /v1/databases.
type Database struct {
	Engine   string `json:"engine"`
	Name     string `json:"name"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
}

// LinkRequest is POST /v1/sites.
type LinkRequest struct {
	Path string `json:"path"`
	Name string `json:"name,omitempty"`
}

// SiteUpdate is PATCH /v1/sites/{name}.
type SiteUpdate struct {
	PHP     *string  `json:"php,omitempty"`
	Secure  *bool    `json:"secure,omitempty"`
	Runtime *string  `json:"runtime,omitempty"`
	Cipi    *Binding `json:"cipi,omitempty"`
	Unbind  bool     `json:"unbind,omitempty"`
}

// Error is how cipid answers a request it refuses.
type Error struct {
	Message string `json:"message"`
}

func (e *Error) Error() string { return e.Message }
