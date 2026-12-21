package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cipi-sh/cli/pkg/api"
	"github.com/cipi-sh/cli/pkg/config"
	"github.com/spf13/cobra"
)

// Cipi 6.0.0 / cipi/api 1.63: Shield and the WAF, the Security Scanner,
// balancers and a deploy across their backends, the Optimizer, analytics,
// point-in-time recovery, WordPress, Docker services, Cipi Mailer, Cipi
// Storage — one table of operations and one way of running them.

func c6OpOf(t *testing.T, group, verb string) c6Op {
	t.Helper()
	for _, op := range cipi6Ops {
		if op.Group == group && op.Verb == verb {
			return op
		}
	}
	t.Fatalf("no operation %s %s", group, verb)
	return c6Op{}
}

// c6Exec runs an operation as its command would, with these words and flags.
func c6Exec(t *testing.T, group, verb string, args ...string) error {
	t.Helper()
	c := c6Command(c6OpOf(t, group, verb))
	c.SilenceUsage, c.SilenceErrors = true, true
	c.SetArgs(args)
	c.SetOut(io.Discard)
	c.SetErr(io.Discard)
	return c.Execute()
}

// c6Call is a request a fake API received.
type c6Call struct{ method, path, query, body string }

// jobServer answers as the API and is the server of the one profile: a job
// for what the table says is one (data empty), an object for the rest.
func jobServer(t *testing.T, data string) *[]c6Call {
	t.Helper()
	var calls []c6Call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls = append(calls, c6Call{r.Method, r.URL.Path, r.URL.RawQuery, strings.TrimSpace(string(b))})
		switch {
		case strings.HasPrefix(r.URL.Path, "/api/jobs/"):
			_, _ = w.Write([]byte(`{"data":{"id":"j1","status":"completed","output":"done on the server"}}`))
		case data != "":
			_, _ = w.Write([]byte(`{"data":` + data + `}`))
		default:
			w.WriteHeader(202)
			_, _ = w.Write([]byte(`{"job_id":"j1","status":"pending"}`))
		}
	}))
	t.Cleanup(srv.Close)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CIPI_NO_KEYCHAIN", "1")
	if err := os.MkdirAll(filepath.Join(home, ".cipi"), 0700); err != nil {
		t.Fatal(err)
	}
	cfg, _ := json.Marshal(map[string]interface{}{
		"default":  "test",
		"profiles": map[string]interface{}{"test": map[string]string{"endpoint": srv.URL, "token": "t0ken"}},
	})
	if err := os.WriteFile(filepath.Join(home, ".cipi", "config.json"), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	return &calls
}

func TestCipi6TableIsWhole(t *testing.T) {
	groups := map[string]bool{"cache": true}
	for _, g := range cipi6Groups {
		if groups[g.Name] {
			t.Errorf("the group %q is there twice", g.Name)
		}
		groups[g.Name] = true
	}
	routes := map[string]bool{}
	verbs := map[string]bool{}
	var count func(op c6Op)
	count = func(op c6Op) {
		routes[op.Method+" "+op.Path] = true
		if op.Without != nil {
			count(*op.Without)
		}
	}
	for _, op := range cipi6Ops {
		count(op)
		if !groups[op.Group] {
			t.Errorf("%s %s: no group %q", op.Group, op.Verb, op.Group)
		}
		if verbs[op.Group+" "+op.Verb] {
			t.Errorf("%s %s is there twice", op.Group, op.Verb)
		}
		verbs[op.Group+" "+op.Verb] = true
		if op.Ability == "" || op.Short == "" || !strings.HasPrefix(op.Path, "/") {
			t.Errorf("%s %s: an ability, a line of help and a path are needed", op.Group, op.Verb)
		}
		flags := map[string]bool{}
		optional := false
		for _, a := range op.Args {
			if a.Kind == c6Secret {
				// A secret is asked for or read from standard input: its flag takes no value.
				if a.Flag == "" || !strings.HasSuffix(a.Flag, "-stdin") {
					t.Errorf("%s %s: the secret %s has no -stdin flag", op.Group, op.Verb, a.Name)
				}
				continue
			}
			if a.Flag != "" {
				if flags[a.Flag] || a.Help == "" {
					t.Errorf("%s %s: --%s is there twice, or says nothing", op.Group, op.Verb, a.Flag)
				}
				flags[a.Flag] = true
				if strings.Contains(op.Path, "{"+a.Name+"}") {
					t.Errorf("%s %s: %s is part of the path and has to be a word, not a flag", op.Group, op.Verb, a.Name)
				}
				continue
			}
			if a.Req && optional {
				t.Errorf("%s %s: %s is required after a word that is not", op.Group, op.Verb, a.Name)
			}
			optional = optional || !a.Req
		}
		// What the server's shell keeps is not here under any name.
		for _, never := range []string{"uninstall", "export", "import", "unlock", "passphrase"} {
			if strings.Contains(op.Verb, never) || strings.Contains(op.Path, never) {
				t.Errorf("%s %s (%s): the server's shell only", op.Group, op.Verb, op.Path)
			}
		}
	}
	if len(routes) != cipi6APIOperations {
		t.Errorf("%d routes for the API's %d operations", len(routes), cipi6APIOperations)
	}
	// Encryption is read and nothing else; the SSH port has no one-step move.
	for _, op := range cipi6Ops {
		if op.Group == "encryption" && (op.Method != "GET" || op.Verb != "status") {
			t.Errorf("encryption %s: only its status is read", op.Verb)
		}
		if op.Group == "ssh-port" && op.Verb == "move" && op.Confirm == "" {
			t.Error("ssh-port move runs without being confirmed")
		}
	}
	// Every command is made, under the root or under db and cache.
	for _, path := range [][]string{{"shield", "apply"}, {"db", "pitr", "recover"}, {"db", "slowlog", "digest"}, {"cache", "warm"}, {"mailer", "domain", "add"}, {"storage", "bucket", "create"}, {"balancer", "deploy"}, {"secscan", "tools", "install"}} {
		c, _, err := rootCmd.Find(path)
		if err != nil || c == nil || c.Name() != path[len(path)-1] {
			t.Errorf("cipi-cli %s is not a command: %v", strings.Join(path, " "), err)
		}
	}
}

