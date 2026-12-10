package api

import (
	"fmt"
	"net/url"
	"regexp"
	"strings"
)

// BansMinAPI is the cipi/api that lifts one ban at a time and says where an
// address is banned (Cipi 5.31.0). Lifting every ban works with any API that
// has the firewall (1.44+).
const BansMinAPI = "1.59.0"

var (
	banAddressRE = regexp.MustCompile(`^[0-9A-Fa-f:.]+(/[0-9]{1,3})?$`)
	banSourceRE  = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,64}$`)
)

// BanAddressOK: an IPv4 or IPv6 address — or, when allowRange, a CIDR (a
// CrowdSec range) — and nothing else, as the server takes it.
func BanAddressOK(ip string, allowRange bool) bool {
	if !banAddressRE.MatchString(ip) || (!strings.Contains(ip, ".") && !strings.Contains(ip, ":")) {
		return false
	}
	return allowRange || !strings.Contains(ip, "/")
}

// BanSourceOK: a fail2ban jail (sshd, recidive, …) or crowdsec.
func BanSourceOK(from string) bool {
	return banSourceRE.MatchString(from)
}

// BanCheckPath is GET /api/firewall/bans/{ip}.
func BanCheckPath(ip string) string {
	return "/api/firewall/bans/" + url.PathEscape(ip)
}

// BanLiftBody is the body of DELETE /api/firewall/bans: every ban of the
// address, or with from the one of a source. Why not, when it is refused.
func BanLiftBody(ip, from string) (map[string]string, error) {
	if !BanAddressOK(ip, true) {
		return nil, fmt.Errorf("not an IP address or range: %s", ip)
	}
	body := map[string]string{"ip": ip}
	if from == "" {
		return body, nil
	}
	if !BanSourceOK(from) {
		return nil, fmt.Errorf("--from is a jail (sshd, recidive) or crowdsec, not %q", from)
	}
	if from != "crowdsec" && strings.Contains(ip, "/") {
		return nil, fmt.Errorf("fail2ban bans addresses, not ranges: --from=crowdsec for a range")
	}
	body["from"] = from
	return body, nil
}

// BanTimes are a fail2ban ban's times: null when the server cannot say.
type BanTimes struct {
	Since     *string `json:"since"`
	Until     *string `json:"until"`
	Bantime   *int    `json:"bantime"`
	Left      *int    `json:"left"`
	Permanent bool    `json:"permanent"`
}

// BanLeft says what is left of a ban: "6d 22h left", "for good", or "" when
// the server does not say.
func (t BanTimes) BanLeft() string {
	if t.Permanent {
		return "for good"
	}
	if t.Left == nil {
		return ""
	}
	s := *t.Left
	d, h, m := s/86400, s%86400/3600, s%3600/60
	switch {
	case d > 0 && h > 0:
		return fmt.Sprintf("%dd %dh left", d, h)
	case d > 0:
		return fmt.Sprintf("%dd left", d)
	case h > 0 && m > 0:
		return fmt.Sprintf("%dh %dm left", h, m)
	case h > 0:
		return fmt.Sprintf("%dh left", h)
	case m > 0:
		return fmt.Sprintf("%dm left", m)
	}
	return fmt.Sprintf("%ds left", s)
}

// BanJail is a fail2ban jail of GET /api/firewall: the addresses it holds,
// and (API 1.59+) each with its times.
type BanJail struct {
	Jail            string   `json:"jail"`
	Banned          []string `json:"banned"`
	RepeatOffenders bool     `json:"repeat_offenders"`
	Bans            []struct {
		IP string `json:"ip"`
		BanTimes
	} `json:"bans"`
}

// BanDecision is a CrowdSec decision of GET /api/firewall.
type BanDecision struct {
	IP       string `json:"ip"`
	Reason   string `json:"reason"`
	Duration string `json:"duration"`
	Origin   string `json:"origin"`
}

// BanCheck is data of GET /api/firewall/bans/{ip}.
type BanCheck struct {
	IP       string `json:"ip"`
	Banned   bool   `json:"banned"`
	Fail2ban bool   `json:"fail2ban"`
	CrowdSec bool   `json:"crowdsec"`
	Bans     []struct {
		Source          string `json:"source"`
		Jail            string `json:"jail"`
		RepeatOffenders bool   `json:"repeat_offenders"`
		BanTimes
		Reason   string `json:"reason"`
		Duration string `json:"duration"`
		Origin   string `json:"origin"`
	} `json:"bans"`
}

// BanJailLabel says what a jail Cipi sets up is for.
func BanJailLabel(jail string) string {
	switch jail {
	case "sshd":
		return "sshd (failed SSH logins)"
	case "recidive":
		return "recidive (repeat offenders)"
	}
	return jail
}
