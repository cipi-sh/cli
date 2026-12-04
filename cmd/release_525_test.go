package cmd

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cipi-sh/cli/internal/api"
	"github.com/cipi-sh/cli/internal/config"
)

const (
	testCertPEM  = "-----BEGIN CERTIFICATE-----\nMIIBleaf\n-----END CERTIFICATE-----\n"
	testChainPEM = "-----BEGIN CERTIFICATE-----\nMIIBintermediate\n-----END CERTIFICATE-----\n"
	testKeyPEM   = "-----BEGIN PRIVATE KEY-----\nMIIEsecret\n-----END PRIVATE KEY-----\n"
	testRSAKey   = "-----BEGIN RSA PRIVATE KEY-----\nMIIEold\n-----END RSA PRIVATE KEY-----\n"
)

func TestPEMLabels(t *testing.T) {
	got := pemLabels(strings.ReplaceAll(testCertPEM+testChainPEM+testRSAKey, "\n", "\r\n"))
	if want := []string{"CERTIFICATE", "CERTIFICATE", "RSA PRIVATE KEY"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("pemLabels = %v, want %v", got, want)
	}
	if got := pemLabels("not pem at all"); got != nil {
		t.Fatalf("pemLabels of plain text = %v", got)
	}
}

func TestSSLCustomCheck(t *testing.T) {
	for name, c := range map[string][3]string{
		"a certificate and its key": {testCertPEM, testKeyPEM, ""},
		"a full chain":              {testCertPEM + testChainPEM, testKeyPEM, ""},
		"the chain apart":           {testCertPEM, testKeyPEM, testChainPEM},
		"an RSA key":                {testCertPEM, testRSAKey, ""},
		"a blank chain":             {testCertPEM, testKeyPEM, "  \n"},
	} {
		if err := sslCustomCheck(c[0], c[1], c[2]); err != nil {
			t.Errorf("%s: refused: %v", name, err)
		}
	}

	encrypted := "-----BEGIN ENCRYPTED PRIVATE KEY-----\nx\n-----END ENCRYPTED PRIVATE KEY-----\n"
	legacyEncrypted := "-----BEGIN RSA PRIVATE KEY-----\nProc-Type: 4,ENCRYPTED\nDEK-Info: AES-256-CBC,00\n\nx\n-----END RSA PRIVATE KEY-----\n"
	for name, c := range map[string]struct {
		cert, key, chain, want string
	}{
		"what is not a certificate":      {"MIIBnotpem", testKeyPEM, "", "--cert is not a PEM certificate"},
		"a key given as the certificate": {testKeyPEM, testKeyPEM, "", "--cert is not a PEM certificate"},
		"a key with the certificate":     {testCertPEM + testKeyPEM, testKeyPEM, "", "--cert holds a private key"},
		"what is not a key":              {testCertPEM, "secret", "", "--key is not a PEM private key"},
		"a certificate given as the key": {testCertPEM, testCertPEM, "", "--key is not a PEM private key"},
		"two keys":                       {testCertPEM, testKeyPEM + testRSAKey, "", "more than one key"},
		"a key with a passphrase":        {testCertPEM, encrypted, "", "passphrase"},
		"an old key with a passphrase":   {testCertPEM, legacyEncrypted, "", "passphrase"},
		"a key in the chain":             {testCertPEM, testKeyPEM, testKeyPEM, "--chain holds a private key"},
		"a chain that is not one":        {testCertPEM, testKeyPEM, "hello", "--chain is not a PEM certificate"},
		"more than the server reads":     {testCertPEM + strings.Repeat("A", sslCustomMaxBytes), testKeyPEM, "", "more than 256 KB"},
	} {
		err := sslCustomCheck(c.cert, c.key, c.chain)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v, want an error with %q", name, err, c.want)
			continue
		}
		if strings.Contains(err.Error(), "MIIEsecret") || strings.Contains(err.Error(), "MIIEold") {
			t.Errorf("%s: the error quotes the key: %v", name, err)
		}
	}
}