func TestCipi6SendsWhatTheAPITakes(t *testing.T) {
	noTerminal(t, false)
	for _, tc := range []struct {
		group, verb string
		args        []string
		method      string
		path        string
		query       string
		body        string
	}{
		{"shield", "apply", []string{"shop", `{"waf":{"mode":"detect"},"block":[]}`}, "PUT", "/api/apps/shop/shield", "", `{"rules":{"block":[],"waf":{"mode":"detect"}}}`},
		{"shield", "events", []string{"shop", "--limit=50", "--action=would-block"}, "GET", "/api/apps/shop/waf/events", "action=would-block&limit=50", ""},
		{"shield", "test", []string{"shop", "/search?q=<x>", "--method=POST"}, "", "", "", ""},
		{"shield", "test", []string{"shop", "/search?q=1", "--method=POST", "--ip=203.0.113.7"}, "POST", "/api/apps/shop/waf/test", "", `{"ip":"203.0.113.7","method":"POST","path":"/search?q=1"}`},
		{"secscan", "scan", []string{"shop", "--profile=deep"}, "POST", "/api/apps/shop/secscan/scan", "", `{"profile":"deep"}`},
		{"secscan", "set", []string{"shop", "profile=deep", "errors=off"}, "PUT", "/api/apps/shop/secscan", "", `{"settings":{"errors":"off","profile":"deep"}}`},
		{"secscan", "issue", []string{"shop", "SHOP-12", "false-positive", "--note=a test fixture"}, "PUT", "/api/apps/shop/secscan/issues/SHOP-12", "", `{"note":"a test fixture","status":"false-positive"}`},
		{"secscan", "report", []string{"shop"}, "GET", "/api/apps/shop/secscan/report", "", ""},
		{"secscan", "report", []string{"shop", "20261218-101500"}, "GET", "/api/apps/shop/secscan/reports/20261218-101500", "", ""},
		{"balancer", "create", []string{"shoplb", "10.0.0.11", "10.0.0.12:8080", "--domain=shop.example.com", "--health=/up", "--aliases=www.shop.example.com,m.shop.example.com"}, "POST", "/api/balancers", "",
			`{"aliases":["www.shop.example.com","m.shop.example.com"],"backends":["10.0.0.11","10.0.0.12:8080"],"domain":"shop.example.com","health":"/up","name":"shoplb"}`},
		{"balancer", "create", []string{"dblb", "10.0.0.21:3306", "--tcp", "--port=3307", "--health-tcp"}, "POST", "/api/balancers", "", `{"backends":["10.0.0.21:3306"],"health_tcp":true,"name":"dblb","port":3307,"tcp":true}`},
		{"balancer", "drain", []string{"shoplb", "10.0.0.11:80"}, "POST", "/api/balancers/shoplb/backends/10.0.0.11:80/drain", "", ""},
		{"balancer", "maintenance", []string{"shoplb", "on"}, "PUT", "/api/balancers/shoplb/maintenance", "", `{"enabled":true}`},
		{"optimizer", "apply", []string{"shop"}, "PUT", "/api/apps/shop/optimizer/rules", "", ""},
		{"optimizer", "off", []string{"shop"}, "PUT", "/api/apps/shop/optimizer", "", `{"enabled":false}`},
		{"optimizer", "rollback", []string{"shop", "3"}, "POST", "/api/apps/shop/optimizer/rollback", "", `{"version":3}`},
		{"traffic", "timing", nil, "GET", "/api/traffic/timing", "", ""},
		{"traffic", "timing", []string{"on"}, "PUT", "/api/traffic/timing", "", `{"enabled":true}`},
		{"analytics", "show", []string{"shop", "--from=2026-11-01", "--to=2026-11-30", "--top=20"}, "GET", "/api/apps/shop/analytics", "from=2026-11-01&to=2026-11-30&top=20", ""},
		{"db pitr", "recover", []string{"shop_db", "--ago=15m", "--as=shop_before", "--skip-refused"}, "POST", "/api/dbs/shop_db/pitr/recover", "", `{"ago":"15m","as":"shop_before","skip_refused":true}`},
		{"db slowlog", "digest", []string{"--app=shop", "--range=24h"}, "GET", "/api/dbs/slowlog/digest", "app=shop&range=24h", ""},
		{"wp", "update", []string{"blog", "--what=plugins", "--only=akismet,woocommerce"}, "POST", "/api/apps/blog/wordpress/update", "", `{"only":["akismet","woocommerce"],"what":"plugins"}`},
		{"docker", "add", []string{"mail", "--preset=mailpit", "--app=shop", "--env", "TZ=Europe/Rome", "--env", "LIST=a,b"}, "POST", "/api/docker/services", "", `{"app":"shop","env":{"LIST":"a,b","TZ":"Europe/Rome"},"name":"mail","preset":"mailpit"}`},
		{"docker", "add", []string{"worker", "--image=ghcr.io/acme/worker:1.4", "--port=9000,9001", "--volume=/data", "--command=worker --queue=high"}, "POST", "/api/docker/services", "", `{"command":"worker --queue=high","image":"ghcr.io/acme/worker:1.4","name":"worker","port":"9000,9001","volume":"/data"}`},
		{"docker", "add", []string{"stack", "--git=git@github.com:acme/stack.git", "--branch=main", "--path=deploy"}, "POST", "/api/docker/services", "", `{"branch":"main","git":"git@github.com:acme/stack.git","name":"stack","path":"deploy"}`},
		{"docker", "add", []string{"shop", "--staged", "--memory=1g"}, "POST", "/api/docker/services", "", `{"memory":"1g","name":"shop","staged":true}`},
		{"docker", "key", []string{"stack"}, "POST", "/api/docker/keys/stack", "", ``},
		{"docker", "logout", []string{"ghcr.io"}, "DELETE", "/api/docker/registries/ghcr.io", "", ``},
		{"docker", "logs", []string{"shop", "--container=web"}, "GET", "/api/docker/services/shop/logs", "container=web", ``},
		{"mailer", "check", nil, "GET", "/api/mailer/check", "", ""},
		{"mailer", "check", []string{"shop.example.com"}, "GET", "/api/mailer/check", "domain=shop.example.com", ""},
		{"mailer", "install", []string{"mail.example.com", "--port=2525", "--implicit=off"}, "POST", "/api/mailer/install", "", `{"hostname":"mail.example.com","implicit":"off","port":2525}`},
		{"mailer", "access", []string{"10.0.0.5", "10.1.0.0/16"}, "PUT", "/api/mailer/access", "", `{"addresses":["10.0.0.5","10.1.0.0/16"]}`},
		{"mailer", "off", nil, "PUT", "/api/mailer/enabled", "", `{"enabled":false}`},
		{"mailer domain", "add", []string{"shop.example.com", "--limit=5000"}, "POST", "/api/mailer/domains", "", `{"domain":"shop.example.com","limit":5000}`},
		{"mailer domain", "limit", []string{"shop.example.com", "0"}, "PUT", "/api/mailer/domains/shop.example.com/limit", "", `{"limit":0}`},
		{"mailer user", "remove", []string{"news@shop.example.com", "--yes"}, "DELETE", "/api/mailer/users/news@shop.example.com", "", ""},
		{"mailer", "test", []string{"hello@shop.example.com", "you@example.net"}, "POST", "/api/mailer/test", "", `{"from":"hello@shop.example.com","to":"you@example.net"}`},
		{"mailer queue", "delete", []string{"4F2B1C0A9D"}, "DELETE", "/api/mailer/queue/4F2B1C0A9D", "", ""},
		{"mailer", "log", []string{"--hours=48", "--domain=shop.example.com"}, "GET", "/api/mailer/log", "domain=shop.example.com&hours=48", ""},
		{"storage bucket", "create", []string{"media", "--quota=20G"}, "POST", "/api/storage/buckets", "", `{"name":"media","quota":"20G"}`},
		{"storage bucket", "quota", []string{"media", "none", "--max-objects=none"}, "PUT", "/api/storage/buckets/media/quota", "", `{"max_objects":"none","quota":"none"}`},
		{"storage", "link", []string{"media", "shop"}, "PUT", "/api/storage/buckets/media/apps/shop", "", ""},
		{"storage", "link", []string{"media", "backoffice", "--scope=read", "--no-env"}, "PUT", "/api/storage/buckets/media/apps/backoffice", "", `{"no_env":true,"scope":"read"}`},
		{"storage", "allow", []string{"media", "GK0123456789abcdef01234567", "--scope=write"}, "PUT", "/api/storage/buckets/media/keys/GK0123456789abcdef01234567", "", `{"scope":"write"}`},
		{"storage", "lifecycle", []string{"media", "--expire-days=30", "--prefix=tmp/", "--abort-days=7"}, "PUT", "/api/storage/buckets/media/lifecycle", "", `{"abort_days":7,"expire_days":30,"prefix":"tmp/"}`},
		{"storage", "cors", []string{"media", "https://shop.example.com", "https://*.example.org"}, "PUT", "/api/storage/buckets/media/cors", "", `{"origins":["https://shop.example.com","https://*.example.org"]}`},
		{"storage", "public", []string{"media", "--domain=media.example.com"}, "PUT", "/api/storage/buckets/media/public", "", `{"domain":"media.example.com"}`},
		{"storage", "endpoint", []string{"s3.example.com"}, "PUT", "/api/storage/endpoint", "", `{"domain":"s3.example.com"}`},
		{"ssh-port", "move", []string{"2222", "--yes"}, "PUT", "/api/ssh/port", "", `{"port":2222}`},
		{"real-ip", "proxy", []string{"10.0.0.5", "--header=X-Real-IP"}, "PUT", "/api/firewall/real-ip/proxy", "", `{"addresses":["10.0.0.5"],"header":"X-Real-IP"}`},
		{"cache", "params", []string{"shop", "aff_id", "ref"}, "PUT", "/api/apps/shop/cache/params", "", `{"params":["aff_id","ref"]}`},
		{"cache", "warm", []string{"shop", "on", "--max=50"}, "PUT", "/api/apps/shop/cache/warm", "", `{"enabled":true,"max":50}`},
	} {
		op := c6OpOf(t, tc.group, tc.verb)
		// A read, or a write that answers at once, gets an object; a job gets a job.
		data := ""
		if !op.Job || tc.method == "GET" {
			data = `{"ok":true}`
		}
		calls := jobServer(t, data)
		err := c6Exec(t, tc.group, tc.verb, tc.args...)
		name := tc.group + " " + tc.verb + " " + strings.Join(tc.args, " ")
		if tc.method == "" {
			if err == nil || len(*calls) != 0 {
				t.Errorf("%s: sent, and it is not what the value has to be (%v)", name, *calls)
			}
			continue
		}
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		first := (*calls)[0]
		if first.method != tc.method || first.path != tc.path || first.query != tc.query || first.body != tc.body {
			t.Errorf("%s:\n  sent %s %s ?%s %s\n  want %s %s ?%s %s", name, first.method, first.path, first.query, first.body, tc.method, tc.path, tc.query, tc.body)
		}
	}
}

