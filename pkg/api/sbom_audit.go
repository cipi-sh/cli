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
	case "", "api.request", "api.read", "mcp.call", "auth.denied":
	default:
		return "", fmt.Errorf("event: api.request, api.read, mcp.call or auth.denied")
	}
	if f.PerPage < 0 || f.PerPage > 200 {
		return "", fmt.Errorf("limit: up to 200")
	}
	for k, v := range map[string]string{"app": f.App, "token": f.Token, "event": f.Event, "method": strings.ToUpper(f.Method), "status": f.Status, "actor": f.Actor, "ip": f.IP} {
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

// AuditRecord is one record of the audit trail.
type AuditRecord struct {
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
	App    string      `json:"app"`
	JobID  string      `json:"job_id"`
	Tool   string      `json:"tool"`
	MS     int         `json:"ms"`
	Hash   string      `json:"hash"`
}

// AuditLogPage is what GET /api/audit-log answers.
type AuditLogPage struct {
	Data []AuditRecord `json:"data"`
	Meta struct {
		Page    int `json:"page"`
		PerPage int `json:"per_page"`
		Total   int `json:"total"`
		Days    int `json:"days"`
	} `json:"meta"`
}

// AuditChain is data of GET /api/audit-log/verify.
type AuditChain struct {
	Records  int    `json:"records"`
	FirstSeq *int   `json:"first_seq"`
	LastSeq  *int   `json:"last_seq"`
	Chain    string `json:"chain"`
	BrokenAt *int   `json:"broken_at"`
	Reason   string `json:"reason"`
}