func TestSSLCustomBody(t *testing.T) {
	dir := t.TempDir()
	write := func(name, content string) string {
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	cert, key, chain := write("cert.pem", testCertPEM), write("key.pem", testKeyPEM), write("chain.pem", testChainPEM)

	body, err := sslCustomBody(cert, key, "")
	if err != nil || !reflect.DeepEqual(body, map[string]interface{}{"certificate": testCertPEM, "private_key": testKeyPEM}) {
		t.Fatalf("certificate and key: %v, %v", body, err)
	}
	body, err = sslCustomBody(cert, key, chain)
	if err != nil || body["chain"] != testChainPEM {
		t.Fatalf("with a chain: %v, %v", body, err)
	}

	for name, c := range map[string]struct {
		cert, key, chain, want string
	}{
		"no certificate":       {"", key, "", "--cert is required"},
		"no key":               {cert, "", "", "--key is required"},
		"a file that is gone":  {filepath.Join(dir, "nope.pem"), key, "", "is not a readable file"},
		"a directory":          {dir, key, "", "is not a readable file"},
		"a chain that is gone": {cert, key, filepath.Join(dir, "nope.pem"), "--chain"},
		"the two swapped":      {key, cert, "", "--cert is not a PEM certificate"},
		"a file far too large": {write("big.pem", strings.Repeat("A", sslCustomMaxBytes+1)), key, "", "more than 256 KB"},
	} {
		body, err := sslCustomBody(c.cert, c.key, c.chain)
		if err == nil || body != nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: got %v / %v, want an error with %q", name, body, err, c.want)
		}
	}
}

func TestSSLCustomSummary(t *testing.T) {
	if got := sslCustomSummary(sslCustomCertificate{App: "shop"}); !reflect.DeepEqual(got, [][2]string{{"Certificate", "none of your own"}}) {
		t.Fatalf("none: %v", got)
	}
	days := 12
	c := sslCustomCertificate{
		App: "shop", Installed: true, Active: true, Names: []string{"shop.example.com", "www.shop.example.com"},
		Issuer: strPtr("CN=Example CA"), NotAfter: strPtr("Dec 16 12:00:00 2026 GMT"), DaysLeft: &days, ChainLength: 2, Fingerprint: strPtr("AB:CD"),
	}
	want := [][2]string{
		{"Certificate", "your own"},
		{"Served", "yes"},
		{"Names", "shop.example.com, www.shop.example.com"},
		{"Issuer", "CN=Example CA"},
		{"Expires", "Dec 16 12:00:00 2026 GMT — 12 day(s) left"},
		{"Chain", "2 certificate(s)"},
		{"SHA-256", "AB:CD"},
	}
	if got := sslCustomSummary(c); !reflect.DeepEqual(got, want) {
		t.Fatalf("installed: %v, want %v", got, want)
	}

	// Expired, on the server but not served, alone without its chain.
	days = -3
	c.Active, c.ChainLength = false, 1
	got := sslCustomSummary(c)
	if !strings.HasPrefix(got[1][1], "no — ") || !strings.HasSuffix(got[4][1], "expired 3 day(s) ago") || !strings.Contains(got[5][1], "without its chain") {
		t.Fatalf("expired, not served, no chain: %v", got)
	}
	// A self-signed certificate has no chain to miss, and is said to be one.
	c.SelfSigned = true
	got = sslCustomSummary(c)
	if got[4] != [2]string{"", "self-signed: browsers do not trust it"} || strings.Contains(got[6][1], "without its chain") {
		t.Fatalf("self-signed: %v", got)
	}
}

func TestSSLInstallBody(t *testing.T) {
	if sslInstallBody(false) != nil {
		t.Fatal("without --replace-custom the request has no body: what every server takes")
	}
	if got := sslInstallBody(true); !reflect.DeepEqual(got, map[string]interface{}{"replace_custom": true}) {
		t.Fatalf("--replace-custom: %v", got)
	}
}