// How a path and a query are built.
func TestCipi6QueryOfARead(t *testing.T) {
	op := c6OpOf(t, "analytics", "show")
	path, body, err := c6Request(op, map[string]interface{}{"name": "shop", "from": "2026-11-01", "to": "2026-11-30", "top": 20})
	if err != nil || body != nil || path != "/api/apps/shop/analytics?from=2026-11-01&to=2026-11-30&top=20" {
		t.Errorf("analytics show: %s %v %v", path, body, err)
	}
	path, _, _ = c6Request(c6OpOf(t, "shield", "events"), map[string]interface{}{"name": "shop", "path": "/blog?x=1&y=2"})
	if path != "/api/apps/shop/waf/events?path=%2Fblog%3Fx%3D1%26y%3D2" {
		t.Errorf("a path in a query is escaped: %s", path)
	}
	// A name cannot leave its place in the path.
	path, _, _ = c6Request(c6OpOf(t, "storage bucket", "show"), map[string]interface{}{"bucket": "media/../keys"})
	if path != "/api/storage/buckets/media%2F..%2Fkeys" {
		t.Errorf("a slash in a name is escaped: %s", path)
	}
	if _, _, err := c6Request(c6OpOf(t, "storage bucket", "show"), map[string]interface{}{}); err == nil {
		t.Error("a path without its value was built")
	}
}

