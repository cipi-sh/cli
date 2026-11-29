package cmd

import (
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/cipi-sh/cli/internal/api"
)

// Cipi 5.22.0 / cipi/api 1.51: HTTP/2 and HTTP/3, each one setting for the
// whole server, off until turned on.

func protocolsFrom(t *testing.T, raw string) *serverProtocols {
	t.Helper()
	var r protocolsResponse
	if err := json.Unmarshal([]byte(raw), &r); err != nil {
		t.Fatal(err)
	}
	return r.Data.Protocols
}

const protocolsBothOn = `{"data":{"ufw":{"active":true},"protocols":{
	"nginx":{"version":"1.31.9","security":"patched","floor":"1.31.9","autoupdate":true},
	"http2":{"enabled":true,"available":true,"reason":null,"elsewhere":[]},
	"http3":{"enabled":true,"available":true,"reason":null,"elsewhere":[],"https_vhosts":3,"vhosts":2,"without":["old"],"udp":"open","held_by":[]}}},"message":"done"}`

func TestProtocolsAreReadFromTheFirewall(t *testing.T) {
	p := protocolsFrom(t, protocolsBothOn)
	if p == nil || !p.HTTP2.Enabled || !p.HTTP3.Enabled || p.HTTP3.Vhosts != 2 || p.HTTP3.HTTPSVhosts != 3 || p.HTTP3.UDP != "open" {
		t.Fatalf("protocols: %+v", p)
	}
	// A server that does not report them: nil, not a zero value that reads "off".
	for _, older := range []string{`{"data":{"ufw":{"active":true},"real_ip":null}}`, `{"data":{"protocols":null}}`, `{}`} {
		if got := protocolsFrom(t, older); got != nil {
			t.Errorf("%s: %+v", older, got)
		}
	}
}

func TestProtocolLinesSayWhatIsOn(t *testing.T) {
	p := protocolsFrom(t, protocolsBothOn)
	want3 := [][2]string{
		{"HTTP/3", "on — 2 of 3 app vhost(s) on HTTPS answer it"},
		{"Without it", "old (vhost not as Cipi writes it)"},
		{"443/udp", "open in the firewall"},
		{"HTTP/2", "on — what a visitor without UDP gets"},
		{"nginx", "1.31.9 — patched"},
	}
	if got := protocolLines("http3", p); !reflect.DeepEqual(got, want3) {
		t.Errorf("http3: %q", got)
	}
	want2 := [][2]string{
		{"HTTP/2", "on — every HTTPS vhost of the server: the apps, the panel, its API"},
		{"nginx", "1.31.9 — patched"},
	}
	if got := protocolLines("http2", p); !reflect.DeepEqual(got, want2) {
		t.Errorf("http2: %q", got)
	}

	off := protocolsFrom(t, `{"data":{"protocols":{"nginx":{"version":"1.24.0","security":"distro","floor":"1.31.9"},
		"http2":{"enabled":false,"available":false,"reason":"nginx 1.24.0 has no http2 directive","elsewhere":["/etc/nginx/sites-enabled/legacy"]},
		"http3":{"enabled":false,"available":true,"udp":"closed","held_by":[]}}}}`)
	got := protocolLines("http2", off)
	if got[0] != [2]string{"HTTP/2", "off — HTTP/1.1 over TLS"} || got[1] != [2]string{"Not available", "nginx 1.24.0 has no http2 directive"} ||
		got[2] != [2]string{"Also in", "/etc/nginx/sites-enabled/legacy (not written by Cipi)"} || !strings.Contains(got[3][1], "the Ubuntu archive's build") {
		t.Errorf("http2 off: %q", got)
	}
	if got := protocolLines("http3", off); got[0] != [2]string{"HTTP/3", "off — the apps answer over TCP only"} || len(got) != 2 {
		t.Errorf("http3 off: %q", got)
	}
}