// The requests the three commands make, against a server that answers as cipi/api does.
func TestSSLCustomRequests(t *testing.T) {
	type call struct{ method, path, body, auth string }
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls = append(calls, call{r.Method, r.URL.Path, string(b), r.Header.Get("Authorization")})
		w.Header().Set("Content-Type", "application/json")
		switch r.Method {
		case http.MethodPut:
			_, _ = w.Write([]byte(`{"data":{"app":"shop","installed":true,"active":true,"names":["shop.example.com"],"days_left":20,"chain_length":2},"notes":["It expires in 20 days"],"message":"Certificate installed"}`))
		case http.MethodDelete:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`{"error":"App 'shop' has no certificate of its own"}`))
		default:
			_, _ = w.Write([]byte(`{"data":{"app":"shop","installed":false,"active":false,"names":[],"chain_length":0}}`))
		}
	}))
	defer srv.Close()
	client := api.NewClientFromProfile(&config.Profile{Endpoint: srv.URL, Token: "t0ken"})

	var shown sslCustomResponse
	if err := client.Get(appAPIPath("shop", "/ssl/custom"), &shown); err != nil || shown.Data.Installed || shown.Data.App != "shop" {
		t.Fatalf("show: %+v, %v", shown, err)
	}

	dir := t.TempDir()
	cert, key := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	_ = os.WriteFile(cert, []byte(testCertPEM+testChainPEM), 0o600)
	_ = os.WriteFile(key, []byte(testKeyPEM), 0o600)
	body, err := sslCustomBody(cert, key, "")
	if err != nil {
		t.Fatal(err)
	}
	var installed sslCustomResponse
	if err := client.Put(appAPIPath("shop", "/ssl/custom"), body, &installed); err != nil {
		t.Fatalf("install: %v", err)
	}
	if !installed.Data.Active || installed.Data.DaysLeft == nil || *installed.Data.DaysLeft != 20 || !reflect.DeepEqual(installed.Notes, []string{"It expires in 20 days"}) {
		t.Fatalf("install: %+v", installed)
	}

	var removed sslCustomResponse
	err = client.Delete(appAPIPath("shop", "/ssl/custom"), nil, &removed)
	if err == nil || !isHTTPStatus(err, 404) || !strings.Contains(err.Error(), "has no certificate of its own") {
		t.Fatalf("remove with nothing to remove: %v", err)
	}
	// That 404 is the app's, not a route an older cipi/api lacks: no hint to update it.
	if hint := featureErrorHint(err, sslCustomMinAPI, "ssl-manage"); strings.Contains(hint, "update cipi/api") {
		t.Fatalf("a 404 of the app is taken for a missing route: %s", hint)
	}

	if len(calls) != 3 {
		t.Fatalf("calls: %+v", calls)
	}
	want := []call{
		{"GET", "/api/apps/shop/ssl/custom", "", "Bearer t0ken"},
		{"PUT", "/api/apps/shop/ssl/custom", "", "Bearer t0ken"},
		{"DELETE", "/api/apps/shop/ssl/custom", "", "Bearer t0ken"},
	}
	for i, w := range want {
		if calls[i].method != w.method || calls[i].path != w.path || calls[i].auth != w.auth {
			t.Errorf("call %d: %+v, want %+v", i, calls[i], w)
		}
	}
	var sent map[string]string
	if err := json.Unmarshal([]byte(calls[1].body), &sent); err != nil {
		t.Fatalf("the install body is not JSON: %v", err)
	}
	if sent["certificate"] != testCertPEM+testChainPEM || sent["private_key"] != testKeyPEM || len(sent) != 2 {
		t.Fatalf("the install body: %v", sent)
	}
}

func TestSSLCustomCommands(t *testing.T) {
	names := map[string]bool{}
	for _, c := range sslCustomCmd.Commands() {
		names[c.Name()] = true
	}
	if !names["show"] || !names["install"] || !names["remove"] || len(names) != 3 {
		t.Fatalf("ssl custom has: %v", names)
	}
	for _, f := range []string{"cert", "key", "chain"} {
		if sslCustomInstallCmd.Flags().Lookup(f) == nil {
			t.Errorf("ssl custom install has no --%s", f)
		}
	}
	if sslCustomRemoveCmd.Flags().Lookup("yes") == nil || sslInstallCmd.Flags().Lookup("replace-custom") == nil {
		t.Fatal("ssl custom remove --yes, ssl install --replace-custom")
	}
	found := false
	for _, c := range sslCmd.Commands() {
		if c == sslCustomCmd {
			found = true
		}
	}
	if !found {
		t.Fatal("ssl custom is not under ssl")
	}
}

// ── Laravel Go ───────────────────────────────────────────────────────────