func TestCipi6RefusesBeforeARequestIsMade(t *testing.T) {
	noTerminal(t, false)
	for _, tc := range []struct {
		group, verb string
		args        []string
		says        string
	}{
		{"shield", "show", []string{"shop; id"}, "is not an app"},
		{"shield", "show", []string{"Shop"}, "is not an app"},
		{"shield", "apply", []string{"shop", "[1,2]"}, "is a JSON object"},
		{"shield", "apply", []string{"shop", "/nonexistent/rules.json"}, "no such file"},
		{"shield", "apply", []string{"shop", `{"x":"` + strings.Repeat("a", 100001) + `"}`}, "too large"},
		{"shield", "events", []string{"shop", "--limit=5000"}, "--limit is a number, 1 to 1000"},
		{"shield", "events", []string{"shop", "--action=deleted"}, "--action is one of"},
		{"waf", "failure", []string{"maybe"}, "mode is one of: open, closed"},
		{"secscan", "scan", []string{"shop", "--profile=nuclear"}, "--profile is one of"},
		{"secscan", "issue", []string{"shop", "../x", "ack"}, "is not an issue"},
		{"secscan", "set", []string{"shop", "profile"}, "is not <name>=<value>"},
		{"balancer", "create", []string{"shoplb"}, "usage: cipi-cli balancer create"},
		{"balancer", "create", []string{"shoplb", "10.0.0.1 --tcp"}, "is not a host"},
		{"balancer", "maintenance", []string{"shoplb", "maybe"}, "enabled is on or off"},
		{"optimizer", "rollback", []string{"shop", "1 --file=/etc/passwd"}, "version is a number"},
		{"analytics", "show", []string{"shop", "--range=10y"}, "--range is one of"},
		{"analytics", "show", []string{"shop", "--from=yesterday"}, "is not a day"},
		{"db pitr", "recover", []string{"shop_db", "--to=2026-12-18 14:30:00' --purge"}, "is not a moment"},
		{"docker", "add", []string{"mail"}, "one of --preset, --image, --git, --staged is required"},
		{"docker", "add", []string{"mail", "--preset=mailpit", "--image=nginx:1"}, "and one only"},
		{"docker", "add", []string{"svc", "--image=a/../b:1", "--port=80"}, "is not an image"},
		{"docker", "add", []string{"svc", "--image=a//b:1", "--port=80"}, "is not an image"},
		{"docker", "add", []string{"svc", "--image=x:1", "--port=80", "--volume=/data/../etc"}, "is not a folder of the container"},
		{"docker", "add", []string{"svc", "--git=file:///etc"}, "is not a repository"},
		{"docker", "add", []string{"svc", "--git=https://user:tok@github.com/a/b.git"}, "is not a repository"},
		{"docker", "add", []string{"svc", "--git=https://github.com/a/b.git", "--path=../../etc"}, "is not a path in the repository"},
		{"docker", "add", []string{"svc", "--git=https://github.com/a/b.git", "--branch=--upload-pack=id"}, "is not a branch or a tag"},
		{"docker", "stage", []string{"svc", "/nonexistent/compose.yml"}, "no such file"},
		{"docker", "login", []string{"GHCR.io", "--username=a"}, "is not a registry"},
		{"docker", "add", []string{"mail", "--preset=evil/image"}, "--preset is one of"},
		{"docker", "add", []string{"mail", "--preset=mailpit", "--env", "BAD KEY=x"}, "is not <name>=<value>"},
		{"mailer", "install", []string{"Mail.Example.com"}, "is not a domain"},
		{"mailer user", "add", []string{"news"}, "is not a user of the mail service"},
		{"mailer", "test", []string{"hello@shop.example.com", "-f@evil.example"}, "unknown shorthand flag"},
		{"mailer", "test", []string{"hello@shop.example.com", "--", "-f@evil.example"}, "is not an email address"},
		{"mailer queue", "delete", []string{"--all"}, ""},
		{"storage bucket", "create", []string{"Media"}, "is not a bucket"},
		{"storage bucket", "quota", []string{"media", "lots"}, "is not a size"},
		{"storage", "allow", []string{"media", "uploads", "--scope=admin"}, "--scope is one of"},
		{"storage", "link", []string{"media", "shop", "--scope=full"}, "--scope is one of: read, write, read-write"},
		{"storage", "cors", []string{"media", "javascript:alert(1)"}, "is not an origin"},
		{"storage", "public", []string{"media"}, "--domain is required"},
		{"storage", "lifecycle", []string{"media", "--expire-days=0"}, "--expire-days is a number, 1 to 99999"},
		{"real-ip", "url", []string{"http://plain.example.com/x"}, "is not an https:// address"},
		{"ssh-port", "move", []string{"2222"}, "pass --yes to go ahead"},
		{"shield", "off", []string{"shop"}, "pass --yes to go ahead"},
		{"storage bucket", "delete", []string{"media"}, "pass --yes to go ahead"},
		{"mailer queue", "clear", nil, "pass --yes to go ahead"},
		{"shield", "show", []string{"shop", "extra"}, "usage: cipi-cli shield show"},
	} {
		calls := jobServer(t, `{"ok":true}`)
		err := c6Exec(t, tc.group, tc.verb, tc.args...)
		name := tc.group + " " + tc.verb + " " + strings.Join(tc.args, " ")
		if err == nil || !strings.Contains(err.Error(), tc.says) {
			t.Errorf("%s: %v (wanted %q)", name, err, tc.says)
		}
		if len(*calls) != 0 {
			t.Errorf("%s: a request was made: %v", name, *calls)
		}
	}
}

