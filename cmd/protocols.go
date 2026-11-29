package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/api"
	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

// HTTP/2 and HTTP/3 for the whole server came with Cipi 5.22.0 and cipi/api
// 1.51 (abilities firewall-view, firewall-manage).
const protocolsMinAPI = "1.51.0"

// protocolState is `http2` or `http3` in the `protocols` of GET /api/firewall.
// The last five fields are HTTP/3's.
type protocolState struct {
	Enabled     bool     `json:"enabled"`
	Available   bool     `json:"available"`
	Reason      *string  `json:"reason"`
	Elsewhere   []string `json:"elsewhere"`
	HTTPSVhosts int      `json:"https_vhosts"`
	Vhosts      int      `json:"vhosts"`
	Without     []string `json:"without"`
	UDP         string   `json:"udp"`
	HeldBy      []string `json:"held_by"`
}

type protocolsNginx struct {
	Version    *string `json:"version"`
	Security   *string `json:"security"`
	Floor      *string `json:"floor"`
	Autoupdate *bool   `json:"autoupdate"`
}

type serverProtocols struct {
	Nginx protocolsNginx `json:"nginx"`
	HTTP2 protocolState  `json:"http2"`
	HTTP3 protocolState  `json:"http3"`
}

// protocolsResponse is GET /api/firewall, and what each change answers: the
// firewall as it is, of which only `protocols` is read here. Nil on a server
// that does not report them.
type protocolsResponse struct {
	Data struct {
		Protocols *serverProtocols `json:"protocols"`
	} `json:"data"`
	Message string `json:"message"`
}

func protocolLabel(name string) string {
	if name == "http3" {
		return "HTTP/3"
	}
	return "HTTP/2"
}

func protocolHolder(name string) string {
	switch strings.ToLower(name) {
	case "tailscale":
		return "Tailscale"
	case "netbird":
		return "NetBird"
	default:
		return "Cloudflare"
	}
}

// protocolPort is 443/udp, HTTP/3's port, in words.
func protocolPort(s protocolState) string {
	switch {
	case s.UDP == "open":
		return "open in the firewall"
	case s.UDP == "no-firewall":
		return "UFW is not active — nothing on the server filters it"
	case len(s.HeldBy) > 0:
		holders := make([]string, 0, len(s.HeldBy))
		for _, h := range s.HeldBy {
			holders = append(holders, protocolHolder(h))
		}
		return "closed with 80/443, which Zero Trust keeps to " + strings.Join(holders, " and ")
	default:
		return "CLOSED in the firewall — HTTP/3 cannot be reached (cipi-cli nginx http3 on opens it)"
	}
}

// protocolNginx says where the server's nginx stands; blocked is true when
// the server would refuse to turn either on.
func protocolNginx(n protocolsNginx) (line string, blocked bool) {
	version := "?"
	if n.Version != nil && *n.Version != "" {
		version = *n.Version
	}
	floor := ""
	if n.Floor != nil {
		floor = *n.Floor
	}
	security := ""
	if n.Security != nil {
		security = *n.Security
	}
	switch security {
	case "patched":
		line = version + " — patched"
	case "vulnerable":
		line, blocked = version+" — below "+floor+", the release with the latest security fixes: update it first (sudo cipi nginx upgrade, on the server)", true
	case "distro":
		line, blocked = version+" — the Ubuntu archive's build, which the nightly update does not reach: move it first (sudo cipi nginx upgrade, on the server)", true
	default:
		line = version
	}
	if n.Autoupdate != nil && !*n.Autoupdate {
		line += " · nightly update off"
	}
	return line, blocked
}

// protocolLines is the status of one of the two as label/value rows.
func protocolLines(name string, p *serverProtocols) [][2]string {
	label := protocolLabel(name)
	s := p.HTTP2
	if name == "http3" {
		s = p.HTTP3
	}
	var rows [][2]string
	switch {
	case s.Enabled && name == "http3":
		rows = append(rows, [2]string{label, fmt.Sprintf("on — %d of %d app vhost(s) on HTTPS answer it", s.Vhosts, s.HTTPSVhosts)})
		if len(s.Without) > 0 {
			rows = append(rows, [2]string{"Without it", strings.Join(s.Without, ", ") + " (vhost not as Cipi writes it)"})
		}
		rows = append(rows, [2]string{"443/udp", protocolPort(s)})
		if p.HTTP2.Enabled {
			rows = append(rows, [2]string{"HTTP/2", "on — what a visitor without UDP gets"})
		} else {
			rows = append(rows, [2]string{"HTTP/2", "off — a visitor without UDP gets HTTP/1.1 (cipi-cli nginx http2 on)"})
		}
	case s.Enabled:
		rows = append(rows, [2]string{label, "on — every HTTPS vhost of the server: the apps, the panel, its API"})
	case name == "http3":
		rows = append(rows, [2]string{label, "off — the apps answer over TCP only"})
	default:
		rows = append(rows, [2]string{label, "off — HTTP/1.1 over TLS"})
	}
	if !s.Enabled && !s.Available {
		why := "the nginx of this server cannot do it"
		if s.Reason != nil && *s.Reason != "" {
			why = *s.Reason
		}
		rows = append(rows, [2]string{"Not available", why})
	}
	if len(s.Elsewhere) > 0 {
		rows = append(rows, [2]string{"Also in", strings.Join(s.Elsewhere, ", ") + " (not written by Cipi)"})
	}
	nginx, _ := protocolNginx(p.Nginx)
	rows = append(rows, [2]string{"nginx", nginx})
	return rows
}

