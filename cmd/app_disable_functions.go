package cmd

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

// PHP functions disabled for one app, in its PHP-FPM pool (Cipi 5.28.1,
// cipi/api 1.56.0). The panel lists and adds; taking a function off the list
// is the server's shell only, so there is no remove here.
const disableFunctionsMinAPI = "1.56.0"

var phpFunctionName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]{0,63}$`)

var appsDisableFunctionsCmd = &cobra.Command{
	Use:     "disable-functions",
	Aliases: []string{"disable-function"},
	Short:   "PHP functions disabled for an app (its PHP-FPM pool)",
	Long: `List or add the PHP functions disabled in an app's PHP-FPM pool
(Cipi 5.28.1+, cipi/api 1.56.0+). Web requests only: queue workers, artisan
and cron run on PHP's CLI. Nothing is disabled unless you add it.

Taking a function off the list is the server's, not the API's:
  sudo cipi ini disable remove <function> --app=<app>

  cipi-cli apps disable-functions list myapp
  cipi-cli apps disable-functions add myapp exec,shell_exec,system`,
}

type disableFunctionsData struct {
	App       string   `json:"app"`
	PHP       string   `json:"php"`
	Functions []string `json:"functions"`
	Suggested []string `json:"suggested"`
}

var appsDisableFunctionsListCmd = &cobra.Command{
	Use:   "list <app>",
	Short: "Show the PHP functions disabled for an app",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result struct {
			Data disableFunctionsData `json:"data"`
		}
		if err := client.Get(appAPIPath(args[0], "/disable-functions"), &result); err != nil {
			output.Error("Failed to read the disabled functions: %s", featureErrorHint(err, disableFunctionsMinAPI, "apps-view"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result)
			return nil
		}
		output.Header(fmt.Sprintf("PHP functions disabled: %s", args[0]))
		if len(result.Data.Functions) == 0 {
			fmt.Println("  none")
		} else {
			fmt.Printf("  %s\n", strings.Join(result.Data.Functions, ", "))
		}
		fmt.Println()
		if len(result.Data.Suggested) > 0 {
			fmt.Printf("  What Cipi's webhook pools disable: %s\n", strings.Join(result.Data.Suggested, ","))
		}
		fmt.Printf("  Taking one off: sudo cipi ini disable remove <function> --app=%s (on the server)\n\n", args[0])
		return nil
	},
}

// disableFunctionNames splits "exec,shell_exec system" into names, lower-cased,
// once each, in the order given; an error names the first that is not a
// function name.
func disableFunctionNames(args []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, a := range args {
		for _, n := range strings.FieldsFunc(a, func(r rune) bool { return r == ',' || r == ' ' }) {
			if !phpFunctionName.MatchString(n) {
				return nil, fmt.Errorf("not a PHP function name: %q", n)
			}
			n = strings.ToLower(n)
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("name at least one function")
	}
	if len(out) > 100 {
		return nil, fmt.Errorf("at most 100 functions")
	}
	return out, nil
}

var appsDisableFunctionsAddCmd = &cobra.Command{
	Use:   "add <app> <function>[,<function>…]",
	Short: "Disable PHP functions for an app (restarts its PHP-FPM)",
	Args:  cobra.MinimumNArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		names, err := disableFunctionNames(args[1:])
		if err != nil {
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		output.Info("Disabling %s for '%s' (the PHP-FPM of its PHP version restarts)...", strings.Join(names, ", "), args[0])
		if err := client.DoAsyncAndWait("POST", appAPIPath(args[0], "/disable-functions"), map[string]interface{}{"functions": names}); err != nil {
			output.Error("Failed: %s", featureErrorHint(err, disableFunctionsMinAPI, "apps-edit"))
			return err
		}
		output.Success("Disabled for '%s': %s", args[0], strings.Join(names, ", "))
		return nil
	},
}

func init() {
	appsDisableFunctionsCmd.AddCommand(appsDisableFunctionsListCmd)
	appsDisableFunctionsCmd.AddCommand(appsDisableFunctionsAddCmd)
	appsCmd.AddCommand(appsDisableFunctionsCmd)
}