func TestCipi6SecretsAreNeverArguments(t *testing.T) {
	op := c6OpOf(t, "mailer relay", "set")
	c := c6Command(op)
	// No flag of the command takes the password as a value.
	for _, name := range []string{"password", "pass", "secret"} {
		if c.Flags().Lookup(name) != nil {
			t.Errorf("mailer relay set has --%s", name)
		}
	}
	if f := c.Flags().Lookup("password-stdin"); f == nil || f.Value.Type() != "bool" {
		t.Fatal("mailer relay set has no --password-stdin switch")
	}
	_ = c.Flags().Set("user", "apikey")
	_ = c.Flags().Set("port", "2525")
	in, err := c6Collect(op, c, []string{"smtp.relay.example.com"}, strings.NewReader(""))
	if err != nil || in["password"] != nil {
		t.Fatalf("collect: %v %v", in, err)
	}

	// Not a terminal, and nothing said about standard input: it is not guessed.
	noTerminal(t, false)
	if err := c6Secrets(op, c, in, strings.NewReader("p4ss\n")); err == nil || !strings.Contains(err.Error(), "never given as an argument") {
		t.Errorf("a password was read without being asked for: %v", err)
	}
	_ = c.Flags().Set("password-stdin", "true")
	if err := c6Secrets(op, c, in, strings.NewReader("p4ss w0rd!\nsecond line\n")); err != nil || in["password"] != "p4ss w0rd!" {
		t.Errorf("from standard input: %v %v", in["password"], err)
	}
	path, body, err := c6Request(op, in)
	want := map[string]interface{}{"host": "smtp.relay.example.com", "user": "apikey", "port": 2525, "password": "p4ss w0rd!"}
	if err != nil || path != "/api/mailer/relay" || !reflect.DeepEqual(body, want) {
		t.Errorf("relay: %s %v %v", path, body, err)
	}
	delete(in, "password")
	if err := c6Secrets(op, c, in, strings.NewReader("")); err == nil {
		t.Error("an empty password was taken")
	}
	if err := c6Secrets(op, c, in, strings.NewReader("a\x01b\n")); err == nil {
		t.Error("a password with a control character was taken")
	}
	// The same for the WPScan token.
	tok := c6OpOf(t, "secscan", "wpscan-token")
	tc := c6Command(tok)
	if tc.Flags().Lookup("token") != nil || tc.Flags().Lookup("token-stdin") == nil {
		t.Error("secscan wpscan-token: the token is a flag's value, or has no -stdin switch")
	}
}