func TestThePortOfHTTP3InWords(t *testing.T) {
	for _, c := range []struct {
		s    protocolState
		want string
	}{
		{protocolState{UDP: "open"}, "open in the firewall"},
		{protocolState{UDP: "no-firewall"}, "UFW is not active — nothing on the server filters it"},
		{protocolState{UDP: "closed", HeldBy: []string{"cloudflare"}}, "closed with 80/443, which Zero Trust keeps to Cloudflare"},
		{protocolState{UDP: "closed", HeldBy: []string{"cloudflare", "tailscale"}}, "closed with 80/443, which Zero Trust keeps to Cloudflare and Tailscale"},
		{protocolState{UDP: "closed", HeldBy: []string{"netbird"}}, "closed with 80/443, which Zero Trust keeps to NetBird"},
		// Open wins over a holder the server would not name with an open port; an unknown word is not "open".
		{protocolState{UDP: "wide-open"}, "CLOSED in the firewall — HTTP/3 cannot be reached (cipi-cli nginx http3 on opens it)"},
		{protocolState{UDP: "closed"}, "CLOSED in the firewall — HTTP/3 cannot be reached (cipi-cli nginx http3 on opens it)"},
	} {
		if got := protocolPort(c.s); got != c.want {
			t.Errorf("%+v: %q", c.s, got)
		}
	}
}

func TestAnNginxTheServerWouldRefuseIsSaid(t *testing.T) {
	str := func(s string) *string { return &s }
	no := false
	for _, c := range []struct {
		n       protocolsNginx
		want    string
		blocked bool
	}{
		{protocolsNginx{Version: str("1.31.9"), Security: str("patched"), Floor: str("1.31.9")}, "1.31.9 — patched", false},
		{protocolsNginx{Version: str("1.31.8"), Security: str("vulnerable"), Floor: str("1.31.9")}, "1.31.8 — below 1.31.9, the release with the latest security fixes: update it first (sudo cipi nginx upgrade, on the server)", true},
		{protocolsNginx{Version: str("1.31.9"), Security: str("patched"), Autoupdate: &no}, "1.31.9 — patched · nightly update off", false},
		{protocolsNginx{}, "?", false},
	} {
		got, blocked := protocolNginx(c.n)
		if got != c.want || blocked != c.blocked {
			t.Errorf("%+v: %q %v", c.n, got, blocked)
		}
	}
	if _, blocked := protocolNginx(protocolsNginx{Version: str("1.24.0"), Security: str("distro")}); !blocked {
		t.Error("the Ubuntu archive's nginx was not said to be refused")
	}
}

func TestARefusalIsTheServersWords(t *testing.T) {
	refused := &api.APIError{Status: 422, ErrorText: "nginx 1.31.8 is below 1.31.9, the release with the latest HTTP/3 fixes: with HTTP/3 on, what it lacks can be reached\n  First: cipi nginx upgrade"}
	got := protocolRefusal(refused)
	if len(got) != 2 || !strings.HasPrefix(got[0], "nginx 1.31.8 is below 1.31.9") || strings.TrimSpace(got[1]) != "First: cipi nginx upgrade" {
		t.Errorf("refusal: %q", got)
	}
	// Anything else is not a refusal: an older API, a token without the ability.
	for _, err := range []error{&api.APIError{Status: 503, ErrorText: "HTTP/3 from the panel needs Cipi 5.22.0+"}, &api.APIError{Status: 403, Message: "Forbidden"}, errors.New("request failed")} {
		if got := protocolRefusal(err); got != nil {
			t.Errorf("%v: %q", err, got)
		}
	}
}

func TestProtocolCommandsAreUnderNginx(t *testing.T) {
	for _, name := range []string{"http2", "http3"} {
		cmd, _, err := nginxCmd.Find([]string{name, "on"})
		if err != nil || cmd.Name() != "on" || cmd.Parent().Name() != name {
			t.Fatalf("nginx %s on: %v %v", name, cmd, err)
		}
		for _, sub := range []string{"status", "off"} {
			if c, _, err := nginxCmd.Find([]string{name, sub}); err != nil || c.Name() != sub {
				t.Errorf("nginx %s %s: %v", name, sub, err)
			}
		}
		off, _, _ := nginxCmd.Find([]string{name, "off"})
		if off.Flags().Lookup("yes") == nil {
			t.Errorf("nginx %s off has no --yes", name)
		}
		// No --force: the server refuses an nginx without the fixes, and that is not this command's to skip.
		if on, _, _ := nginxCmd.Find([]string{name, "on"}); on.Flags().Lookup("force") != nil {
			t.Errorf("nginx %s on takes --force", name)
		}
	}
}
