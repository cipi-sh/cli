package cmd

import (
	"fmt"
	"strings"
)

// What the commands of the server's domain, the webhook of an app and the
// previews of a branch print, worked out from what the API answers — kept
// apart from the commands themselves, with nothing but the standard library.

type serverDomainWebhooks struct {
	Host        string   `json:"host"`
	URL         string   `json:"url"`
	Certificate bool     `json:"certificate"`
	HTTPS       bool     `json:"https"`
	Apps        []string `json:"apps"`
}

type serverDomainPreview struct {
	Name   string `json:"name"`
	App    string `json:"app"`
	Branch string `json:"branch"`
	Domain string `json:"domain"`
}

type serverDomainStatus struct {
	Configured     bool                  `json:"configured"`
	Domain         *string               `json:"domain"`
	Wildcard       *string               `json:"wildcard"`
	Webhooks       *serverDomainWebhooks `json:"webhooks"`
	APISuggestion  *string               `json:"api_suggestion"`
	APIDomain      *string               `json:"api_domain"`
	PreviewPattern *string               `json:"preview_pattern"`
	Previews       []serverDomainPreview `json:"previews"`
}

type serverDomainResponse struct {
	Data    serverDomainStatus `json:"data"`
	Message string             `json:"message"`
}

// wildcardOf turns what a person types — "*.Example.com", "example.com" —
// into the wildcard record Cipi is given, or "" for what is not a domain.
func wildcardOf(input string) string {
	d := strings.ToLower(strings.TrimSpace(input))
	d = strings.TrimPrefix(d, "*.")
	d = strings.TrimSuffix(d, ".")
	if d == "" || len(d) > 253 || strings.ContainsAny(d, " \t/*:;'\"\\") {
		return ""
	}
	labels := strings.Split(d, ".")
	if len(labels) < 2 {
		return ""
	}
	for i, l := range labels {
		if l == "" || len(l) > 63 || strings.HasPrefix(l, "-") || strings.HasSuffix(l, "-") {
			return ""
		}
		for _, r := range l {
			letter := r >= 'a' && r <= 'z'
			if !letter && !(r >= '0' && r <= '9') && r != '-' {
				return ""
			}
			if i == len(labels)-1 && !letter {
				return "" // a top-level domain is letters
			}
		}
	}
	if len(labels[len(labels)-1]) < 2 {
		return ""
	}
	return "*." + d
}

// serverDomainSummary is the key/value rows of the report.
func serverDomainSummary(s serverDomainStatus) [][2]string {
	if !s.Configured || s.Domain == nil {
		return [][2]string{{"Domain", "not set"}}
	}
	rows := [][2]string{{"Domain", "*." + *s.Domain}}
	if s.Webhooks != nil {
		cert := "no certificate yet — Git providers call https"
		if s.Webhooks.Certificate {
			cert = "certificate installed"
		}
		rows = append(rows,
			[2]string{"Webhooks", s.Webhooks.URL},
			[2]string{"", fmt.Sprintf("%s · %d app(s)", cert, len(s.Webhooks.Apps))},
		)
	}
	switch {
	case s.APIDomain != nil && *s.APIDomain != "":
		rows = append(rows, [2]string{"API", *s.APIDomain})
	case s.APISuggestion != nil && *s.APISuggestion != "":
		rows = append(rows, [2]string{"API", "suggested: " + *s.APISuggestion})
	}
	if s.PreviewPattern != nil && *s.PreviewPattern != "" {
		rows = append(rows, [2]string{"Previews", fmt.Sprintf("%s (%d)", *s.PreviewPattern, len(s.Previews))})
	}
	return rows
}

type preview struct {
	Name      string  `json:"name"`
	App       string  `json:"app"`
	Branch    string  `json:"branch"`
	Domain    string  `json:"domain"`
	URL       string  `json:"url"`
	PHP       *string `json:"php"`
	CreatedAt *string `json:"created_at"`
	Keep      bool    `json:"keep"`
	Auto      bool    `json:"auto"`
	Webhook   bool    `json:"webhook"`
	Database  *string `json:"database"`
}

type previewList struct {
	ServerDomain *string   `json:"server_domain"`
	Previews     []preview `json:"previews"`
}

// previewDeploys says how a preview is deployed: on push, by hand, and
// whether it outlives its branch.
func previewDeploys(p preview) string {
	how := "on push"
	switch {
	case !p.Webhook:
		how = "by hand"
	case !p.Auto:
		how = "off"
	}
	if p.Keep {
		how += ", kept"
	}
	return how
}

func isPreviewDB(mode string) bool {
	return mode == "" || mode == "empty" || mode == "copy" || mode == "none"
}

// appWebhook is the Git webhook of an app, of any type (cipi app webhook show --json).
type appWebhook struct {
	App           string  `json:"app"`
	Available     bool    `json:"available"`
	Reason        *string `json:"reason"`
	Mode          string  `json:"mode"`
	URL           *string `json:"url"`
	Token         *string `json:"token"`
	Branch        *string `json:"branch"`
	Auto          bool    `json:"auto"`
	Agent         bool    `json:"agent"`
	Ready         bool    `json:"ready"`
	Needs         *string `json:"needs"`
	ServerDomain  *string `json:"server_domain"`
	Provider      *string `json:"provider"`
	Registered    bool    `json:"registered"`
	HookID        *string `json:"hook_id"`
	RegisteredURL *string `json:"registered_url"`
	InSync        bool    `json:"in_sync"`
	Public        bool    `json:"public"`
}

// webhookAnsweredBy says who answers a push, for a person.
func webhookAnsweredBy(mode string) string {
	switch mode {
	case "agent":
		return "the app's cipi/agent, on the app's domain (it comes first where it is installed)"
	case "server":
		return "Cipi, on the server's domain — nothing to install in the app"
	case "app":
		return "Cipi, on the app's own domain — nothing to install in the app"
	}
	return "nobody"
}

// webhookRows is the key/value report of a webhook. The secret is in it only when asked for.
func webhookRows(h appWebhook, showSecret bool) [][2]string {
	deref := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	if !h.Available {
		reason := deref(h.Reason)
		if reason == "" {
			reason = "this app has no webhook"
		}
		return [][2]string{{"Webhook", "none — " + reason}}
	}
	auto := "on — a push deploys"
	if !h.Auto {
		auto = "off — a push is ignored"
	}
	rows := [][2]string{
		{"URL", deref(h.URL)},
		{"Answered by", webhookAnsweredBy(h.Mode)},
		{"Branch", deref(h.Branch)},
		{"Automatic deploys", auto},
	}
	switch {
	case showSecret:
		rows = append(rows, [2]string{"Secret", deref(h.Token)})
	case h.Token != nil && *h.Token != "":
		rows = append(rows, [2]string{"Secret", "hidden (--show-secret)"})
	}
	provider := deref(h.Provider)
	switch {
	case h.Registered && !h.InSync:
		rows = append(rows, [2]string{"Provider", provider + " — registered, but with another URL: cipi-cli apps webhook recreate " + h.App})
	case h.Registered:
		rows = append(rows, [2]string{"Provider", provider + " — registered by Cipi"})
	default:
		rows = append(rows, [2]string{"Provider", "not registered by Cipi: add the URL and the secret to the repository's webhooks"})
	}
	if !h.Ready && deref(h.Needs) != "" {
		rows = append(rows, [2]string{"Not ready", deref(h.Needs)})
	}
	return rows
}