// A compose file goes as its text, every line, from a file of this machine or standard input; a registry's token only
// from standard input.
func TestCipi6DockerSendsAComposeFileAndAToken(t *testing.T) {
	op := c6OpOf(t, "docker", "stage")
	c := c6Command(op)
	file := filepath.Join(t.TempDir(), "compose.yml")
	yml := "services:\n  web:\n    image: nginx:1.27\n    ports: [\"8080:80\"]\n"
	if err := os.WriteFile(file, []byte(yml), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{file, "-"} {
		in, err := c6Collect(op, c, []string{"shop", word}, strings.NewReader(yml))
		if err != nil || in["compose"] != yml {
			t.Errorf("%s: %v %v", word, in["compose"], err)
			continue
		}
		path, body, err := c6Request(op, in)
		if err != nil || path != "/api/docker/staged/shop" || !reflect.DeepEqual(body, map[string]interface{}{"compose": yml}) {
			t.Errorf("stage %s: %s %v %v", word, path, body, err)
		}
	}
	for _, bad := range []string{"", "   \n", "a\x00b", "\xff\xfe", strings.Repeat("#", 256*1024+1)} {
		if _, err := c6Collect(op, c, []string{"shop", "-"}, strings.NewReader(bad)); err == nil {
			t.Errorf("%.20q was sent as a compose file", bad)
		}
	}

	login := c6OpOf(t, "docker", "login")
	lc := c6Command(login)
	if lc.Flags().Lookup("password") != nil || lc.Flags().Lookup("password-stdin") == nil {
		t.Fatal("docker login: the token is a flag's value, or has no -stdin switch")
	}
	_ = lc.Flags().Set("username", "acme")
	_ = lc.Flags().Set("password-stdin", "true")
	in, err := c6Collect(login, lc, []string{"ghcr.io"}, strings.NewReader(""))
	if err == nil {
		long := strings.Repeat("t", 2000)
		err = c6Secrets(login, lc, in, strings.NewReader(long+"\n"))
		if err == nil && in["password"] != long {
			err = fmt.Errorf("the token was cut: %d", len(in["password"].(string)))
		}
	}
	path, body, _ := c6Request(login, in)
	if err != nil || path != "/api/docker/registries/ghcr.io" || body["username"] != "acme" {
		t.Errorf("login: %s %v %v", path, body, err)
	}
}

func TestCipi6ReadsJSONFromAFileOrStdin(t *testing.T) {
	a := c6Arg{Name: "rules", Kind: c6JSON}
	file := filepath.Join(t.TempDir(), "rules.json")
	if err := os.WriteFile(file, []byte("{\n  \"bots\": {},\n  \"block\": [\"/.env\"]\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, word := range []string{file, "-", `{"bots":{},"block":["/.env"]}`} {
		raw, err := c6ReadJSON(a, word, strings.NewReader(`{"bots": {}, "block": ["/.env"]}`))
		if err != nil || string(raw) != `{"block":["/.env"],"bots":{}}` {
			t.Errorf("%s: %s %v", word, raw, err)
		}
	}
	// An empty object stays an object: it is not sent as a list.
	if raw, _ := c6ReadJSON(a, "{}", nil); string(raw) != "{}" {
		t.Errorf("{}: %s", raw)
	}
	for _, bad := range []string{"[]", `"text"`, "{not json"} {
		if _, err := c6ReadJSON(a, "-", strings.NewReader(bad)); err == nil {
			t.Errorf("%q was taken as an object", bad)
		}
	}
}

func TestCipi6PrintsWhatItIsGiven(t *testing.T) {
	if got := c6Label("sent_today"); got != "Sent today" {
		t.Errorf("label: %q", got)
	}
	if s, ok := c6Scalar([]interface{}{"a", json.Number("2"), true}); !ok || s != "a, 2, yes" {
		t.Errorf("a list of plain values: %q %v", s, ok)
	}
	if _, ok := c6Scalar([]interface{}{map[string]interface{}{"a": 1}}); ok {
		t.Error("a list of objects was said on one line")
	}
	if got := c6Compact(map[string]interface{}{"bytes": json.Number("5000000000"), "objects": nil}); got != "bytes: 5000000000" {
		t.Errorf("compact: %q", got)
	}
	if got := c6Bytes(5_200_000_000); got != "5.2 GB" {
		t.Errorf("bytes: %q", got)
	}
	if got := c6Fill("Port {port} for '{name}': {enabled}", map[string]interface{}{"port": 2222, "name": "shop", "enabled": true}); got != "Port 2222 for 'shop': on" {
		t.Errorf("fill: %q", got)
	}
	if got := c6Quota(map[string]interface{}{"bytes": json.Number("20000000000"), "objects": json.Number("100000")}); got != "20.0 GB, 100000 objects" {
		t.Errorf("quota: %q", got)
	}
}

// ── a deploy behind a balancer ──

func TestBalancerDeployFindsEachBackendsProfile(t *testing.T) {
	backends := []lbBackend{
		{ID: "1", Label: "web1", Address: "10.0.0.11", Port: "443", State: "up", Serving: true},
		{ID: "2", Label: "", Address: "web2.example.com", Port: "443", State: "up", Serving: true},
		{ID: "3", Label: "old", Address: "10.0.0.13", Port: "443", State: "up", Serving: true},
	}
	profiles := map[string]string{"web1": "panel1.example.com", "second": "web2.example.com", "third": "panel3.example.com", "lb": "lb.example.com"}

	steps, err := lbResolve(backends, map[string]string{"10.0.0.13": "third"}, profiles, nil)
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	got := []string{steps[0].Profile, steps[1].Profile, steps[2].Profile}
	if !reflect.DeepEqual(got, []string{"web1", "second", "third"}) {
		t.Errorf("by label, by address, as said: %v", got)
	}
	// A backend nobody answers for: nothing is started.
	if _, err := lbResolve(backends, nil, profiles, nil); err == nil || !strings.Contains(err.Error(), "no profile was found for #3 old (10.0.0.13)") {
		t.Errorf("an unresolved backend: %v", err)
	}
	// One profile for two backends would deploy twice on one server and never on the other.
	if _, err := lbResolve(backends, map[string]string{"3": "web1"}, profiles, nil); err == nil || !strings.Contains(err.Error(), "would deploy on two backends") {
		t.Errorf("a profile twice: %v", err)
	}
	if _, err := lbResolve(backends, map[string]string{"9": "web1"}, profiles, nil); err == nil || !strings.Contains(err.Error(), "has no backend 9") {
		t.Errorf("a backend that is not there: %v", err)
	}
	if _, err := lbResolve(backends, map[string]string{"3": "ghost"}, profiles, nil); err == nil || !strings.Contains(err.Error(), `no profile "ghost"`) {
		t.Errorf("a profile that is not there: %v", err)
	}
	only, err := lbResolve(backends, nil, profiles, []string{"web1"})
	if err != nil || len(only) != 1 || only[0].Backend.ID != "1" {
		t.Errorf("--only: %v %v", only, err)
	}
	if _, err := lbResolve(backends, nil, profiles, []string{"nope"}); err == nil {
		t.Error("--only with no backend was accepted")
	}
	if lbHost("https://Panel1.Example.com:8443/api") != "panel1.example.com" || lbHost("not a url") != "" {
		t.Error("the host of a profile's address")
	}
	if lbOthersServing(backends, "1") != 2 || lbOthersServing([]lbBackend{{ID: "1", Serving: true}}, "1") != 0 {
		t.Error("how many others take requests")
	}
}

// lbFleet is a balancer's server and the servers behind it, each a fake API.
type lbFleet struct {
	log     []string
	drained map[string]bool
	fail    map[string]bool // profile → its deploy fails
	clients map[string]*api.Client
	lb      *api.Client
}

func newLBFleet(t *testing.T, profiles ...string) *lbFleet {
	t.Helper()
	f := &lbFleet{drained: map[string]bool{}, fail: map[string]bool{}, clients: map[string]*api.Client{}}
	show := func() string {
		var rows []string
		for i, p := range profiles {
			id := string(rune('1' + i))
			state, serving := "up", "true"
			if f.drained[id] {
				state, serving = "drained", "false"
			}
			rows = append(rows, `{"id":`+id+`,"label":"`+p+`","address":"10.0.0.1`+id+`","port":443,"weight":1,"backup":false,"drain":`+map[bool]string{true: "true", false: "false"}[f.drained[id]]+`,"state":"`+state+`","serving":`+serving+`}`)
		}
		return `{"data":{"name":"shoplb","mode":"http","backends":[` + strings.Join(rows, ",") + `]}}`
	}
	lb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		switch {
		case strings.HasPrefix(p, "/api/jobs/"):
			_, _ = w.Write([]byte(`{"data":{"id":"j","status":"completed"}}`))
		case r.Method == "GET" && p == "/api/balancers/shoplb":
			_, _ = w.Write([]byte(show()))
		case strings.HasSuffix(p, "/drain"), strings.HasSuffix(p, "/undrain"):
			parts := strings.Split(p, "/")
			id, what := parts[len(parts)-2], parts[len(parts)-1]
			f.drained[id] = what == "drain"
			f.log = append(f.log, what+" "+id)
			w.WriteHeader(202)
			_, _ = w.Write([]byte(`{"job_id":"j"}`))
		case strings.HasSuffix(p, "/check"):
			w.WriteHeader(202)
			_, _ = w.Write([]byte(`{"job_id":"j"}`))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(lb.Close)
	f.lb = api.NewClientFromProfile(&config.Profile{Endpoint: lb.URL, Token: "t"})
	for _, p := range profiles {
		p := p
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.Method == "POST" && r.URL.Path == "/api/apps/shop/deploy":
				// While a server deploys, how many of the others are out of the balancer.
				out := 0
				for _, d := range f.drained {
					if d {
						out++
					}
				}
				f.log = append(f.log, "deploy "+p+" ("+string(rune('0'+out))+" out)")
				w.WriteHeader(202)
				_, _ = w.Write([]byte(`{"job_id":"d-` + p + `"}`))
			case strings.HasPrefix(r.URL.Path, "/api/jobs/"):
				if f.fail[p] {
					_, _ = w.Write([]byte(`{"data":{"id":"d","status":"failed","error":"composer install failed"}}`))
					return
				}
				_, _ = w.Write([]byte(`{"data":{"id":"d","status":"completed"}}`))
			default:
				w.WriteHeader(404)
			}
		}))
		t.Cleanup(srv.Close)
		f.clients[p] = api.NewClientFromProfile(&config.Profile{Endpoint: srv.URL, Token: "t"})
	}
	was, wasSleep := lbClientFor, lbSleep
	lbClientFor = func(profile string) (*api.Client, error) { return f.clients[profile], nil }
	lbSleep = func(time.Duration) {}
	t.Cleanup(func() { lbClientFor, lbSleep = was, wasSleep })
	return f
}

