package api

import (
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// Lambda for a Laravel app (cipi/api 1.59.0, Cipi 5.31.0 with AWS set up): the
// app on AWS Lambda with Bref, driven from its server. Offload: some prefixes
// on Lambda, the rest on nginx; primary: the whole app behind CloudFront and
// API Gateway. Paths, request bodies checked as the API checks them, and what
// comes back — kept here so that a program embedding the package asks the
// same way.
//
// Nothing here runs artisan on Lambda or removes Lambda from the server: that
// is the server's shell (sudo cipi serverless run|uninstall). The API has no
// route for them either.

// ServerlessMinAPI is the cipi/api release with the Lambda routes.
const ServerlessMinAPI = "1.59.0"

var (
	// The characters Cipi accepts in a path nginx matches.
	serverlessPrefix = regexp.MustCompile(`^/[A-Za-z0-9._~+@:,=/-]*/$`)
	serverlessAsset  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*(/[A-Za-z0-9][A-Za-z0-9._-]*)*$`)
	serverlessHost   = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]{2,63}$`)
	serverlessSince  = regexp.MustCompile(`^[0-9]{1,4}[smhdw]$`)
)

// ServerlessAppPath is /api/apps/{name}/serverless followed by suffix ("",
// "/doctor", "/logs", "/eject", "/deploy", "/env/sync", "/cutover", "/failback").
func ServerlessAppPath(app, suffix string) string {
	return "/api/apps/" + url.PathEscape(app) + "/serverless" + suffix
}

// ServerlessPrefixOK says whether p is a prefix of the app's URLs: /pdf/,
// with both slashes, never / alone, no "..", "//" or %-escape.
func ServerlessPrefixOK(p string) bool {
	return p != "/" && serverlessPrefix.MatchString(p) && !strings.Contains(p, "..") && !strings.Contains(p, "//")
}

// ServerlessPrefixes splits "/pdf/,/exports/" into prefixes, once each, in the
// order given; at most max. "none" is no prefix.
func ServerlessPrefixes(what string, max int, args ...string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, a := range args {
		for _, p := range strings.FieldsFunc(a, func(r rune) bool { return r == ',' || r == ' ' }) {
			if p == "none" {
				continue
			}
			if !ServerlessPrefixOK(p) {
				return nil, fmt.Errorf("%s: %q is not a prefix such as /pdf/ (both slashes)", what, p)
			}
			if !seen[p] {
				seen[p] = true
				out = append(out, p)
			}
		}
	}
	if len(out) > max {
		return nil, fmt.Errorf("%s: at most %d", what, max)
	}
	return out, nil
}

// ServerlessSettings are the fields of POST /api/apps/{name}/serverless. Zero
// values are left out (the server keeps what it has); RoutesVps nil is left
// out too, an empty slice means none.
type ServerlessSettings struct {
	Mode        string
	Routes      []string
	Memory      int
	Timeout     int
	Concurrency int
	Assets      []string
	RoutesVps   []string
	Origin      string
	Nat         string
}

// Body is the request body, or an error for what the API would refuse.
func (s ServerlessSettings) Body() (map[string]interface{}, error) {
	if s.Mode != "offload" && s.Mode != "primary" {
		return nil, fmt.Errorf("--mode is offload (some routes on Lambda) or primary (the whole app behind CloudFront)")
	}
	body := map[string]interface{}{"mode": s.Mode}
	if s.Mode == "primary" && len(s.Routes) > 0 {
		return nil, fmt.Errorf("--routes is for offload mode: in primary mode the whole app is on Lambda (--routes-vps sends prefixes back to the server)")
	}
	if s.Mode == "offload" && (len(s.Assets) > 0 || s.RoutesVps != nil || s.Origin != "") {
		return nil, fmt.Errorf("--assets, --routes-vps and --origin are for primary mode")
	}
	if len(s.Routes) > 0 {
		body["routes"] = s.Routes
	}
	if s.Memory != 0 {
		if s.Memory < 128 || s.Memory > 10240 {
			return nil, fmt.Errorf("--memory is 128 to 10240 (MB)")
		}
		body["memory"] = s.Memory
	}
	if s.Timeout != 0 {
		limit := 900
		if s.Mode == "primary" {
			limit = 28
		}
		if s.Timeout < 1 || s.Timeout > limit {
			if s.Mode == "primary" {
				return nil, fmt.Errorf("--timeout is at most 28 seconds in primary mode (API Gateway answers within 30)")
			}
			return nil, fmt.Errorf("--timeout is 1 to 900 seconds")
		}
		body["timeout"] = s.Timeout
	}
	if s.Concurrency != 0 {
		if s.Concurrency < 1 || s.Concurrency > 1000 {
			return nil, fmt.Errorf("--concurrency is 1 to 1000")
		}
		body["concurrency"] = s.Concurrency
	}
	if len(s.Assets) > 0 {
		if len(s.Assets) > 20 {
			return nil, fmt.Errorf("--assets: at most 20")
		}
		for _, a := range s.Assets {
			if !serverlessAsset.MatchString(a) || strings.Contains(a, "..") {
				return nil, fmt.Errorf("--assets: %q is not a file or folder of public/ (build, favicon.ico)", a)
			}
		}
		body["assets"] = s.Assets
	}
	if s.RoutesVps != nil {
		for _, r := range s.RoutesVps {
			if strings.HasPrefix(r, "/.well-known/") {
				return nil, fmt.Errorf("--routes-vps: %s goes to the server already (Let's Encrypt)", r)
			}
		}
		body["routes_vps"] = s.RoutesVps
	}
	if s.Origin != "" {
		o := strings.ToLower(s.Origin)
		if !serverlessHost.MatchString(o) {
			return nil, fmt.Errorf("--origin: a hostname of this server, not %q", s.Origin)
		}
		body["origin"] = o
	}
	if s.Nat != "" {
		if s.Nat != "instance" && s.Nat != "gateway" {
			return nil, fmt.Errorf("--nat is instance or gateway")
		}
		body["nat"] = s.Nat
	}
	return body, nil
}

