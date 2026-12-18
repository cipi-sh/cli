package cmd

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

// The PHP settings (php.ini) of the server and of each app (Cipi 5.35.0,
// cipi/api 1.63.0). The server's are written for every PHP installed, FPM and
// CLI; an app's go in its PHP-FPM pool. What can be written is the server's
// catalog ("php ini keys"); resetting everything at once is the server's
// shell only, so there is no reset here.
const phpIniMinAPI = "1.63.0"

var (
	phpIniKey   = regexp.MustCompile(`^[a-z][a-z0-9_]*(\.[a-z0-9_]+)*$`)
	phpIniValue = regexp.MustCompile(`^[A-Za-z0-9_+./:-]{1,64}$`)
)

type phpIniSetting struct {
	Key         string  `json:"key"`
	Type        string  `json:"type"`
	Description string  `json:"description"`
	Value       *string `json:"value"`
	Source      string  `json:"source"`
	Set         bool    `json:"set"`
	ServerValue *string `json:"server_value,omitempty"`
}

type phpIniData struct {
	Scope    string          `json:"scope"`
	App      *string         `json:"app"`
	PHP      string          `json:"php"`
	Versions []string        `json:"versions"`
	FPM      bool            `json:"fpm"`
	Settings []phpIniSetting `json:"settings"`
}

type phpIniResponse struct {
	Data phpIniData `json:"data"`
}

// phpIniPath is "/api/php/ini" for the server, "/api/apps/<app>/ini" for an app.
func phpIniPath(app string) string {
	if app == "" {
		return "/api/php/ini"
	}
	return appAPIPath(app, "/ini")
}

// phpIniAbility names the ability a token needs: the server's settings are
// php-view / php-manage, an app's apps-view / apps-edit.
func phpIniAbility(app string, write bool) string {
	switch {
	case app == "" && write:
		return "php-manage"
	case app == "":
		return "php-view"
	case write:
		return "apps-edit"
	}
	return "apps-view"
}

// phpIniPairs reads "key=value" words into a map, in the order given. A name
// is a setting's name, a value one word: anything else is refused here, before
// a request is made.
func phpIniPairs(args []string) (map[string]string, []string, error) {
	settings := map[string]string{}
	var order []string
	for _, a := range args {
		key, value, found := strings.Cut(a, "=")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !found || key == "" {
			return nil, nil, fmt.Errorf("%q is not <key>=<value> (upload_max_filesize=64M)", a)
		}
		if !phpIniKey.MatchString(key) || len(key) > 64 {
			return nil, nil, fmt.Errorf("%q is not the name of a PHP setting (memory_limit, upload_max_filesize, opcache.enable)", key)
		}
		if value == "" {
			return nil, nil, fmt.Errorf("no value for %s — to take a value back: unset %s", key, key)
		}
		if !phpIniValue.MatchString(value) {
			return nil, nil, fmt.Errorf("the value of %s is a size (512M), a number, On or Off, a timezone (Europe/Rome): one word, 64 characters at most", key)
		}
		if _, twice := settings[key]; twice {
			return nil, nil, fmt.Errorf("%s is given twice", key)
		}
		settings[key] = value
		order = append(order, key)
	}
	if len(order) == 0 {
		return nil, nil, fmt.Errorf("give at least one <key>=<value>")
	}
	return settings, order, nil
}