func (f *lbFleet) steps(t *testing.T) []lbStep {
	t.Helper()
	backends, err := lbShow(f.lb, "shoplb")
	if err != nil {
		t.Fatal(err)
	}
	profiles := map[string]string{}
	for p := range f.clients {
		profiles[p] = ""
	}
	steps, err := lbResolve(backends, nil, profiles, nil)
	if err != nil {
		t.Fatal(err)
	}
	return steps
}

func TestBalancerDeployGoesOneBackendAtATime(t *testing.T) {
	f := newLBFleet(t, "web1", "web2", "web3")
	if err := lbDeploy(f.lb, "shoplb", "shop", f.steps(t), lbOptions{HealthyWait: 5 * time.Second}); err != nil {
		t.Fatalf("deploy: %v", err)
	}
	want := []string{"drain 1", "deploy web1 (1 out)", "undrain 1", "drain 2", "deploy web2 (1 out)", "undrain 2", "drain 3", "deploy web3 (1 out)", "undrain 3"}
	if !reflect.DeepEqual(f.log, want) {
		t.Errorf("the order:\n  got  %v\n  want %v", f.log, want)
	}
	for id, d := range f.drained {
		if d {
			t.Errorf("backend %s was left out of the balancer", id)
		}
	}
}

func TestBalancerDeployStopsAtTheFirstFailure(t *testing.T) {
	f := newLBFleet(t, "web1", "web2", "web3")
	f.fail["web2"] = true
	err := lbDeploy(f.lb, "shoplb", "shop", f.steps(t), lbOptions{HealthyWait: 5 * time.Second})
	if err == nil || !strings.Contains(err.Error(), "composer install failed") {
		t.Fatalf("a failed deploy went unnoticed: %v", err)
	}
	// web2 is put back on the release it had; web3 is never touched.
	want := []string{"drain 1", "deploy web1 (1 out)", "undrain 1", "drain 2", "deploy web2 (1 out)", "undrain 2"}
	if !reflect.DeepEqual(f.log, want) {
		t.Errorf("after a failure:\n  got  %v\n  want %v", f.log, want)
	}

	// --keep-drained leaves it out.
	f = newLBFleet(t, "web1", "web2")
	f.fail["web1"] = true
	_ = lbDeploy(f.lb, "shoplb", "shop", f.steps(t), lbOptions{HealthyWait: 5 * time.Second, KeepDrained: true})
	if !reflect.DeepEqual(f.log, []string{"drain 1", "deploy web1 (1 out)"}) || !f.drained["1"] {
		t.Errorf("--keep-drained: %v %v", f.log, f.drained)
	}
}

