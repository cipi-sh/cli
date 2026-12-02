package cmd

import (
	"fmt"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

var appsWebhookCmd = &cobra.Command{
	Use:   "webhook",
	Short: "Manage the Git push-to-deploy webhook of an app",
	Long: `The Git push-to-deploy webhook of an application, of any type.

  cipi-cli apps webhook show myapp                    where a push goes, who answers it
  cipi-cli apps webhook auto myapp off                a push no longer deploys (on: it does)
  cipi-cli apps webhook rotate myapp                  a new secret
  cipi-cli apps webhook recreate myapp                make the hook again on the Git provider

show, auto and rotate need Cipi 5.24.0+ and cipi/api 1.53+; recreate Cipi
5.0.6+ (API 1.15+). All need the apps-edit token ability.`,
}

var appsWebhookShowCmd = &cobra.Command{
	Use:   "show <name>",
	Short: "Where a push goes, who answers it and whether it deploys",
	Long: `The webhook of an app: its URL, who answers a push — the app's cipi/agent, or
Cipi on the server's domain or the app's — whether a push deploys by itself,
and what the Git provider has. An app with no webhook says why (a public
repository that is not yours, no repository).

The secret is printed only with --show-secret (it is always in --json).

  cipi-cli apps webhook show myapp
  cipi-cli apps webhook show myapp --show-secret`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		showSecret, _ := cmd.Flags().GetBool("show-secret")
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result struct {
			Data appWebhook `json:"data"`
		}
		if err := client.Get(appAPIPath(args[0], "/webhook"), &result); err != nil {
			output.Error("Failed to read the webhook: %s", featureErrorHint(err, serverDomainMinAPI, "apps-edit"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		output.Header("Webhook of " + args[0])
		for _, row := range webhookRows(result.Data, showSecret) {
			output.KeyValue(nil, row[0], row[1])
		}
		fmt.Println()
		return nil
	},
}

var appsWebhookAutoCmd = &cobra.Command{
	Use:   "auto <name> <on|off>",
	Short: "Automatic deploys on push, on or off",
	Long: `Turn automatic deploys on or off for an app. On (the default), a push to its
branch deploys. Off, a push is ignored: the app deploys only when asked
("cipi-cli deploy", the panel, the server).

  cipi-cli apps webhook auto myapp off
  cipi-cli apps webhook auto myapp on`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		on, err := onOff(args[1])
		if err != nil {
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result struct {
			Data appWebhook `json:"data"`
		}
		if err := client.Put(appAPIPath(args[0], "/webhook/auto"), map[string]interface{}{"auto": on}, &result); err != nil {
			output.Error("Failed to change automatic deploys: %s", featureErrorHint(err, serverDomainMinAPI, "apps-edit"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		if on {
			output.Success("Automatic deploys on for '%s': a push deploys", args[0])
		} else {
			output.Success("Automatic deploys off for '%s': a push is ignored", args[0])
		}
		fmt.Println()
		return nil
	},
}

var appsWebhookRotateCmd = &cobra.Command{
	Use:   "rotate <name>",
	Short: "A new webhook secret, for any type of app",
	Long: `Make a new webhook secret: the old one stops working at once. The server
registers it on the Git provider when it has the provider's token; otherwise
the new secret is printed, to be set in the repository's webhook.

  cipi-cli apps webhook rotate myapp`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result struct {
			Data       appWebhook `json:"data"`
			Registered bool       `json:"registered"`
			Message    string     `json:"message"`
		}
		if err := client.Post(appAPIPath(args[0], "/webhook/rotate"), nil, &result); err != nil {
			output.Error("Failed to rotate the secret: %s", featureErrorHint(err, serverDomainMinAPI, "apps-edit"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result)
			return nil
		}
		output.Success("New webhook secret for '%s'", args[0])
		if result.Registered {
			output.KeyValue(nil, "Provider", "the new secret is registered")
		} else {
			// Nobody registered it for us: it has to be pasted into the provider.
			for _, row := range webhookRows(result.Data, true) {
				if row[0] == "URL" || row[0] == "Secret" {
					output.KeyValue(nil, row[0], row[1])
				}
			}
			output.Warn("The Git provider still has the old secret: set the new one in the repository's webhook.")
		}
		fmt.Println()
		return nil
	},
}

var appsWebhookRecreateCmd = &cobra.Command{
	Use:   "recreate <name>",
	Short: "Recreate the Git webhook (optionally rotating its secret)",
	Long: `Recreate the GitHub/GitLab webhook for an application (async job).

Use --rotate-secret to also generate a new CIPI_WEBHOOK_TOKEN. The webhook URL
and token reported by the server are printed when the job completes.

  cipi-cli apps webhook recreate myapp
  cipi-cli apps webhook recreate myapp --rotate-secret`,
	Example: `  cipi-cli apps webhook recreate myapp
  cipi-cli prod apps webhook recreate myapp --rotate-secret`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		rotate, _ := cmd.Flags().GetBool("rotate-secret")

		client, err := mustClient()
		if err != nil {
			return err
		}

		var body map[string]interface{}
		if rotate {
			body = map[string]interface{}{"rotate_secret": true}
		}

		output.Info("Recreating webhook for '%s'...", args[0])
		job, err := client.DoAsyncAndWaitResult("POST", appAPIPath(args[0], "/webhook/recreate"), body)
		if err != nil {
			output.Error("Failed to recreate webhook: %s", apiErrorHint(err, "1.15.0", "apps-edit"))
			return err
		}

		result, _ := jobResultMap(job)
		if jsonFlag {
			output.PrintJSON(map[string]interface{}{"data": result})
			return nil
		}

		output.Success("Webhook recreated for '%s'", args[0])
		if result != nil {
			for _, f := range []struct{ key, label string }{
				{"webhook_url", "Webhook URL"},
				{"webhook_token", "Webhook token"},
				{"webhook_id", "Webhook ID"},
				{"rotated", "Secret rotated"},
			} {
				if v, ok := result[f.key]; ok && v != nil {
					output.KeyValue(nil, f.label, formatFieldValue(v))
				}
			}
		}
		fmt.Println()
		return nil
	},
}

func init() {
	appsWebhookRecreateCmd.Flags().Bool("rotate-secret", false, "Also rotate CIPI_WEBHOOK_TOKEN")

	appsWebhookShowCmd.Flags().Bool("show-secret", false, "Print the webhook secret")

	appsWebhookCmd.AddCommand(appsWebhookShowCmd, appsWebhookAutoCmd, appsWebhookRotateCmd, appsWebhookRecreateCmd)
	appsCmd.AddCommand(appsWebhookCmd)
}
