package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// cipi/api 1.57.0 (Cipi 5.29.0): the SBOM of an app and the audit trail.

func TestSbomPath(t *testing.T) {
	for _, tc := range []struct {
		app, format string
		dev         bool
		release     string
		want        string
	}{
		{"shop", "", false, "", "/api/apps/shop/sbom?format=cyclonedx"},
		{"shop", "cdx", false, "", "/api/apps/shop/sbom?format=cyclonedx"},
		{"shop", "spdx", true, "20261209101500", "/api/apps/shop/sbom?dev=1&format=spdx&release=20261209101500"},
		{"blog", "summary", false, "", "/api/apps/blog/sbom?format=summary"},
	} {
		got, err := SbomPath(tc.app, tc.format, tc.dev, tc.release)
		if err != nil || got != tc.want {
			t.Errorf("%+v: %q %v", tc, got, err)
		}
	}
	if _, err := SbomPath("shop", "xml", false, ""); err == nil {
		t.Error("format xml was accepted")
	}
	for _, bad := range []string{"../../etc", "a/b", "-x", "a..b"} {
		if _, err := SbomPath("shop", "spdx", false, bad); err == nil {
			t.Errorf("release %q was accepted", bad)
		}
	}
}

func TestSbomComponentFullName(t *testing.T) {
	for _, tc := range []struct {
		c    SbomComponent
		want string
	}{
		{SbomComponent{Group: "laravel", Name: "framework"}, "laravel/framework"},
		{SbomComponent{Group: "@vue", Name: "shared"}, "@vue/shared"},
		{SbomComponent{Name: "serde"}, "serde"},
		{SbomComponent{Group: "wordpress-plugin", Name: "akismet"}, "akismet (plugin)"},
	} {
		if got := tc.c.FullName(); got != tc.want {
			t.Errorf("%+v: %q", tc.c, got)
		}
	}
}

func TestAuditLogPath(t *testing.T) {
	got, err := AuditLogPath(AuditLogFilters{})
	if err != nil || got != "/api/audit-log" {
		t.Errorf("no filters: %q %v", got, err)
	}
	got, err = AuditLogPath(AuditLogFilters{Days: 30, App: "shop", Status: "4xx", Method: "post", PerPage: 100})
	if err != nil || got != "/api/audit-log?app=shop&days=30&method=POST&per_page=100&status=4xx" {
		t.Errorf("filters: %q %v", got, err)
	}
	got, err = AuditLogPath(AuditLogFilters{Source: "server", Event: "cli.action", HideAuditReads: true})
	if err != nil || got != "/api/audit-log?event=cli.action&include_audit_reads=0&source=server" {
		t.Fatalf("server, cli.action, no reads of the trail: %q %v", got, err)
	}
	var page AuditLogPage
	raw := `{"data":[{"source":"server","seq":5,"ts":"2026-12-10T00:35:00Z","event":"cli.action","origin":"ssh","operator":"cipi","key":"jane@laptop","ip":"203.0.113.9","action":"APP DELETED: shop","command":"cipi app delete shop"},{"source":"api","seq":14,"ip":"127.0.0.1","actor":"jane@acme.test","actor_ip":"198.51.100.4","status":202}],"meta":{"total":2,"source":"all","sources":{"api":{"total":1},"server":{"available":true,"total":1}}}}`
	if err := json.Unmarshal([]byte(raw), &page); err != nil {
		t.Fatal(err)
	}
	if !page.Data[0].IsServer() || page.Data[0].Key != "jane@laptop" || page.Data[1].IsServer() || page.Data[1].ActorIP != "198.51.100.4" || page.Meta.Sources == nil || page.Meta.Sources.Server == nil || !*page.Meta.Sources.Server.Available {
		t.Fatalf("records of both sides: %+v", page)
	}
	var chain AuditChain
	if err := json.Unmarshal([]byte(`{"records":14,"chain":"ok","server":{"records":null,"chain":"broken","broken_at":3,"reason":"x"}}`), &chain); err != nil || chain.Server == nil || chain.Server.Chain != "broken" || *chain.Server.BrokenAt != 3 {
		t.Fatalf("both chains: %+v %v", chain, err)
	}
	for _, f := range []AuditLogFilters{{Days: 4000}, {Status: "4x"}, {Event: "deleted"}, {PerPage: 500}, {Source: "moon"}} {
		if _, err := AuditLogPath(f); err == nil {
			t.Errorf("%+v was accepted", f)
		}
	}
}

func TestTheActorIsSentAndIsOneLine(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = append(got, r.Header.Get("X-Cipi-Actor"))
		w.Header().Set("Content-Type", "application/vnd.cyclonedx+json")
		_, _ = w.Write([]byte(`{"bomFormat":"CycloneDX"}`))
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, Token: "t", HTTPClient: srv.Client(), Actor: "andrea\r\nX-Evil: 1"}
	raw, err := c.GetRaw("/api/apps/shop/sbom?format=cyclonedx")
	if err != nil || string(raw) != `{"bomFormat":"CycloneDX"}` {
		t.Fatalf("GetRaw: %q %v", raw, err)
	}
	c.Actor = ""
	if err := c.Get("/api/status", nil); err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != "andreaX-Evil: 1" || got[1] != "" {
		t.Errorf("headers: %q", got)
	}
	if a := SanitizeActor(strings.Repeat("é", 300)); len([]rune(a)) != 190 {
		t.Errorf("190 characters at most: %d", len([]rune(a)))
	}
}

func TestGetRawDecodesErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(409)
		_, _ = w.Write([]byte(`{"error":"'shop' has no live release yet"}`))
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Token: "t", HTTPClient: srv.Client()}
	if _, err := c.GetRaw("/api/apps/shop/sbom"); err == nil || !strings.Contains(err.Error(), "no live release") {
		t.Errorf("409: %v", err)
	}
}

func TestDefaultActorTakesCipiActor(t *testing.T) {
	t.Setenv("CIPI_ACTOR", "  release-bot\n")
	if a := DefaultActor(); a != "release-bot" {
		t.Errorf("CIPI_ACTOR: %q", a)
	}
	t.Setenv("CIPI_ACTOR", "")
	if a := DefaultActor(); a == "" {
		t.Error("no actor without CIPI_ACTOR")
	}
}