// phpIniNames reads setting names, split on commas and spaces, once each.
func phpIniNames(args []string) ([]string, error) {
	seen := map[string]bool{}
	var out []string
	for _, a := range args {
		for _, n := range strings.FieldsFunc(a, func(r rune) bool { return r == ',' || r == ' ' }) {
			if !phpIniKey.MatchString(n) || len(n) > 64 {
				return nil, fmt.Errorf("%q is not the name of a PHP setting", n)
			}
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("name at least one setting")
	}
	return out, nil
}

// phpIniSourceLabel says in words where a value comes from.
func phpIniSourceLabel(source string) string {
	switch source {
	case "app":
		return "this app"
	case "limit":
		return "the app's limits"
	case "server":
		return "the server"
	case "cipi":
		return "Cipi (the server's RAM)"
	case "default":
		return "PHP default"
	}
	return "—"
}

func phpIniList(app string) error {
	client, err := mustClient()
	if err != nil {
		return err
	}
	var result phpIniResponse
	if err := client.Get(phpIniPath(app), &result); err != nil {
		output.Error("Failed to read the PHP settings: %s", featureErrorHint(err, phpIniMinAPI, phpIniAbility(app, false)))
		return err
	}
	if jsonFlag {
		output.PrintJSON(result)
		return nil
	}
	d := result.Data
	if app == "" {
		output.Header(fmt.Sprintf("PHP settings — the server (PHP %s)", d.PHP))
	} else {
		output.Header(fmt.Sprintf("PHP settings — %s (PHP %s)", app, d.PHP))
	}
	headers := []string{"SETTING", "VALUE", "SET BY"}
	if app != "" {
		headers = append(headers, "SERVER")
	}
	t := output.NewTable(headers...)
	for _, s := range d.Settings {
		value := "—"
		if s.Value != nil && *s.Value != "" {
			value = *s.Value
		}
		row := []string{s.Key, value, phpIniSourceLabel(s.Source)}
		if app != "" {
			server := "—"
			if s.ServerValue != nil && *s.ServerValue != "" {
				server = *s.ServerValue
			}
			row = append(row, server)
		}
		t.Row(row...)
	}
	t.Flush()
	fmt.Println()
	if app == "" {
		if len(d.Versions) > 1 {
			output.Info("A change is written for every PHP installed (%s), FPM and CLI", strings.Join(d.Versions, ", "))
		}
		output.Info("cipi-cli php ini set upload_max_filesize=64M")
	} else {
		if !d.FPM {
			output.Warn("%s is not served by PHP-FPM (Octane, Node): a value in its pool does not reach it", app)
		}
		output.Info("cipi-cli apps ini set %s upload_max_filesize=64M   ·   cipi-cli apps ini unset %s <key> (it follows the server again)", app, app)
	}
	fmt.Println()
	return nil
}

func phpIniSet(app string, args []string) error {
	settings, order, err := phpIniPairs(args)
	if err != nil {
		output.Error("%s", err)
		return err
	}
	client, err := mustClient()
	if err != nil {
		return err
	}
	var shown []string
	for _, k := range order {
		shown = append(shown, k+" = "+settings[k])
	}
	if app == "" {
		output.Info("Setting %s for the server (every PHP-FPM restarts)...", strings.Join(shown, ", "))
	} else {
		output.Info("Setting %s for '%s' (the PHP-FPM of its PHP version restarts)...", strings.Join(shown, ", "), app)
	}
	job, err := client.DoAsyncAndWaitResult("PUT", phpIniPath(app), map[string]interface{}{"settings": settings})
	if err != nil {
		output.Error("Failed: %s", featureErrorHint(err, phpIniMinAPI, phpIniAbility(app, true)))
		return err
	}
	if jsonFlag {
		output.PrintJSON(job)
		return nil
	}
	output.Success("%s", strings.Join(shown, ", "))
	// What the server raised so that an upload size takes effect.
	if result, ok := job.Result.(map[string]interface{}); ok {
		if raised, ok := result["raised"].(map[string]interface{}); ok && len(raised) > 0 {
			var keys []string
			for k := range raised {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				output.Info("%s was raised to %v as well: below it, the value would not take effect", k, raised[k])
			}
		}
	}
	return nil
}

func phpIniUnset(app string, args []string) error {
	names, err := phpIniNames(args)
	if err != nil {
		output.Error("%s", err)
		return err
	}
	client, err := mustClient()
	if err != nil {
		return err
	}
	if app == "" {
		output.Info("Taking %s back for the server (every PHP-FPM restarts)...", strings.Join(names, ", "))
	} else {
		output.Info("Taking %s back for '%s' (the PHP-FPM of its PHP version restarts)...", strings.Join(names, ", "), app)
	}
	if err := client.DoAsyncAndWait("DELETE", phpIniPath(app), map[string]interface{}{"keys": names}); err != nil {
		output.Error("Failed: %s", featureErrorHint(err, phpIniMinAPI, phpIniAbility(app, true)))
		return err
	}
	if app == "" {
		output.Success("%s: PHP's own default again", strings.Join(names, ", "))
	} else {
		output.Success("%s: '%s' follows the server again", strings.Join(names, ", "), app)
	}
	return nil
}

var phpIniCmd = &cobra.Command{
	Use:   "ini",
	Short: "The server's PHP settings (php.ini): limits, timeouts, OPcache",
	Long: `Read and change the PHP settings of the server (Cipi 5.35.0+, cipi/api
1.63.0+): memory and upload limits, timeouts, error display, sessions,
OPcache. A value is written for every PHP installed, FPM and CLI — web
requests, queue workers, artisan and cron alike. An app with a value of its
own keeps it ('cipi-cli apps ini').

Only the settings 'php ini keys' lists can be written. Several in one command
are one restart of PHP-FPM, and every pair is checked before any is written.
Resetting everything at once is the server's: sudo cipi ini reset

  cipi-cli php ini                                   every setting, and where it comes from
  cipi-cli php ini keys                              what can be set, and what cannot
  cipi-cli php ini set upload_max_filesize=64M max_input_vars=5000
  cipi-cli php ini unset upload_max_filesize         PHP's own default again`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error { return phpIniList("") },
}

var phpIniListCmd = &cobra.Command{
	Use:   "list",
	Short: "Every setting, its value and where it comes from",
	Args:  cobra.NoArgs,
	RunE:  func(cmd *cobra.Command, args []string) error { return phpIniList("") },
}

var phpIniKeysCmd = &cobra.Command{
	Use:   "keys",
	Short: "What can be set, and what cannot with why",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result struct {
			Data struct {
				Settable []struct {
					Key         string `json:"key"`
					Type        string `json:"type"`
					Description string `json:"description"`
				} `json:"settable"`
				Denied []struct {
					Key    string `json:"key"`
					Reason string `json:"reason"`
				} `json:"denied"`
			} `json:"data"`
		}
		if err := client.Get("/api/php/ini/keys", &result); err != nil {
			output.Error("Failed to read the PHP settings that can be set: %s", featureErrorHint(err, phpIniMinAPI, "php-view"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result)
			return nil
		}
		output.Header("PHP settings that can be set")
		t := output.NewTable("SETTING", "TYPE", "WHAT IT IS")
		for _, s := range result.Data.Settable {
			t.Row(s.Key, s.Type, s.Description)
		}
		t.Flush()
		fmt.Println()
		output.Header("Not settable (managed by Cipi, or unsafe to expose)")
		d := output.NewTable("SETTING", "WHY")
		for _, s := range result.Data.Denied {
			d.Row(s.Key, s.Reason)
		}
		d.Flush()
		fmt.Println()
		return nil
	},
}

var phpIniSetCmd = &cobra.Command{
	Use:   "set <key>=<value> [<key>=<value>…]",
	Short: "Set PHP settings for the server (every PHP-FPM restarts)",
	Example: `  cipi-cli php ini set upload_max_filesize=64M
  cipi-cli php ini set memory_limit=512M max_execution_time=120 display_errors=Off`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error { return phpIniSet("", args) },
}

var phpIniUnsetCmd = &cobra.Command{
	Use:   "unset <key> [<key>…]",
	Short: "Take server-wide PHP settings back: PHP's own default again",
	Args:  cobra.MinimumNArgs(1),
	RunE:  func(cmd *cobra.Command, args []string) error { return phpIniUnset("", args) },
}

var appsIniCmd = &cobra.Command{
	Use:   "ini",
	Short: "An app's PHP settings (php.ini), in its PHP-FPM pool",
	Long: `Read and change the PHP settings of one app (Cipi 5.35.0+, cipi/api
1.63.0+). An app follows the server's values ('cipi-cli php ini') unless it
has one of its own, written in its PHP-FPM pool: web requests only — queue
workers, artisan and cron run on PHP's CLI, with the server's values.

Only the settings 'cipi-cli php ini keys' lists can be written. Several in
one command are one restart of the PHP-FPM of the app's PHP version.

  cipi-cli apps ini list myapp                       every setting, with the server's value
  cipi-cli apps ini set myapp upload_max_filesize=64M memory_limit=512M
  cipi-cli apps ini unset myapp memory_limit         it follows the server again`,
}

var appsIniListCmd = &cobra.Command{
	Use:   "list <app>",
	Short: "Every setting of the app, its value and where it comes from",
	Args:  cobra.ExactArgs(1),
	RunE:  func(cmd *cobra.Command, args []string) error { return phpIniList(args[0]) },
}

var appsIniSetCmd = &cobra.Command{
	Use:   "set <app> <key>=<value> [<key>=<value>…]",
	Short: "Set PHP settings for an app (restarts its PHP-FPM)",
	Args:  cobra.MinimumNArgs(2),
	RunE:  func(cmd *cobra.Command, args []string) error { return phpIniSet(args[0], args[1:]) },
}

var appsIniUnsetCmd = &cobra.Command{
	Use:   "unset <app> <key> [<key>…]",
	Short: "Take an app's own PHP settings back: it follows the server again",
	Args:  cobra.MinimumNArgs(2),
	RunE:  func(cmd *cobra.Command, args []string) error { return phpIniUnset(args[0], args[1:]) },
}

func init() {
	phpIniCmd.AddCommand(phpIniListCmd, phpIniKeysCmd, phpIniSetCmd, phpIniUnsetCmd)
	phpCmd.AddCommand(phpIniCmd)
	appsIniCmd.AddCommand(appsIniListCmd, appsIniSetCmd, appsIniUnsetCmd)
	appsCmd.AddCommand(appsIniCmd)
}
