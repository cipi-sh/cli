package cmd

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

// The cookies of its own that keep a request out of an app's page cache
// (Cipi 5.35.0, cipi/api 1.63.0): a currency or a language chosen through a
// cookie makes another page, and Cipi cannot know every plugin's.

// cacheCookiesMax is the server's own limit.
const cacheCookiesMax = 20

// A name is letters, digits, _ and -, with a * at its end for every name that
// starts so.
var cacheCookieName = regexp.MustCompile(`^[A-Za-z0-9_-]{1,64}\*?$`)

// cacheCookieNames reads names split on commas and spaces, once each, in the
// order given.
func cacheCookieNames(args []string) ([]string, error) {
	seen := map[string]bool{}
	out := []string{}
	for _, a := range args {
		for _, n := range strings.FieldsFunc(a, func(r rune) bool { return r == ',' || r == ' ' }) {
			if n == "*" {
				return nil, fmt.Errorf("* is every cookie: name the one that changes the page (wmc_current_currency, 'pll_*')")
			}
			if !cacheCookieName.MatchString(n) {
				return nil, fmt.Errorf("%q is not the name of a cookie: letters, digits, _ and -, with a * at its end for every name that starts so (wmc_current_currency, 'pll_*'), 64 characters at most", n)
			}
			if !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	if len(out) > cacheCookiesMax {
		return nil, fmt.Errorf("too many cookies: %d at most — one with a * covers a family ('pll_*')", cacheCookiesMax)
	}
	return out, nil
}

var cacheCookiesCmd = &cobra.Command{
	Use:   "cookies <app> [add|remove|set <name>...]",
	Short: "The cookies of its own that keep a request out of an app's cache",
	Long: `The cookies of its own that keep a request out of an app's page cache
(Cipi 5.35.0+, cipi/api 1.63.0+), on top of the ones Cipi knows for every app:
a login or a session of WordPress, WooCommerce, PHP and Laravel.

For a cookie that changes the page: a currency or a language chosen through
one. Without it, the page made for one visitor's currency is kept and given to
the others. A visitor who sends one of these reaches PHP, and what PHP answers
is not kept; the others keep the cached page. Cipi's own rules always stay.

  wmc_current_currency   the cookie of that name
  'pll_*'                every cookie whose name starts so (quote it)

With the cache off the list is kept for when it is turned on.

  cipi-cli cache cookies blog                            the list
  cipi-cli cache cookies blog add wmc_current_currency   one more
  cipi-cli cache cookies blog remove wmc_current_currency
  cipi-cli cache cookies blog remove --all               none of its own
  cipi-cli cache cookies blog set 'pll_*,currency'       exactly these`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		app := args[0]
		action := "list"
		if len(args) > 1 {
			action = args[1]
		}
		all, _ := cmd.Flags().GetBool("all")
		var given []string
		if len(args) > 2 {
			names, err := cacheCookieNames(args[2:])
			if err != nil {
				output.Error("%s", err)
				return err
			}
			given = names
		}
		switch action {
		case "list", "add", "set":
		case "remove", "rm":
			action = "remove"
		default:
			err := fmt.Errorf("unknown action %q: add, remove or set — or nothing for the list", action)
			output.Error("%s", err)
			return err
		}
		if (action == "add" || (action == "remove" && !all)) && len(given) == 0 {
			err := fmt.Errorf("which cookie? cipi-cli cache cookies %s %s wmc_current_currency", app, action)
			output.Error("%s", err)
			return err
		}

		client, err := mustClient()
		if err != nil {
			return err
		}
		var current pageCacheResponse
		if action != "set" {
			if err := client.Get(cachePath(app, ""), &current); err != nil {
				return cacheFail("Failed to read the page cache", err, "nginx-view")
			}
		}
		if action == "list" {
			if jsonFlag {
				output.PrintJSON(current)
				return nil
			}
			output.Header("Cookies that skip the cache — " + app)
			if len(current.Data.Cookies) == 0 {
				output.Info("None of its own — the cookies of a login or a session always skip it (cipi-cli cache --help)")
				output.Info("cipi-cli cache cookies %s add wmc_current_currency", app)
			} else {
				for _, c := range current.Data.Cookies {
					fmt.Println("  " + c)
				}
				if !current.Data.Enabled {
					output.Info("The cache is off: they apply when it is turned on")
				}
			}
			fmt.Println()
			return nil
		}

		next := given
		switch action {
		case "add":
			next = cacheExcludeAdd(current.Data.Cookies, given)
			if len(next) > cacheCookiesMax {
				err := fmt.Errorf("too many cookies: %d at most — one with a * covers a family ('pll_*')", cacheCookiesMax)
				output.Error("%s", err)
				return err
			}
		case "remove":
			if all {
				next = []string{}
			} else {
				var missing []string
				next, missing = cacheExcludeRemove(current.Data.Cookies, given)
				if len(missing) > 0 {
					output.Warn("Not in the list of %s: %s", app, strings.Join(missing, "  "))
				}
				if len(next) == len(current.Data.Cookies) {
					fmt.Println()
					return nil
				}
			}
		}
		if next == nil {
			next = []string{}
		}
		var result pageCacheResponse
		if err := client.Put(cachePath(app, "/cookies"), map[string]interface{}{"cookies": next}, &result); err != nil {
			output.Error("Failed to set the cookies: %s", featureErrorHint(err, phpIniMinAPI, "nginx-manage"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result)
			return nil
		}
		if len(result.Data.Cookies) == 0 {
			output.Success("%s names no cookie of its own: Cipi's own rules stay", app)
		} else {
			output.Success("A request with one of these skips the cache of %s: %s", app, strings.Join(result.Data.Cookies, "  "))
			if !result.Data.Enabled {
				output.Info("The cache is off: they apply when it is turned on (cipi-cli cache on %s)", app)
			}
		}
		fmt.Println()
		return nil
	},
}

func init() {
	cacheCookiesCmd.Flags().Bool("all", false, "With remove: every cookie of its own")
	cacheCmd.AddCommand(cacheCookiesCmd)
}