func TestBalancerDeployLeavesWhatItFound(t *testing.T) {
	// A backend someone drained is deployed on, and not put back by this.
	f := newLBFleet(t, "web1", "web2")
	f.drained["1"] = true
	steps := f.steps(t)
	if err := lbDeploy(f.lb, "shoplb", "shop", steps, lbOptions{HealthyWait: 5 * time.Second}); err != nil {
		t.Fatalf("deploy: %v", err)
	}
	// web2 is the only one serving: it is not taken out, or nothing would answer.
	want := []string{"deploy web1 (1 out)", "deploy web2 (1 out)"}
	if !reflect.DeepEqual(f.log, want) || !f.drained["1"] {
		t.Errorf("a drained backend and a last one serving:\n  got  %v (%v)\n  want %v", f.log, f.drained, want)
	}

	// A single backend: deployed on without a drain.
	f = newLBFleet(t, "web1")
	if err := lbDeploy(f.lb, "shoplb", "shop", f.steps(t), lbOptions{HealthyWait: 5 * time.Second}); err != nil || !reflect.DeepEqual(f.log, []string{"deploy web1 (0 out)"}) {
		t.Errorf("a single backend: %v %v", f.log, err)
	}
}

func TestBalancerDeployCommandAsksFirst(t *testing.T) {
	for _, name := range []string{"server", "only", "drain-wait", "healthy-wait", "keep-drained", "dry-run", "yes"} {
		if balancerDeployCmd.Flags().Lookup(name) == nil {
			t.Errorf("balancer deploy has no --%s", name)
		}
	}
	var _ *cobra.Command = balancerDeployCmd
	if !strings.Contains(balancerDeployCmd.Long, "one at a time") || !strings.Contains(balancerDeployCmd.Long, "deploy-manage on each backend's") {
		t.Error("the help does not say how it goes, or which abilities it takes")
	}
}

// A backup profile keeps the buckets of Cipi Storage: --buckets and the storage scope go to the panel as they are.
func TestBackupProfileBuckets(t *testing.T) {
	c := &cobra.Command{Use: "x"}
	addBackupProfileFlags(c)
	if err := c.Flags().Set("scope", "storage"); err != nil {
		t.Fatal(err)
	}
	if err := c.Flags().Set("buckets", "media,docs-*"); err != nil {
		t.Fatal(err)
	}
	body := backupProfileBody(c)
	got, _ := body["buckets"].([]string)
	if body["scope"] != "storage" || strings.Join(got, "|") != "media|docs-*" {
		t.Fatalf("body = %#v", body)
	}

	e := &cobra.Command{Use: "y"}
	addBackupProfileFlags(e)
	if err := e.Flags().Set("buckets", ""); err != nil {
		t.Fatal(err)
	}
	if b, ok := backupProfileBody(e)["buckets"].([]string); !ok || len(b) != 0 {
		t.Fatalf(`--buckets "" must send an empty list (it clears it): %#v`, backupProfileBody(e)["buckets"])
	}

	var p backupProfile
	if err := json.Unmarshal([]byte(`{"name":"media","scope":"storage","buckets":["media"]}`), &p); err != nil || len(p.Buckets) != 1 || p.Buckets[0] != "media" {
		t.Fatalf("decode: %+v %v", p, err)
	}
	if !strings.Contains(backupProfileFlagsHelp, "--buckets media,docs-*") || !strings.Contains(backupProfileFlagsHelp, "all|files|db|storage") {
		t.Fatal("help: --buckets and the storage scope")
	}
}
