package api

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func TestServerlessAppPath(t *testing.T) {
	if got := ServerlessAppPath("shop", "/env/sync"); got != "/api/apps/shop/serverless/env/sync" {
		t.Errorf("path: %s", got)
	}
	if got := ServerlessAppPath("a b", ""); got != "/api/apps/a%20b/serverless" {
		t.Errorf("escaped: %s", got)
	}
}

func TestServerlessPrefixes(t *testing.T) {
	got, err := ServerlessPrefixes("--routes", 10, "/pdf/,/exports/ /pdf/")
	if err != nil || !reflect.DeepEqual(got, []string{"/pdf/", "/exports/"}) {
		t.Errorf("routes: %v %v", got, err)
	}
	if got, err := ServerlessPrefixes("--routes-vps", 4, "none"); err != nil || len(got) != 0 || got == nil {
		t.Errorf("none: %v %v", got, err)
	}
	for _, bad := range []string{"/pdf", "/", "/a/../b/", "/a//b/", "/a%20b/", "pdf/", "/a/';id;'/"} {
		if _, err := ServerlessPrefixes("--routes", 10, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
	if _, err := ServerlessPrefixes("--routes", 2, "/a/,/b/,/c/"); err == nil || !strings.Contains(err.Error(), "at most 2") {
		t.Errorf("too many: %v", err)
	}
}

func TestServerlessSettingsBody(t *testing.T) {
	b, err := ServerlessSettings{Mode: "offload", Routes: []string{"/pdf/"}, Memory: 2048, Timeout: 120, Concurrency: 20}.Body()
	if err != nil {
		t.Fatal(err)
	}
	j, _ := json.Marshal(b)
	if string(j) != `{"concurrency":20,"memory":2048,"mode":"offload","routes":["/pdf/"],"timeout":120}` {
		t.Errorf("offload body: %s", j)
	}
	b, err = ServerlessSettings{Mode: "primary", Assets: []string{"build", "css/filament"}, RoutesVps: []string{}, Origin: "Origin.Example.com", Nat: "gateway"}.Body()
	if err != nil {
		t.Fatal(err)
	}
	j, _ = json.Marshal(b)
	if string(j) != `{"assets":["build","css/filament"],"mode":"primary","nat":"gateway","origin":"origin.example.com","routes_vps":[]}` {
		t.Errorf("primary body: %s", j)
	}
	if b, _ := (ServerlessSettings{Mode: "primary"}).Body(); len(b) != 1 {
		t.Errorf("left out, kept: %v", b)
	}
	for _, tc := range []struct {
		s    ServerlessSettings
		want string
	}{
		{ServerlessSettings{Mode: "lambda"}, "--mode"},
		{ServerlessSettings{Mode: "primary", Timeout: 29}, "at most 28"},
		{ServerlessSettings{Mode: "offload", Timeout: 901}, "1 to 900"},
		{ServerlessSettings{Mode: "offload", Memory: 64}, "--memory"},
		{ServerlessSettings{Mode: "offload", Concurrency: 1001}, "--concurrency"},
		{ServerlessSettings{Mode: "offload", Assets: []string{"build"}}, "primary mode"},
		{ServerlessSettings{Mode: "primary", Routes: []string{"/pdf/"}}, "offload mode"},
		{ServerlessSettings{Mode: "primary", Assets: []string{"../etc"}}, "--assets"},
		{ServerlessSettings{Mode: "primary", RoutesVps: []string{"/.well-known/acme-challenge/"}}, "Let's Encrypt"},
		{ServerlessSettings{Mode: "primary", Origin: "not a host"}, "--origin"},
		{ServerlessSettings{Mode: "offload", Nat: "none"}, "--nat"},
	} {
		if _, err := tc.s.Body(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%+v: %v (want %q)", tc.s, err, tc.want)
		}
	}
}

func TestServerlessLogsQuery(t *testing.T) {
	if q, err := ServerlessLogsQuery("", ""); err != nil || q != "?since=1h&function=web" {
		t.Errorf("defaults: %s %v", q, err)
	}
	if q, err := ServerlessLogsQuery("30m", "artisan"); err != nil || q != "?since=30m&function=artisan" {
		t.Errorf("given: %s %v", q, err)
	}
	if _, err := ServerlessLogsQuery("yesterday", "web"); err == nil {
		t.Error("since accepted")
	}
	if _, err := ServerlessLogsQuery("1h", "queue"); err == nil {
		t.Error("function accepted")
	}
}

func TestServerlessNotSetUp(t *testing.T) {
	if !ServerlessNotSetUp(&APIError{Status: 409}) || ServerlessNotSetUp(&APIError{Status: 404}) {
		t.Error("409 only")
	}
}

func TestServerlessAppDecodes(t *testing.T) {
	var a ServerlessApp
	raw := `{"app":"shop","enabled":true,"mode":"primary","alias_version":"4","in_sync":false,"release":"7","release_on_ec2":"8",
	  "concurrency_reserved":false,"env":{"ssm":12,"inline":9},
	  "primary":{"domains":["shop.example.com"],"cert_status":"PENDING_VALIDATION","cert_records":[{"name":"_x.shop.example.com.","type":"CNAME","value":"_y.acm-validations.aws."}],"live":false}}`
	if err := json.Unmarshal([]byte(raw), &a); err != nil {
		t.Fatal(err)
	}
	if a.Primary == nil || a.Primary.CertRecords[0].Type != "CNAME" || *a.Env.SSM != 12 || *a.ConcurrencyReserved || a.InSync {
		t.Errorf("decoded: %+v", a)
	}
}

// The policies of a server that knows Lambda carry a third one; an older one
// has two, and the third stays empty.
func TestAwsPolicyThirdForLambda(t *testing.T) {
	var p AwsPolicy
	raw := `{"account":"1","region":"eu-south-1","boundary_name":"cipi-app-boundary","role_name":"cipi-server",
		"boundary_policy":{"Version":"2012-10-17"},"server_policy":{"Version":"2012-10-17"},
		"server_lambda_policy_name":"cipi-server-lambda","server_lambda_policy":{"Version":"2012-10-17","Statement":[]}}`
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		t.Fatal(err)
	}
	if p.ServerLambdaPolicyName != "cipi-server-lambda" || !strings.Contains(string(p.ServerLambdaPolicy), "Statement") {
		t.Errorf("third policy: %q %s", p.ServerLambdaPolicyName, p.ServerLambdaPolicy)
	}
	out, _ := json.Marshal(p)
	if !strings.Contains(string(out), `"server_lambda_policy_name":"cipi-server-lambda"`) {
		t.Errorf("--json drops the third policy: %s", out)
	}
	var old AwsPolicy
	if err := json.Unmarshal([]byte(`{"account":"1","boundary_policy":{},"server_policy":{}}`), &old); err != nil {
		t.Fatal(err)
	}
	if len(old.ServerLambdaPolicy) != 0 || old.ServerLambdaPolicyName != "" {
		t.Errorf("older server: %+v", old)
	}
	if b, _ := json.Marshal(old); strings.Contains(string(b), "server_lambda") {
		t.Errorf("older server, --json: %s", b)
	}
}