// ServerlessLogsQuery is the query of GET …/serverless/logs, or an error.
func ServerlessLogsQuery(since, function string) (string, error) {
	if since == "" {
		since = "1h"
	}
	if function == "" {
		function = "web"
	}
	if !serverlessSince.MatchString(since) {
		return "", fmt.Errorf("--since is like 30m, 2h, 1d")
	}
	if function != "web" && function != "artisan" {
		return "", fmt.Errorf("--function is web or artisan")
	}
	return "?since=" + url.QueryEscape(since) + "&function=" + url.QueryEscape(function), nil
}

// ServerlessNotSetUp says whether the API answered 409: AWS or Lambda is not
// set up on the server, or Lambda is off for the app.
func ServerlessNotSetUp(err error) bool {
	var apiErr *APIError
	return errors.As(err, &apiErr) && apiErr.Status == 409
}

// ServerlessServerApp is an app on Lambda, in GET /api/serverless.
type ServerlessServerApp struct {
	App     string   `json:"app"`
	Mode    string   `json:"mode"`
	Version string   `json:"version"`
	Routes  []string `json:"routes"`
	Live    bool     `json:"live"`
}

// ServerlessServer is data of GET /api/serverless.
type ServerlessServer struct {
	Setup     bool                  `json:"setup"`
	Nat       string                `json:"nat"`
	VPC       string                `json:"vpc"`
	Subnet    string                `json:"subnet"`
	CIDR      string                `json:"cidr"`
	PrivateIP string                `json:"private_ip"`
	Bucket    string                `json:"bucket"`
	Proxy     bool                  `json:"proxy"`
	Ports     []int                 `json:"ports"`
	SetupAt   string                `json:"setup_at"`
	Apps      []ServerlessServerApp `json:"apps"`
}

// ServerlessRecord is a DNS record that validates the certificate.
type ServerlessRecord struct {
	Name  string `json:"name"`
	Type  string `json:"type"`
	Value string `json:"value"`
}

// ServerlessPrimary is the CloudFront side of an app in primary mode.
type ServerlessPrimary struct {
	Domains            []string           `json:"domains"`
	Origin             string             `json:"origin"`
	Assets             []string           `json:"assets"`
	RoutesVps          []string           `json:"routes_vps"`
	APIEndpoint        string             `json:"api_endpoint"`
	CertStatus         string             `json:"cert_status"`
	CertRecords        []ServerlessRecord `json:"cert_records"`
	DistributionID     string             `json:"distribution_id"`
	DistributionDomain string             `json:"distribution_domain"`
	Live               bool               `json:"live"`
	CutoverAt          string             `json:"cutover_at"`
	FailbackAt         string             `json:"failback_at"`
}

// ServerlessApp is data of GET /api/apps/{name}/serverless.
type ServerlessApp struct {
	App                 string   `json:"app"`
	Enabled             bool     `json:"enabled"`
	Mode                string   `json:"mode"`
	Memory              int      `json:"memory"`
	Timeout             int      `json:"timeout"`
	Concurrency         int      `json:"concurrency"`
	ConcurrencyReserved *bool    `json:"concurrency_reserved"`
	Routes              []string `json:"routes"`
	Version             string   `json:"version"`
	AliasVersion        string   `json:"alias_version"`
	Release             string   `json:"release"`
	ReleaseOnEC2        string   `json:"release_on_ec2"`
	InSync              bool     `json:"in_sync"`
	DeployedAt          string   `json:"deployed_at"`
	PHP                 string   `json:"php"`
	Arch                string   `json:"arch"`
	Layer               string   `json:"layer"`
	Env                 struct {
		SyncedAt string `json:"synced_at"`
		SSM      *int   `json:"ssm"`
		Inline   *int   `json:"inline"`
	} `json:"env"`
	Primary *ServerlessPrimary `json:"primary"`
}

// ServerlessDoctor is data of GET /api/apps/{name}/serverless/doctor.
type ServerlessDoctor struct {
	App    string     `json:"app"`
	Mode   string     `json:"mode"`
	OK     bool       `json:"ok"`
	Checks []AwsCheck `json:"checks"`
}

// ServerlessLogs is data of GET /api/apps/{name}/serverless/logs.
type ServerlessLogs struct {
	App      string   `json:"app"`
	Function string   `json:"function"`
	Since    string   `json:"since"`
	Lines    []string `json:"lines"`
}

// ServerlessEject is data of GET /api/apps/{name}/serverless/eject.
type ServerlessEject struct {
	App      string `json:"app"`
	Filename string `json:"filename"`
	YAML     string `json:"yaml"`
}