func TestResolveAppTypeLaravelGo(t *testing.T) {
	for name, c := range map[string]struct {
		flags appTypeFlags
		want  string
	}{
		"--go":                        {appTypeFlags{Go: true}, frameworkLaravelGo},
		"--framework laravel-go":      {appTypeFlags{Framework: "laravel-go"}, frameworkLaravelGo},
		"--go with its own flags":     {appTypeFlags{Go: true, NoQueue: true, NoScheduler: true, SSR: true, Node: "ssr", NoDB: true}, frameworkLaravelGo},
		"--go --go-main":              {appTypeFlags{Go: true, GoMain: "./cmd/server"}, frameworkLaravelGo},
		"--go --go-main .":            {appTypeFlags{Go: true, GoMain: "."}, frameworkLaravelGo},
		"--rust is still its own":     {appTypeFlags{Rust: true, SSR: true}, frameworkLaravelRust},
		"--go and the same framework": {appTypeFlags{Go: true, Framework: "laravel-go"}, frameworkLaravelGo},
	} {
		got, err := resolveAppType(c.flags)
		if err != nil || got != c.want {
			t.Errorf("%s: %q, %v; want %q", name, got, err, c.want)
		}
	}
	for name, c := range map[string]struct {
		flags appTypeFlags
		want  string
	}{
		"--go --rust":                    {appTypeFlags{Go: true, Rust: true}, "exclude each other"},
		"--go --framework symfony":       {appTypeFlags{Go: true, Framework: "symfony"}, "--go cannot be combined with --framework symfony"},
		"--go --custom":                  {appTypeFlags{Go: true, Custom: true}, "--go cannot be combined with --custom or --octane"},
		"--go --node spa":                {appTypeFlags{Go: true, Node: "spa"}, "a Laravel Go app is a server"},
		"--go --start":                   {appTypeFlags{Go: true, Start: "node x"}, "not for Laravel Go apps"},
		"--go --worker":                  {appTypeFlags{Go: true, Worker: "async"}, "a Laravel Go app has its queue worker"},
		"--go with a path out of it":     {appTypeFlags{Go: true, GoMain: "./cmd/../../etc"}, "--go-main takes the main package"},
		"--go with an absolute path":     {appTypeFlags{Go: true, GoMain: "/etc"}, "--go-main takes the main package"},
		"--go-main on a Laravel Rust":    {appTypeFlags{Rust: true, GoMain: "./cmd/server"}, "--go-main is for Laravel Go apps"},
		"--go-main on a Laravel app":     {appTypeFlags{GoMain: "./cmd/server"}, "--go-main is for Laravel Go apps"},
		"--rust --node spa, by its name": {appTypeFlags{Rust: true, Node: "spa"}, "--rust cannot be combined with --node spa: a Laravel Rust app is a server"},
	} {
		got, err := resolveAppType(c.flags)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %q, %v; want an error with %q", name, got, err, c.want)
		}
	}
}

func TestAppTypeBodyLaravelGo(t *testing.T) {
	body := map[string]interface{}{}
	appTypeBody(body, frameworkLaravelGo, "public", appTypeFlags{NoQueue: true, SSR: true, GoMain: "./cmd/server"})
	want := map[string]interface{}{"framework": "laravel-go", "queue": false, "ssr": true, "go_main": "./cmd/server"}
	if !reflect.DeepEqual(body, want) {
		t.Fatalf("a Laravel Go app: %v, want %v (no docroot: it serves itself)", body, want)
	}
	// The root of the repository is the default: not sent.
	body = map[string]interface{}{}
	appTypeBody(body, frameworkLaravelGo, "", appTypeFlags{GoMain: "."})
	if !reflect.DeepEqual(body, map[string]interface{}{"framework": "laravel-go"}) {
		t.Fatalf("--go-main .: %v", body)
	}
	// A Laravel Rust app never carries go_main.
	body = map[string]interface{}{}
	appTypeBody(body, frameworkLaravelRust, "", appTypeFlags{GoMain: "./cmd/server", SSR: true})
	if _, has := body["go_main"]; has || body["ssr"] != true {
		t.Fatalf("a Laravel Rust app: %v", body)
	}
}

