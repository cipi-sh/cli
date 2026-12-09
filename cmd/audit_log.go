package cmd

import (
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/api"
	"github.com/spf13/cobra"
)

// The audit trail of the API (cipi/api 1.57.0): what was changed, read or
// refused through the panel, the API and MCP. cipi-cli says who is behind the
// token with X-Cipi-Actor: CIPI_ACTOR, else the OS user.
const auditLogMinAPI = "1.57.0"

var auditLogCmd = &cobra.Command{
	Use:     "audit-log",
	Aliases: []string{"audit"},
	Short:   "The panel API's audit trail: who changed what, from where",
	Long: `The audit trail of the panel API (cipi/api 1.57.0+, ability audit-view):
every request that changed something, read a secret (an app's .env, the backup
key) or was refused, and every MCP tool call — the token, its address, the
person it acted for (claimed: X-Cipi-Actor), the app, the job. Newest first.
--verify walks its hash chain instead.

cipi-cli sends CIPI_ACTOR as the actor of its own requests, else your OS user.

  cipi-cli audit-log
  cipi-cli audit-log --days=30 --app=shop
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
			output.Header("Audit trail: hash chain")
			c := res.Data
			switch c.Chain {
			case "ok":
				output.Success("Intact: %d record(s), #%d to #%d", c.Records, deref(c.FirstSeq), deref(c.LastSeq))
			case "empty":
				output.Info("Nothing recorded yet")
			default:
				output.Error("Broken at record #%d: %s", deref(c.BrokenAt), c.Reason)
				return fmt.Errorf("the audit trail was altered")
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
			who := "—"
			if r.Token != nil && r.Token.Name != "" {
				who = r.Token.Name
			}
			if r.Actor != "" {
				who += " / " + r.Actor
			}
			what := r.Method + " " + r.Path
			if r.Tool != "" {
				what = "MCP " + r.Tool
			}
			if r.JobID != "" {
				what += " (job " + r.JobID[:min(8, len(r.JobID))] + ")"
			}
			t.Row(fmt.Sprint(r.Seq), strings.Replace(strings.TrimSuffix(r.TS, "Z"), "T", " ", 1), who, r.IP, what, fmt.Sprint(r.Status))
		}
		t.Flush()
		fmt.Printf("\n  %d of %d — the actor after the token is claimed by the client. Hash chain: cipi-cli audit-log --verify\n\n", len(page.Data), page.Meta.Total)
		return nil
	},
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
	auditLogCmd.Flags().String("event", "", "api.request, api.read, mcp.call or auth.denied")
	auditLogCmd.Flags().String("status", "", "An HTTP status (403) or a class (4xx)")
	auditLogCmd.Flags().String("actor", "", "Only the records of this actor")
	auditLogCmd.Flags().Int("limit", 50, "At most this many records (up to 200)")
	auditLogCmd.Flags().Int("page", 1, "Page")
	auditLogCmd.Flags().Bool("verify", false, "Walk the hash chain instead of listing")
	rootCmd.AddCommand(auditLogCmd)
}
