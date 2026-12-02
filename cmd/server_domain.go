package cmd

import (
	"fmt"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

// The server's own domain, the webhook Cipi answers for every app and the
// previews of a branch came with Cipi 5.24.0 and cipi/api 1.53.
const serverDomainMinAPI = "1.53.0"

func printServerDomain(s serverDomainStatus) {
	output.Header("Server domain")
	for _, row := range serverDomainSummary(s) {
		output.KeyValue(nil, row[0], row[1])
	}
	if !s.Configured {
		fmt.Println()
		output.Dim.Println("  A wildcard record that points at the server (*.example.com): under it Cipi answers")
		output.Dim.Println("  every app's Git webhook — no cipi/agent needed — and makes the previews of a branch.")
		output.Dim.Println("  cipi-cli server domain set '*.example.com'")
	}
	fmt.Println()
}

var serverCmd = &cobra.Command{
	Use:   "server",
	Short: "Settings of the server itself",
	Long: `Settings of the server itself.

  cipi-cli server domain                       the server's own wildcard domain
  cipi-cli server domain set '*.example.com'   set it`,
}

var serverDomainCmd = &cobra.Command{
	Use:   "domain",
	Short: "The server's own wildcard domain: webhooks without cipi/agent, previews",
	Long: `A wildcard DNS record that points at the server — *.example.com, or a level
down, *.cipi.example.com. Under it Cipi makes the names it needs:

  webhooks.<domain>/<app>              the Git webhook of every app, answered by Cipi:
                                       a Laravel app deploys on push without cipi/agent
                                       (where the agent is installed, it comes first)
  api.<domain>                         what "cipi api" suggests on the server
  <app>-<branch>-<random>.<domain>     the previews of a branch (cipi-cli previews)

  cipi-cli server domain                       show it
  cipi-cli server domain set '*.example.com'   set it (checks the DNS, issues the certificate)
  cipi-cli server domain sync                  write every app's webhook endpoint again
  cipi-cli server domain remove                remove it

Requires Cipi 5.24.0+, cipi/api 1.53+ and the apps-view ability (nginx-manage
to change it).`,
	Example: `  cipi-cli server domain
  cipi-cli prod server domain --json`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result serverDomainResponse
		if err := client.Get("/api/server/domain", &result); err != nil {
			output.Error("Failed to read the server domain: %s", featureErrorHint(err, serverDomainMinAPI, "apps-view"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		printServerDomain(result.Data)
		return nil
	},
}

var serverDomainSetCmd = &cobra.Command{
	Use:   "set <*.domain>",
	Short: "Set the server's domain (checks the DNS, issues the certificate)",
	Long: `Set the server's domain: a wildcard record that points at the server, given
with or without its "*.".

The server checks the DNS before it changes anything — webhooks.<domain> and a
name nobody made must both reach it — then writes the webhook vhost, issues its
certificate and moves the webhooks it registered on the Git providers. Runs as
a job; a record that does not reach the server is its failure.

  cipi-cli server domain set '*.example.com'
  cipi-cli server domain set cipi.example.com
  cipi-cli server domain set '*.example.com' --skip-dns-check   behind a proxy the server cannot see through
  cipi-cli server domain set '*.example.com' --no-ssl           no certificate now (Git providers call https)`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		noSSL, _ := cmd.Flags().GetBool("no-ssl")
		skipDNS, _ := cmd.Flags().GetBool("skip-dns-check")

		wildcard := wildcardOf(args[0])
		if wildcard == "" {
			err := fmt.Errorf("%q is not a domain: give a wildcard record that points at the server, such as *.example.com", args[0])
			output.Error("%s", err)
			return err
		}

		client, err := mustClient()
		if err != nil {
			return err
		}
		body := map[string]interface{}{"domain": wildcard}
		if noSSL {
			body["ssl"] = false
		}
		if skipDNS {
			body["skip_dns_check"] = true
		}

		output.Info("Setting the server domain to %s...", wildcard)
		job, err := client.DoAsyncAndWaitResult("PUT", "/api/server/domain", body)
		if err != nil {
			output.Error("Failed to set the server domain: %s", featureErrorHint(err, serverDomainMinAPI, "nginx-manage"))
			return err
		}
		result, _ := jobResultMap(job)
		if jsonFlag {
			output.PrintJSON(map[string]interface{}{"data": result})
			return nil
		}
		output.Success("Server domain set to %s", wildcard)
		if result != nil {
			if v, ok := result["webhooks"]; ok && v != nil {
				output.KeyValue(nil, "Webhooks", formatFieldValue(v))
			}
			if v, ok := result["certificate"].(bool); ok && !v && !noSSL {
				output.Warn("No certificate yet for the webhook host: Git providers call https. Run the command again once the DNS has spread.")
			}
		}
		fmt.Println()
		return nil
	},
}

var serverDomainRemoveCmd = &cobra.Command{
	Use:   "remove",
	Short: "Remove the server's domain",
	Long: `Remove the server's domain: the webhook vhost and its certificate go, and the
webhooks Cipi registered return to each app's own domain — where a Laravel app
needs cipi/agent again to deploy on push. Refused while previews live under
the domain.

Prompts for confirmation unless -y / --yes is passed.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		yes, _ := cmd.Flags().GetBool("yes")
		if !yes && !output.Confirm("Remove the server domain? Webhooks on it stop answering.") {
			output.Warn("Aborted")
			return nil
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		output.Info("Removing the server domain...")
		if err := client.DoAsyncAndWait("DELETE", "/api/server/domain", nil); err != nil {
			output.Error("Failed to remove the server domain: %s", featureErrorHint(err, serverDomainMinAPI, "nginx-manage"))
			return err
		}
		output.Success("Server domain removed")
		fmt.Println()
		return nil
	},
}

var serverDomainSyncCmd = &cobra.Command{
	Use:   "sync",
	Short: "Write every app's webhook endpoint again",
	Long: `Write every app's location under webhooks.<domain>, its pool and its
webhook.json again, as they should be (a vhost changed by hand).`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result serverDomainResponse
		if err := client.Post("/api/server/domain/sync", nil, &result); err != nil {
			output.Error("Failed to write the webhook endpoints: %s", featureErrorHint(err, serverDomainMinAPI, "nginx-manage"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		output.Success("Webhook endpoints written again")
		printServerDomain(result.Data)
		return nil
	},
}

func init() {
	serverDomainSetCmd.Flags().Bool("no-ssl", false, "No certificate now (Git providers call https)")
	serverDomainSetCmd.Flags().Bool("skip-dns-check", false, "Skip the DNS check (the server sits behind a proxy)")
	serverDomainRemoveCmd.Flags().BoolP("yes", "y", false, "Skip confirmation")

	serverDomainCmd.AddCommand(serverDomainSetCmd, serverDomainRemoveCmd, serverDomainSyncCmd)
	serverCmd.AddCommand(serverDomainCmd)
	rootCmd.AddCommand(serverCmd)
}
