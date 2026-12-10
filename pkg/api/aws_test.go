package api

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

// cipi/api 1.58.0 (Cipi 5.30.0 on EC2): SES and S3 for an app.

func TestAwsAppPath(t *testing.T) {
	for suffix, want := range map[string]string{
		"":              "/api/apps/shop/aws",
		"/doctor":       "/api/apps/shop/aws/doctor",
		"/mail":         "/api/apps/shop/aws/mail",
		"/storage":      "/api/apps/shop/aws/storage",
		"/storage/sync": "/api/apps/shop/aws/storage/sync",
		"/keys/rotate":  "/api/apps/shop/aws/keys/rotate",
	} {
		if got := AwsAppPath("shop", suffix); got != want {
			t.Errorf("%q: %q", suffix, got)
		}
	}
	if got := AwsAppPath("a/b", ""); got != "/api/apps/a%2Fb/aws" {
		t.Errorf("the name is escaped: %q", got)
	}
}

func TestAwsMailBody(t *testing.T) {
	b, err := AwsMailBody(" Example.COM ", false)
	if err != nil || !reflect.DeepEqual(b, map[string]interface{}{"domain": "example.com"}) {
		t.Errorf("lower-cased, trimmed, no force: %v %v", b, err)
	}
	b, err = AwsMailBody("mail.example.co.uk", true)
	if err != nil || b["force"] != true || b["domain"] != "mail.example.co.uk" {
		t.Errorf("force: %v %v", b, err)
	}
	for _, bad := range []string{"", "example", "-x.com", "example.com';id", "exa mple.com", "example..com", "http://example.com"} {
		if _, err := AwsMailBody(bad, false); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestAwsPublicPrefixes(t *testing.T) {
	got, err := AwsPublicPrefixes("avatars/,media/public/", "avatars/ docs/")
	if err != nil || !reflect.DeepEqual(got, []string{"avatars/", "media/public/", "docs/"}) {
		t.Errorf("split, once each, in order: %v %v", got, err)
	}
	for _, none := range [][]string{nil, {""}, {"none"}} {
		got, err := AwsPublicPrefixes(none...)
		if err != nil || got == nil || len(got) != 0 {
			t.Errorf("%q: private, an empty list (never null): %v %v", none, got, err)
		}
	}
	for _, bad := range []string{"avatars", "/abs/", "a/../b/", "a//b/", "Avatars/", ".hidden/", "a b/"} {
		if _, err := AwsPublicPrefixes(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	many := []string{}
	for _, c := range "abcdefghijk" {
		many = append(many, string(c)+"/")
	}
	if _, err := AwsPublicPrefixes(strings.Join(many, ",")); err == nil || !strings.Contains(err.Error(), "at most 10") {
		t.Errorf("11 prefixes: %v", err)
	}
}

func TestAwsStorageAndSyncBodies(t *testing.T) {
	raw, _ := json.Marshal(AwsStorageBody(nil, false))
	if string(raw) != `{"public":[]}` {
		t.Errorf("private: %s", raw)
	}
	raw, _ = json.Marshal(AwsStorageBody([]string{"avatars/"}, true))
	if string(raw) != `{"force":true,"public":["avatars/"]}` {
		t.Errorf("public and force: %s", raw)
	}
	b, err := AwsSyncBody("storage/app/public", "media/")
	if err != nil || !reflect.DeepEqual(b, map[string]interface{}{"from": "storage/app/public", "to": "media/"}) {
		t.Errorf("from and to: %v %v", b, err)
	}
	if b, err := AwsSyncBody("", ""); err != nil || b != nil {
		t.Errorf("neither: no body (classic WordPress: wp-content/uploads): %v %v", b, err)
	}
	for _, bad := range [][2]string{{"../etc", ""}, {"/home/shop", ""}, {"a/../../b", ""}, {"x", "media"}, {"x", "/media/"}} {
		if _, err := AwsSyncBody(bad[0], bad[1]); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestAwsAnswersDecode(t *testing.T) {
	var app struct {
		Data AwsApp `json:"data"`
	}
	in := `{"data":{"app":"shop","target":"laravel","region":"eu-south-1","user":"cipi-shop","key_id":"AKIAEXAMPLE",
		"mail":{"domain":"example.com","attached":true,"created":true,"found":true,"verified":false,"dkim_status":"PENDING",
			"records":[{"type":"CNAME","name":"a._domainkey.example.com","value":"a.dkim.amazonses.com"}],"sandbox":true,"max_24h":200},
		"storage":null}}`
	if err := json.Unmarshal([]byte(in), &app); err != nil {
		t.Fatal(err)
	}
	a := app.Data
	if a.Mail == nil || a.Mail.Records[0].Type != "CNAME" || a.Mail.Sandbox == nil || !*a.Mail.Sandbox || *a.Mail.Max24h != 200 || a.Storage != nil || a.TargetLabel() != "Laravel (.env)" {
		t.Errorf("%+v", a)
	}
	var srv struct {
		Data AwsServer `json:"data"`
	}
	if err := json.Unmarshal([]byte(`{"data":{"installed":false,"ec2":true,"account":"123456789012","region":null,"role":null,"guard":false,"apps":[]}}`), &srv); err != nil || srv.Data.Installed || !srv.Data.EC2 || srv.Data.Region != "" {
		t.Errorf("server: %+v %v", srv.Data, err)
	}
	var doc struct {
		Data AwsDoctor `json:"data"`
	}
	if err := json.Unmarshal([]byte(`{"data":{"app":"shop","target":"laravel","ok":false,"checks":[{"status":"fail","item":"aws/aws-sdk-php","hint":"composer require aws/aws-sdk-php"}]}}`), &doc); err != nil || doc.Data.OK || doc.Data.Checks[0].Status != "fail" {
		t.Errorf("doctor: %+v %v", doc.Data, err)
	}
}

func TestAwsRequestsAndTheNotSetUpAnswer(t *testing.T) {
	type call struct{ method, path, body string }
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls = append(calls, call{r.Method, r.URL.Path, strings.TrimSpace(string(b))})
		if r.URL.Path == "/api/apps/blog/aws" {
			w.WriteHeader(409)
			_, _ = w.Write([]byte(`{"error":"AWS is not set up — sudo cipi aws policy, then sudo cipi aws install"}`))
			return
		}
		w.WriteHeader(202)
		_, _ = w.Write([]byte(`{"job_id":"550e8400-e29b-41d4-a716-446655440000","status":"pending"}`))
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Token: "t", HTTPClient: srv.Client()}

	body, _ := AwsMailBody("example.com", false)
	if a, err := c.DoAsync("POST", AwsAppPath("shop", "/mail"), body); err != nil || a == nil {
		t.Fatalf("mail on: %v", err)
	}
	if _, err := c.DoAsync("DELETE", AwsAppPath("shop", "/storage"), nil); err != nil {
		t.Fatalf("storage off: %v", err)
	}
	want := []call{{"POST", "/api/apps/shop/aws/mail", `{"domain":"example.com"}`}, {"DELETE", "/api/apps/shop/aws/storage", ""}}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("calls: %+v", calls)
	}

	err := c.Get(AwsAppPath("blog", ""), nil)
	if !AwsNotSetUp(err) || !strings.Contains(err.Error(), "not set up") {
		t.Errorf("409: %v", err)
	}
	if AwsNotSetUp(nil) {
		t.Error("no error is not a 409")
	}
}
