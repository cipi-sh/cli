package cmd

import (
	"fmt"

	"github.com/cipi-sh/cli/internal/api"
	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

var sslCmd = &cobra.Command{
	Use:   "ssl",
	Short: "Manage SSL certificates",
	Long: `Install and manage SSL certificates for applications: the Let's Encrypt one
Cipi issues and renews, or one of your own.

  cipi-cli ssl install myapp
  cipi-cli ssl force myapp
  cipi-cli prod ssl install myapp
  cipi-cli ssl custom install myapp --cert fullchain.pem --key privkey.pem

DNS for the app domain (and aliases) must already point to the server.

` + multiServerTip,
	Example: `  cipi-cli ssl install myapp
  cipi-cli ssl force myapp
  cipi-cli prod ssl install myapp`,
}

var sslForceCmd = &cobra.Command{
	Use:   "force <app>",
	Short: "Re-apply HTTP → HTTPS redirect",
	Long: `Re-apply the HTTP to HTTPS redirect without issuing a new certificate.

Requires Cipi 4.8+.

  cipi-cli ssl force myapp
  cipi-cli prod ssl force myapp`,
	Example: `  cipi-cli ssl force myapp
  cipi-cli prod ssl force myapp`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := api.NewClient()
		if err != nil {
			output.Error("%s", err)
			return err
		}

		output.Info("Forcing HTTPS redirect for '%s'...", args[0])
		if err := client.DoAsyncAndWait("POST", fmt.Sprintf("/api/apps/%s/ssl/force", args[0]), nil); err != nil {
			output.Error("SSL force failed: %s", apiErrorHint(err, "4.8", "ssl-manage"))
			return err
		}

		output.Success("HTTPS redirect re-applied for '%s'", args[0])
		fmt.Println()
		return nil
	},
}

var sslInstallCmd = &cobra.Command{
	Use:   "install <app>",
	Short: "Install a Let's Encrypt SSL certificate",
	Long: `Request and install a Let's Encrypt certificate for the application's
primary domain and aliases.

Waits for the async job to finish before returning.

An app served with a certificate of your own (cipi-cli ssl custom) is left as
it is unless --replace-custom is given: Let's Encrypt's then takes its place
once issued, and yours is removed.

  cipi-cli ssl install myapp
  cipi-cli staging ssl install myapp
  cipi-cli ssl install myapp --replace-custom`,
	Example: `  cipi-cli ssl install myapp
  cipi-cli ssl force myapp
  cipi-cli prod ssl install myapp`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		replaceCustom, _ := cmd.Flags().GetBool("replace-custom")
		client, err := api.NewClient()
		if err != nil {
			output.Error("%s", err)
			return err
		}

		output.Info("Installing SSL for '%s'...", args[0])
		if err := client.DoAsyncAndWait("POST", fmt.Sprintf("/api/apps/%s/ssl", args[0]), sslInstallBody(replaceCustom)); err != nil {
			if isHTTPStatus(err, 409) && !replaceCustom {
				output.Error("SSL installation failed: '%s' is served with a certificate of your own. To put Let's Encrypt's in its place: cipi-cli ssl install %s --replace-custom", args[0], args[0])
				return err
			}
			output.Error("SSL installation failed: %s", err)
			return err
		}

		output.Success("SSL certificate installed for '%s'", args[0])
		fmt.Println()
		return nil
	},
}

// sslInstallBody is nil — the request every server takes — unless the
// certificate of your own is to be replaced.
func sslInstallBody(replaceCustom bool) interface{} {
	if !replaceCustom {
		return nil
	}
	return map[string]interface{}{"replace_custom": true}
}

func init() {
	sslInstallCmd.Flags().Bool("replace-custom", false, "The app is served with a certificate of your own: put Let's Encrypt's in its place")
	sslCmd.AddCommand(sslInstallCmd, sslForceCmd)
	rootCmd.AddCommand(sslCmd)
}
