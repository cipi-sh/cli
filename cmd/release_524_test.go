package cmd

import (
	"reflect"
	"strings"
	"testing"
)

func TestWildcardOf(t *testing.T) {
	cases := map[string]string{
		"*.example.com":       "*.example.com",
		" *.Example.COM ":     "*.example.com",
		"example.com":         "*.example.com",
		"*.cipi.example.com":  "*.cipi.example.com",
		"cipi.example.com.":   "*.cipi.example.com",
		"*":                   "",
		"":                    "",
		"localhost":           "",
		"*.*.example.com":     "",
		"x.com; rm -rf /":     "",
		"-bad.example.com":    "",
		"example.c0m":         "",
		"exa mple.com":        "",
		"https://example.com": "",
	}
	for in, want := range cases {
		if got := wildcardOf(in); got != want {
			t.Errorf("wildcardOf(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestServerDomainSummary(t *testing.T) {
	if got := serverDomainSummary(serverDomainStatus{}); !reflect.DeepEqual(got, [][2]string{{"Domain", "not set"}}) {
		t.Fatalf("no domain: %v", got)
	}
	s := serverDomainStatus{
		Configured:     true,
		Domain:         strPtr("cipi.example.com"),
		Webhooks:       &serverDomainWebhooks{Host: "webhooks.cipi.example.com", URL: "https://webhooks.cipi.example.com/<app>", Certificate: true, Apps: []string{"shop", "blog"}},
		APISuggestion:  strPtr("api.cipi.example.com"),
		PreviewPattern: strPtr("<app>-<branch>-<random>.cipi.example.com"),
		Previews:       []serverDomainPreview{{Name: "shopfx7asfy", App: "shop", Branch: "feature/x"}},
	}
	want := [][2]string{
		{"Domain", "*.cipi.example.com"},
		{"Webhooks", "https://webhooks.cipi.example.com/<app>"},
		{"", "certificate installed · 2 app(s)"},
		{"API", "suggested: api.cipi.example.com"},
		{"Previews", "<app>-<branch>-<random>.cipi.example.com (1)"},
	}
	if got := serverDomainSummary(s); !reflect.DeepEqual(got, want) {
		t.Fatalf("a domain: %v, want %v", got, want)
	}
	// The API installed on a name of its own is said, not the suggestion; a missing certificate too.
	s.APIDomain = strPtr("panel.example.com")
	s.Webhooks.Certificate = false
	got := serverDomainSummary(s)
	if got[3] != [2]string{"API", "panel.example.com"} || !strings.HasPrefix(got[2][1], "no certificate yet") {
		t.Fatalf("api domain and no certificate: %v", got)
	}
}

func TestPreviewDeploys(t *testing.T) {
	cases := []struct {
		in   preview
		want string
	}{
		{preview{Webhook: true, Auto: true}, "on push"},
		{preview{Webhook: true, Auto: true, Keep: true}, "on push, kept"},
		{preview{Webhook: true}, "off"},
		{preview{Auto: true}, "by hand"},
	}
	for _, tc := range cases {
		if got := previewDeploys(tc.in); got != tc.want {
			t.Errorf("previewDeploys(%+v) = %q, want %q", tc.in, got, tc.want)
		}
	}
	for _, mode := range []string{"", "empty", "copy", "none"} {
		if !isPreviewDB(mode) {
			t.Errorf("isPreviewDB(%q) = false", mode)
		}
	}
	if isPreviewDB("clone") {
		t.Error(`isPreviewDB("clone") = true`)
	}
}

func TestWebhookRows(t *testing.T) {
	none := webhookRows(appWebhook{App: "docs", Reason: strPtr("a public repository that is not yours has no webhook")}, false)
	if len(none) != 1 || !strings.Contains(none[0][1], "a public repository that is not yours") {
		t.Fatalf("an app with no webhook says why: %v", none)
	}

	h := appWebhook{
		App: "shop", Available: true, Mode: "server", URL: strPtr("https://webhooks.example.com/shop"), Token: strPtr("s3cr3t"),
		Branch: strPtr("main"), Auto: true, Ready: true, Provider: strPtr("github"), Registered: true, InSync: true,
	}
	rows := webhookRows(h, false)
	text := ""
	for _, r := range rows {
		text += r[0] + "=" + r[1] + "\n"
	}
	if strings.Contains(text, "s3cr3t") {
		t.Fatalf("the secret is printed only when asked for:\n%s", text)
	}
	for _, want := range []string{"URL=https://webhooks.example.com/shop", "nothing to install in the app", "Automatic deploys=on — a push deploys", "Secret=hidden (--show-secret)", "Provider=github — registered by Cipi"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}

	shown := webhookRows(h, true)
	found := false
	for _, r := range shown {
		if r == [2]string{"Secret", "s3cr3t"} {
			found = true
		}
	}
	if !found {
		t.Fatalf("--show-secret prints it: %v", shown)
	}

	h.Auto, h.InSync, h.Ready, h.Needs, h.Mode = false, false, false, strPtr("a certificate for webhooks.example.com"), "agent"
	text = ""
	for _, r := range webhookRows(h, false) {
		text += r[0] + "=" + r[1] + "\n"
	}
	for _, want := range []string{"Automatic deploys=off — a push is ignored", "cipi-cli apps webhook recreate shop", "Not ready=a certificate for webhooks.example.com", "cipi/agent"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in:\n%s", want, text)
		}
	}
}
