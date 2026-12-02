package cmd

import (
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

// runSuggestions is what is worth running in an app, by its type (API 1.53+).
type runSuggestions struct {
	App       string   `json:"app"`
	Type      string   `json:"type"`
	Commands  []string `json:"commands"`
	Suggested []string `json:"suggested"`
}

var runCommandsCmd = &cobra.Command{
	Use:   "run-commands [app]",
	Short: "List whitelisted app run commands, and what is worth running in an app",
	Long: `List binaries allowed by POST /api/apps/{name}/run.

With an app, also what is worth running in it, by its type: WP-CLI for a
WordPress app (wp plugin list, wp cache flush…), the console for a Symfony one
(php bin/console cache:clear…), npm for a Node app, Composer and npm for a
Laravel app. Each runs in the release being served.

  cipi-cli run-commands
  cipi-cli run-commands myblog

Requires Cipi 5.0.3+ and the apps-run token ability; the suggestions for an
app need Cipi 5.24.0+ and cipi/api 1.53+.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}

		if len(args) == 1 {
			var forApp struct {
				Data runSuggestions `json:"data"`
			}
			if err := client.Get(appAPIPath(args[0], "/run-commands"), &forApp); err != nil {
				output.Error("Failed to list the commands of '%s': %s", args[0], featureErrorHint(err, serverDomainMinAPI, "apps-run"))
				return err
			}
			if jsonFlag {
				output.PrintJSON(forApp.Data)
				return nil
			}
			output.Header(fmt.Sprintf("Commands for %s (%s)", args[0], forApp.Data.Type))
			for _, c := range forApp.Data.Suggested {
				fmt.Printf("  cipi-cli apps run %s %s\n", args[0], c)
			}
			fmt.Println()
			output.Dim.Println("  Allowed programs: " + strings.Join(forApp.Data.Commands, ", "))
			fmt.Println()
			return nil
		}

		var result struct {
			Data interface{} `json:"data"`
		}
		if err := client.Get("/api/run-commands", &result); err != nil {
			output.Error("Failed to list run commands: %s", apiErrorHint(err, "5.0.3", "apps-run"))
			return err
		}

		if jsonFlag {
			output.PrintJSON(result)
			return nil
		}

		output.Header("Whitelisted run commands")
		switch v := result.Data.(type) {
		case []interface{}:
			for _, item := range v {
				fmt.Printf("  • %v\n", item)
			}
		default:
			printDataWrapper(result.Data)
		}
		fmt.Println()
		return nil
	},
}

var appsRunCmd = &cobra.Command{
	Use:   "run <name> [command...]",
	Short: "Run a whitelisted command as the app user (async job)",
	Long: `Execute a non-interactive whitelisted binary as the app user.

Use 'cipi-cli run-commands' to see allowed commands, and 'cipi-cli
run-commands <app>' for what is worth running in an app of its type. Requires
Cipi 5.0.3+ and the apps-run token ability.

  cipi-cli apps run myapp composer install --no-dev
  cipi-cli apps run myapp npm run build
  cipi-cli apps run myblog wp plugin list                 WordPress (WP-CLI)
  cipi-cli apps run myapi php bin/console cache:clear     Symfony`,
	Args: cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		command := strings.Join(args[1:], " ")

		client, err := mustClient()
		if err != nil {
			return err
		}

		body := map[string]string{"command": command}
		output.Info("Running on '%s': %s", args[0], command)
		if err := client.DoAsyncAndWait("POST", appAPIPath(args[0], "/run"), body); err != nil {
			output.Error("Run failed: %s", apiErrorHint(err, "5.0.3", "apps-run"))
			return err
		}

		output.Success("Command completed on '%s'", args[0])
		fmt.Println()
		return nil
	},
}

func init() {
	appsCmd.AddCommand(appsRunCmd)
	rootCmd.AddCommand(runCommandsCmd)
}
