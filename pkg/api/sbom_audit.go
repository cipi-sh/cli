package api

import (
	"fmt"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// The SBOM of an app (cipi/api 1.57.0, Cipi 5.29.0) and the audit trail of
// the API (cipi/api 1.57.0): paths and what comes back, kept here so that a
// program embedding the package — Cipi Desktop — asks the same way.

// SbomFormats are what GET /api/apps/{name}/sbom answers: CycloneDX 1.6 and
// SPDX 2.3 as the document itself, the summary as {data}.
var SbomFormats = []string{"cyclonedx", "spdx", "summary"}

var sbomRelease = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,63}$`)

// SbomPath is GET /api/apps/{name}/sbom with its query, or an error for a
// format or a release the API would refuse.
func SbomPath(app, format string, dev bool, release string) (string, error) {
	if format == "" {
		format = "cyclonedx"
	}
	if format == "cdx" {
		format = "cyclonedx"
	}
	ok := false
	for _, f := range SbomFormats {
		ok = ok || f == format
	}
	if !ok {
		return "", fmt.Errorf("format: cyclonedx, spdx or summary")
	}
	q := url.Values{}
	q.Set("format", format)
	if dev {
		q.Set("dev", "1")
	}
	if release != "" {
		if !sbomRelease.MatchString(release) || strings.Contains(release, "..") {
			return "", fmt.Errorf("release: a release name of the app (cipi deploy <app> --releases on the server)")
		}
		q.Set("release", release)
	}
	return fmt.Sprintf("/api/apps/%s/sbom?%s", url.PathEscape(app), q.Encode()), nil
}

// SbomComponent is one line of the summary.
type SbomComponent struct {
	Ecosystem string   `json:"ecosystem"`
	Group     string   `json:"group"`
	Name      string   `json:"name"`
	Version   string   `json:"version"`
	Purl      string   `json:"purl"`
	Licenses  []string `json:"licenses"`
	Dev       bool     `json:"dev"`
}

// SbomSummary is data of GET /api/apps/{name}/sbom?format=summary.
type SbomSummary struct {
	App         string          `json:"app"`
	Kind        string          `json:"kind"`
	Release     string          `json:"release"`
	Commit      string          `json:"commit"`
	Branch      string          `json:"branch"`
	GeneratedAt string          `json:"generated_at"`
	IncludeDev  bool            `json:"include_dev"`
	Sources     []string        `json:"sources"`
	Warnings    []string        `json:"warnings"`
	Counts      map[string]int  `json:"counts"`
	Total       int             `json:"total"`
	Components  []SbomComponent `json:"components"`
}

// FullName is vendor/package for Composer, @scope/name for npm, the name
// otherwise; a WordPress plugin or theme says which it is.
func (c SbomComponent) FullName() string {
	switch {
	case c.Group == "":
		return c.Name
	case strings.HasPrefix(c.Group, "wordpress-"):
		return c.Name + " (" + strings.TrimPrefix(c.Group, "wordpress-") + ")"
	default:
		return c.Group + "/" + c.Name
	}
}

// AuditLogFilters are the query of GET /api/audit-log.
type AuditLogFilters struct {
	Days    int
	App     string
	Token   string
	Event   string
	Method  string
	Status  string
	Actor   string
	IP      string
	Page    int
	PerPage int
	// Source is all (the API's records and the server's ledger, cipi/api
	// 1.58.0+), api or server; empty: the API's default (all).
	Source string
	// HideAuditReads leaves out who opened the trail itself (include_audit_reads=0).
	HideAuditReads bool
}

var auditStatus = regexp.MustCompile(`^(?i:[1-5]xx|[1-5][0-9][0-9])$`)

// AuditLogPath is GET /api/audit-log with the filters that are set.
func AuditLogPath(f AuditLogFilters) (string, error) {
	q := url.Values{}
	if f.Days != 0 {
		if f.Days < 1 || f.Days > 3650 {
			return "", fmt.Errorf("days: from 1 to 3650")
		}
		q.Set("days", strconv.Itoa(f.Days))
	}
	if f.Status != "" && !auditStatus.MatchString(f.Status) {
		return "", fmt.Errorf("status: an HTTP status (403) or a class (4xx)")
	}
	switch f.Event {
	case "", "api.request", "api.read", "mcp.call", "auth.denied", "cli.action":
	default:
		return "", fmt.Errorf("event: api.request, api.read, mcp.call, auth.denied or cli.action")
	}
	switch f.Source {
	case "", "all", "api", "server":
	default:
		return "", fmt.Errorf("source: all, api or server")
	}
	if f.PerPage < 0 || f.PerPage > 200 {
		return "", fmt.Errorf("limit: up to 200")
	}
	if f.HideAuditReads {
		q.Set("include_audit_reads", "0")
	}
	for k, v := range map[string]string{"app": f.App, "token": f.Token, "event": f.Event, "method": strings.ToUpper(f.Method), "status": f.Status, "actor": f.Actor, "ip": f.IP, "source": f.Source} {
		if v != "" {
			q.Set(k, v)
		}
	}
	if f.Page > 0 {
		q.Set("page", strconv.Itoa(f.Page))
	}
	if f.PerPage > 0 {
		q.Set("per_page", strconv.Itoa(f.PerPage))
	}
	if len(q) == 0 {
		return "/api/audit-log", nil
	}
	return "/api/audit-log?" + q.Encode(), nil
}

// AuditToken is the token behind a record.
type AuditToken struct {
	ID   int    `json:"id"`
	Name string `json:"name"`
}

// AuditRecord is one record of the audit trail: the API's (source api) or,
// cipi/api 1.58.0+, the server's ledger (source server, event cli.action).
type AuditRecord struct {
	Source string      `json:"source"`
	Seq    int         `json:"seq"`
	TS     string      `json:"ts"`
	Event  string      `json:"event"`
	Method string      `json:"method"`
	Path   string      `json:"path"`
	Route  string      `json:"route"`
	Status int         `json:"status"`
	Token  *AuditToken `json:"token"`
	IP     string      `json:"ip"`
	UA     string      `json:"ua"`
	Actor  string      `json:"actor"`
	// ActorIP is the address of the person behind the client (X-Cipi-Actor-Ip), claimed.
	ActorIP string `json:"actor_ip"`
	App     string `json:"app"`
	JobID   string `json:"job_id"`
	Tool    string `json:"tool"`
	MS      int    `json:"ms"`
	Hash    string `json:"hash"`
	// The server's ledger: where the change came from (ssh, api, cron,
	// systemd, console, local), the user PAM logged in, the SSH key, what
	// Cipi did and the command without its secrets.
	Origin   string `json:"origin"`
	Operator string `json:"operator"`
	SudoUser string `json:"sudo_user"`
	Key      string `json:"key"`
	KeyFP    string `json:"key_fp"`
	Action   string `json:"action"`
	Command  string `json:"command"`
	Host     string `json:"host"`
}

// IsServer says whether a record is the server's (a change made through cipi on it).
func (r AuditRecord) IsServer() bool { return r.Source == "server" }

// AuditSourceState is what one side of the list holds (meta.sources).
type AuditSourceState struct {
	Available   *bool  `json:"available"`
	Total       int    `json:"total"`
	Reason      string `json:"reason"`
	FilteredOut bool   `json:"filtered_out"`
}

// AuditLogPage is what GET /api/audit-log answers.
type AuditLogPage struct {
	Data []AuditRecord `json:"data"`
	Meta struct {
		Page    int    `json:"page"`
		PerPage int    `json:"per_page"`
		Total   int    `json:"total"`
		Days    int    `json:"days"`
		Source  string `json:"source"`
		Sources *struct {
			API    *AuditSourceState `json:"api"`
			Server *AuditSourceState `json:"server"`
		} `json:"sources"`
		Truncated string `json:"truncated"`
	} `json:"meta"`
}

// AuditChain is data of GET /api/audit-log/verify; Server is the server's
// ledger (cipi/api 1.58.0+: chain ok, broken, empty or unavailable).
type AuditChain struct {
	Records  int         `json:"records"`
	FirstSeq *int        `json:"first_seq"`
	LastSeq  *int        `json:"last_seq"`
	Chain    string      `json:"chain"`
	BrokenAt *int        `json:"broken_at"`
	Reason   string      `json:"reason"`
	Server   *AuditChain `json:"server,omitempty"`
}