// protocolRefusal is what a 422 says, line by line: the server's own words.
func protocolRefusal(err error) []string {
	var apiErr *api.APIError
	if !errors.As(err, &apiErr) || apiErr.Status != 422 {
		return nil
	}
	text := apiErr.ErrorText
	if text == "" {
		text = apiErr.Message
	}
	return cliOutputLines(text)
}

func protocolsUnsupported(name string) error {
	err := fmt.Errorf("this server does not report %s: update Cipi to 5.22.0+ (sudo cipi self-update) and cipi/api to %s+ (sudo cipi api update) on it", protocolLabel(name), protocolsMinAPI)
	output.Error("%s", err)
	return err
}

func runProtocolStatus(name string) error {
	client, err := mustClient()
	if err != nil {
		return err
	}
	var result protocolsResponse
	if err := client.Get("/api/firewall", &result); err != nil {
		output.Error("Failed to read %s: %s", protocolLabel(name), featureErrorHint(err, protocolsMinAPI, "firewall-view"))
		return err
	}
	if result.Data.Protocols == nil {
		return protocolsUnsupported(name)
	}
	if jsonFlag {
		output.PrintJSON(result.Data.Protocols)
		return nil
	}
	output.Header(protocolLabel(name))
	for _, row := range protocolLines(name, result.Data.Protocols) {
		output.KeyValue(nil, row[0], row[1])
	}
	fmt.Println()
	return nil
}

func runProtocolChange(name string, on bool) error {
	client, err := mustClient()
	if err != nil {
		return err
	}
	var result protocolsResponse
	path := "/api/firewall/" + name
	if on {
		err = client.Put(path, nil, &result)
	} else {
		err = client.Delete(path, nil, &result)
	}
	if err != nil {
		if reasons := protocolRefusal(err); reasons != nil {
			output.Error("Refused — nothing changed on the server:")
			for _, reason := range reasons {
				fmt.Println("    " + strings.TrimSpace(reason))
			}
			return err
		}
		output.Error("%s not changed: %s", protocolLabel(name), featureErrorHint(err, protocolsMinAPI, "firewall-manage"))
		return err
	}
	if jsonFlag {
		output.PrintJSON(result)
		return nil
	}
	lines := cliOutputLines(result.Message)
	if len(lines) == 0 {
		state := "off"
		if on {
			state = "on"
		}
		lines = []string{protocolLabel(name) + " is " + state}
	}
	output.Success("%s", strings.TrimSpace(lines[0]))
	for _, line := range lines[1:] {
		fmt.Println("    " + strings.TrimSpace(line))
	}
	fmt.Println()
	return nil
}

// protocolCommand builds "nginx http2" or "nginx http3": status (the
// default), on, off.
func protocolCommand(name, short, long string) *cobra.Command {
	label := protocolLabel(name)
	parent := &cobra.Command{
		Use:   name,
		Short: short,
		Long:  long,
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProtocolStatus(name)
		},
	}
	status := &cobra.Command{
		Use:   "status",
		Short: label + " on or off, and the nginx it runs on",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProtocolStatus(name)
		},
	}
	on := &cobra.Command{
		Use:     "on",
		Aliases: []string{"enable"},
		Short:   "Turn " + label + " on for the whole server",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			return runProtocolChange(name, true)
		},
	}
	off := &cobra.Command{
		Use:     "off",
		Aliases: []string{"disable"},
		Short:   "Turn " + label + " off",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			yes, _ := cmd.Flags().GetBool("yes")
			if !yes && !output.Confirm("Turn "+label+" off on this server?") {
				output.Info("Nothing changed")
				return nil
			}
			return runProtocolChange(name, false)
		},
	}
	off.Flags().BoolP("yes", "y", false, "do not ask for confirmation")
	parent.AddCommand(status, on, off)
	return parent
}

func init() {
	nginxCmd.AddCommand(
		protocolCommand("http2", "HTTP/2 for every HTTPS vhost of the server: status, on, off",
			`HTTP/2 for the whole server. A server Cipi installs answers HTTP/1.1 over TLS,
with nginx's HTTP/2 code out of reach; turned on, every HTTPS vhost — the apps,
the panel, its API — answers HTTP/2 to a client that asks for it.

The server tests nginx before it reloads, and refuses an nginx that cannot do
it or lacks the latest security fixes: its reason is shown, nothing changes.

Requires Cipi 5.22.0+, cipi/api 1.51+ and the firewall-view / firewall-manage
abilities.

  cipi-cli nginx http2
  cipi-cli nginx http2 on
  cipi-cli nginx http2 off -y

`+multiServerTip),
		protocolCommand("http3", "HTTP/3 (QUIC, 443/udp) for every app with a certificate: status, on, off",
			`HTTP/3 for the whole server: QUIC on 443/udp for every app with a certificate.
The server opens 443/udp in its firewall — unless a Zero Trust lock keeps 80/443
closed, which closes it with them — and tells browsers with Alt-Svc; the panel
and its API stay on TCP. A firewall in front of the server (the provider's) has
to let 443/udp through too.

HTTP/3 without HTTP/2 works, but a visitor whose network blocks UDP then gets
HTTP/1.1: the two are usually turned on together.

The server tests nginx before it reloads and puts every file back when nginx
refuses or does not open the port; it refuses an nginx that cannot do it or
lacks the latest security fixes. Its reason is shown, nothing changes.

Requires Cipi 5.22.0+, cipi/api 1.51+ and the firewall-view / firewall-manage
abilities.

  cipi-cli nginx http3
  cipi-cli nginx http3 on
  cipi-cli nginx http3 off -y

`+multiServerTip),
	)
}
