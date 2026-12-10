package cmd

import (
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/api"
	"github.com/spf13/cobra"
)

// The audit trail of the API (cipi/api 1.57.0): what was changed, read or
// refused through the panel, the API and MCP — and (cipi/api 1.58.0, Cipi
// 5.30.0) the server's ledger of changes made over SSH, by cron, by timers.
// cipi-cli says who is behind the token with X-Cipi-Actor: CIPI_ACTOR, else
// the OS user.
const auditLogMinAPI = "1.57.0"

var auditLogCmd = &cobra.Command{
	Use:     "audit-log",
	Aliases: []string{"audit"},
	Short:   "Who changed what on the server: the panel, the API, MCP and SSH",
	Long: `Who changed what (ability audit-view), newest first:

  the audit trail of the panel API (cipi/api 1.57.0+) — every request that
  changed something, read a secret (an app's .env, the backup key) or was
  refused, and every MCP tool call: the token, its address, the person it
  acted for and where that person was (claimed), the app, the job;

  the server's own ledger (cipi/api 1.58.0+, Cipi 5.30.0+) — every change made
  with sudo cipi over SSH, by cron or by a timer: the user who logged in, the
  SSH key and address of the session, what Cipi did and the command.

--source=api or --source=server reads one side. Who opened the trail itself is
left out; --with-reads shows it. --verify walks both hash chains instead.

cipi-cli sends CIPI_ACTOR as the actor of its own requests, else your OS user.

  cipi-cli audit-log
  cipi-cli audit-log --days=30 --app=shop
  cipi-cli audit-log --source=server            # what was done over SSH, cron
  cipi-cli audit-log --status=4xx --event=auth.denied
  cipi-cli audit-log --verify`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		verify, _ := cmd.Flags().GetBool("verify")
		client, err := mustClient()
		if err != nil {
			return err
		}
		if verify {
			var res struct {
				Data api.AuditChain `json:"data"`
			}
			if err := client.Get("/api/audit-log/verify", &res); err != nil {
				output.Error("Failed to verify the audit trail: %s", featureErrorHint(err, auditLogMinAPI, "audit-view"))
				return err
			}
			if jsonFlag {
				output.PrintJSON(res)
				return nil
			}
			output.Header("Audit trail: hash chains")
			broken := !printChain("The panel and the API", res.Data)
			if res.Data.Server != nil {
				broken = !printChain("The server (cipi audit)", *res.Data.Server) || broken
			}
			if broken {
				return fmt.Errorf("an audit trail was altered")
			}
			return nil
		}
		f := api.AuditLogFilters{}
		f.Days, _ = cmd.Flags().GetInt("days")
		f.App, _ = cmd.Flags().GetString("app")
		f.Token, _ = cmd.Flags().GetString("token")
		f.Event, _ = cmd.Flags().GetString("event")
		f.Status, _ = cmd.Flags().GetString("status")
		f.Actor, _ = cmd.Flags().GetString("actor")
		f.PerPage, _ = cmd.Flags().GetInt("limit")
		f.Page, _ = cmd.Flags().GetInt("page")
		f.Source, _ = cmd.Flags().GetString("source")
		withReads, _ := cmd.Flags().GetBool("with-reads")
		f.HideAuditReads = !withReads
		path, err := api.AuditLogPath(f)
		if err != nil {
			output.Error("%s", err)
			return err
		}
		var page api.AuditLogPage
		if err := client.Get(path, &page); err != nil {
			output.Error("Failed to read the audit trail: %s", featureErrorHint(err, auditLogMinAPI, "audit-view"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(page)
			return nil
		}
		output.Header(fmt.Sprintf("Audit trail: last %d day(s)", page.Meta.Days))
		if len(page.Data) == 0 {
			fmt.Println("  Nothing recorded")
			fmt.Println()
			return nil
		}
		t := output.NewTable("#", "TIME (UTC)", "WHO", "FROM", "WHAT", "STATUS")
		for _, r := range page.Data {
			when := strings.Replace(strings.TrimSuffix(r.TS, "Z"), "T", " ", 1)
			if r.IsServer() {
				t.Row("S"+fmt.Sprint(r.Seq), when, serverWho(r), dash(r.IP), "["+originLabel(r.Origin)+"] "+r.Action+serverCommand(r), "done")
				continue
			}
			who := "—"
			if r.Token != nil && r.Token.Name != "" {
				who = r.Token.Name
			}
			if r.Actor != "" {
				who += " / " + r.Actor
			}
			from := r.IP
			if r.ActorIP != "" && r.ActorIP != r.IP {
				from = r.ActorIP + " via " + r.IP
			}
			what := r.Method + " " + r.Path
			if r.Tool != "" {
				what = "MCP " + r.Tool
			}
			if r.JobID != "" {
				what += " (job " + r.JobID[:min(8, len(r.JobID))] + ")"
			}
			t.Row(fmt.Sprint(r.Seq), when, who, from, what, fmt.Sprint(r.Status))
		}
		t.Flush()
		fmt.Printf("\n  %d of %d — S: a change made on the server (SSH, cron); the person and the address after a token are claimed by the client. Hash chains: cipi-cli audit-log --verify\n", len(page.Data), page.Meta.Total)
		if s := page.Meta.Sources; s != nil && s.Server != nil && s.Server.Available != nil && !*s.Server.Available && s.Server.Reason != "" {
			fmt.Printf("  Changes made on the server are not listed: %s\n", s.Server.Reason)
		}
		if page.Meta.Truncated != "" {
			fmt.Printf("  %s\n", page.Meta.Truncated)
		}
		fmt.Println()
		return nil
	},
}

// printChain says how one chain is; false when it is broken.
func printChain(name string, c api.AuditChain) bool {
	switch c.Chain {
	case "ok":
		output.Success("%s: intact, %d record(s), #%d to #%d", name, c.Records, deref(c.FirstSeq), deref(c.LastSeq))
	case "empty":
		output.Info("%s: nothing recorded yet", name)
	case "unavailable":
		output.Info("%s: %s", name, c.Reason)
	default:
		output.Error("%s: broken at record #%d: %s", name, deref(c.BrokenAt), c.Reason)
		return false
	}
	return true
}

func serverWho(r api.AuditRecord) string {
	who := r.Operator
	if who == "" {
		who = r.SudoUser
	}
	if who == "" {
		who = "root"
	}
	if r.Key != "" {
		who += " (key " + r.Key + ")"
	}
	return who
}

func serverCommand(r api.AuditRecord) string {
	if r.Command == "" {
		return ""
	}
	return " — " + r.Command
}

func originLabel(o string) string {
	switch o {
	case "ssh":
		return "SSH"
	case "api":
		return "panel/API"
	case "systemd":
		return "timer"
	case "":
		return "server"
	}
	return o
}

func dash(s string) string {
	if s == "" {
		return "—"
	}
	return s
}

func deref(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

func init() {
	auditLogCmd.Flags().Int("days", 7, "How far back, in days (1–3650)")
	auditLogCmd.Flags().String("app", "", "Only the records of this app")
	auditLogCmd.Flags().String("token", "", "Only the records of the token with this name")
	auditLogCmd.Flags().String("event", "", "api.request, api.read, mcp.call, auth.denied or cli.action (a change made on the server)")
	auditLogCmd.Flags().String("source", "", "all (the default), api or server (sudo cipi over SSH, cron, timers)")
	auditLogCmd.Flags().Bool("with-reads", false, "Show who opened the audit trail too")
	auditLogCmd.Flags().String("status", "", "An HTTP status (403) or a class (4xx)")
	auditLogCmd.Flags().String("actor", "", "Only the records of this actor")
	auditLogCmd.Flags().Int("limit", 50, "At most this many records (up to 200)")
	auditLogCmd.Flags().Int("page", 1, "Page")
	auditLogCmd.Flags().Bool("verify", false, "Walk the hash chain instead of listing")
	rootCmd.AddCommand(auditLogCmd)
}
