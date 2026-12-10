package api

import (
	"encoding/json"
	"testing"
)

func TestBanAddressOK(t *testing.T) {
	for _, ok := range []string{"203.0.113.7", "2001:db8::7", "::1"} {
		if !BanAddressOK(ok, false) {
			t.Errorf("%s refused", ok)
		}
	}
	if !BanAddressOK("203.0.113.0/24", true) || BanAddressOK("203.0.113.0/24", false) {
		t.Error("a range: only where a range is taken")
	}
	for _, bad := range []string{"", "--help", "1.2.3.4;id", "abc", "example.com", "1.2.3.4 5.6.7.8"} {
		if BanAddressOK(bad, true) {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestBanLiftBody(t *testing.T) {
	b, err := BanLiftBody("203.0.113.7", "")
	if err != nil || len(b) != 1 || b["ip"] != "203.0.113.7" {
		t.Errorf("every ban: %v %v", b, err)
	}
	b, err = BanLiftBody("203.0.113.7", "recidive")
	if err != nil || b["from"] != "recidive" {
		t.Errorf("recidive: %v %v", b, err)
	}
	if b, err := BanLiftBody("203.0.113.0/24", "crowdsec"); err != nil || b["from"] != "crowdsec" {
		t.Errorf("a CrowdSec range: %v %v", b, err)
	}
	for _, c := range [][2]string{{"203.0.113.0/24", "recidive"}, {"203.0.113.7", "rec;id"}, {"203.0.113.7", "../x"}, {"x", ""}} {
		if _, err := BanLiftBody(c[0], c[1]); err == nil {
			t.Errorf("accepted: %v", c)
		}
	}
}

func TestBanCheckPath(t *testing.T) {
	if p := BanCheckPath("2001:db8::7"); p != "/api/firewall/bans/2001:db8::7" {
		t.Errorf("path: %s", p)
	}
}

func TestBanCheckDecodesAndSaysWhatIsLeft(t *testing.T) {
	raw := `{"ip":"203.0.113.7","banned":true,"fail2ban":true,"crowdsec":true,"bans":[
		{"source":"fail2ban","jail":"recidive","repeat_offenders":true,"since":"2026-12-10 10:00:00","until":"2026-12-17 10:00:00","bantime":604800,"left":601200,"permanent":false},
		{"source":"fail2ban","jail":"sshd","since":null,"until":null,"bantime":-1,"left":null,"permanent":true},
		{"source":"fail2ban","jail":"other","left":null,"permanent":false},
		{"source":"crowdsec","reason":"crowdsecurity/ssh-bf","duration":"3h59m","origin":"crowdsec"}]}`
	var c BanCheck
	if err := json.Unmarshal([]byte(raw), &c); err != nil {
		t.Fatal(err)
	}
	if !c.Banned || len(c.Bans) != 4 || !c.Bans[0].RepeatOffenders || c.Bans[3].Reason != "crowdsecurity/ssh-bf" {
		t.Errorf("decoded: %+v", c)
	}
	if got := c.Bans[0].BanLeft(); got != "6d 23h left" {
		t.Errorf("left: %q", got)
	}
	if got := c.Bans[1].BanLeft(); got != "for good" {
		t.Errorf("permanent: %q", got)
	}
	if got := c.Bans[2].BanLeft(); got != "" {
		t.Errorf("unknown: %q", got)
	}
	for s, want := range map[int]string{90000: "1d 1h left", 86400: "1d left", 3660: "1h 1m left", 7200: "2h left", 600: "10m left", 30: "30s left"} {
		v := s
		if got := (BanTimes{Left: &v}).BanLeft(); got != want {
			t.Errorf("%d: %q, want %q", s, got, want)
		}
	}
	if BanJailLabel("recidive") != "recidive (repeat offenders)" || BanJailLabel("nginx-x") != "nginx-x" {
		t.Error("labels")
	}
}