func TestLaravelGoIsAnAppType(t *testing.T) {
	if !isAppTypeFramework("laravel-go") || !isCompiledFramework("laravel-go") || !isCompiledFramework("laravel-rust") || isCompiledFramework("symfony") || isCompiledFramework("next") {
		t.Fatal("laravel-go is an app type and, with laravel-rust, a compiled one")
	}
	if appFrameworkLabel("laravel-go") != "Laravel Go" || flagOfFramework("laravel-go") != "go" {
		t.Fatal("its label and its flag")
	}
	if got := appTypeName(map[string]interface{}{"framework": "laravel-go", "node": true, "node_mode": "ssr", "custom": true}); got != "Laravel Go" {
		t.Fatalf("apps list names it %q", got)
	}
	found := false
	for _, lt := range appLogTypes {
		if lt == "go" {
			found = true
		}
	}
	if !found || appsCreateCmd.Flags().Lookup("go") == nil || appsCreateCmd.Flags().Lookup("go-main") == nil || appsEditCmd.Flags().Lookup("go-main") == nil {
		t.Fatal("apps logs --type go; apps create --go, --go-main; apps edit --go-main")
	}
}

func TestGoStatusRows(t *testing.T) {
	if got := goSummary(goStatus{}); len(got) != 1 || !strings.Contains(got[0][1], "not installed") {
		t.Fatalf("no Go: %v", got)
	}
	s := goStatus{Installed: true, Version: strPtr("1.27.2"), Channel: "stable", MinVersion: strPtr("1.27"), MeetsMinimum: true}
	if got := goSummary(s); !reflect.DeepEqual(got, [][2]string{{"Go", "1.27.2 (stable)"}}) {
		t.Fatalf("Go: %v", got)
	}
	s.Version, s.MeetsMinimum = strPtr("1.26.9"), false
	if got := goSummary(s); len(got) != 2 || !strings.Contains(got[1][1], "Go 1.27 or later") {
		t.Fatalf("an old Go: %v", got)
	}

	port := 13800
	a := goApp{App: "gopher", Queue: true, Scheduler: true, SSR: true, SSRPort: &port, Reverb: true, Main: ".", BuiltWith: strPtr("1.27.2")}
	if got := goAppOptions(a); got != "queue, scheduler, ssr :13800, reverb" {
		t.Fatalf("options: %q", got)
	}
	if got := goAppOptions(goApp{}); got != "-" {
		t.Fatalf("nothing on: %q", got)
	}
	server := strPtr("1.27.2")
	if got := goAppBuiltWith(a, server); got != "1.27.2" {
		t.Fatalf("built with the server's Go: %q", got)
	}
	a.BuiltWith = strPtr("1.28.0")
	if got := goAppBuiltWith(a, server); got != "1.28.0 (its own)" {
		t.Fatalf("built with the Go its go.mod asks for: %q", got)
	}
	a.BuiltWith = nil
	if got := goAppBuiltWith(a, server); got != "not deployed yet" {
		t.Fatalf("no release yet: %q", got)
	}
}

func TestGoRequests(t *testing.T) {
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"installed":true,"version":"1.27.2","channel":"stable","root":"/opt/cipi/go","min_version":"1.27","meets_minimum":true,"apps":[{"app":"gopher","queue":true,"scheduler":true,"ssr":true,"ssr_port":13800,"reverb":false,"main":"./cmd/server","built_with":"1.28.0"}]}}`))
	}))
	defer srv.Close()
	client := api.NewClientFromProfile(&config.Profile{Endpoint: srv.URL, Token: "t0ken"})

	var result goResponse
	if err := client.Get("/api/go", &result); err != nil {
		t.Fatal(err)
	}
	apps := result.Data.Apps
	if !result.Data.Installed || len(apps) != 1 || apps[0].SSRPort == nil || *apps[0].SSRPort != 13800 || apps[0].Main != "./cmd/server" || apps[0].BuiltWith == nil || *apps[0].BuiltWith != "1.28.0" {
		t.Fatalf("GET /api/go: %+v", result.Data)
	}
	if got := appAPIPath("gopher", "/go/clean"); got != "/api/apps/gopher/go/clean" {
		t.Fatalf("the clean route: %s", got)
	}
	names := map[string]bool{}
	for _, c := range goCmd.Commands() {
		names[c.Name()] = true
	}
	if !names["status"] || !names["install"] || !names["update"] || !names["clean"] || names["remove"] || len(names) != 4 {
		t.Fatalf("go has: %v (and no remove: that is the server's)", names)
	}
	if len(calls) != 1 || calls[0] != "GET /api/go" {
		t.Fatalf("calls: %v", calls)
	}
}
