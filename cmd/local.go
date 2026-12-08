package cmd

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/config"
	"github.com/cipi-sh/cli/pkg/local"
	"github.com/spf13/cobra"
)

// The local environment of Cipi Desktop: .test sites, PHP, databases and mail
// on this Mac, run by cipid. These commands talk to cipid over its socket.

var localCmd = &cobra.Command{
	Use:   "local",
	Short: "The local environment of Cipi Desktop: .test sites, PHP, databases",
	Long: `Develop on this Mac with the stack of your Cipi servers: every project is
served on https://<name>.test with the PHP version its cipi.yml asks for,
next to MariaDB, MySQL, PostgreSQL, Valkey and a mail catcher.

The environment is run by cipid, the daemon of Cipi Desktop. "local" is a
reserved word: no server profile can be called that.`,
	Example: `  cipi-cli local status
  cipi-cli local link            # the current folder on https://<folder>.test
  cipi-cli local park ~/Code     # every folder in ~/Code gets its .test
  cipi-cli local php 8.5         # pin this site to PHP 8.5
  cipi-cli local db create shop --engine pgsql
  cipi-cli local bind prod shop  # this site deploys to "shop" on "prod"`,
}

func localClient() *local.Client { return local.NewClient() }

func cwd() string {
	dir, err := os.Getwd()
	if err != nil {
		return "."
	}
	return dir
}

func localFail(err error) error {
	output.Error("%s", err)
	return err
}

func checkMark(ok bool, detail string) string {
	mark := "✓"
	if !ok {
		mark = "✗"
	}
	if detail != "" {
		return mark + " " + detail
	}
	return mark
}

var localStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "DNS, certificates, proxy, PHP and services of the local environment",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		s, err := localClient().Status()
		if err != nil {
			return localFail(err)
		}
		if jsonFlag {
			output.PrintJSON(s)
			return nil
		}
		output.Header("Local environment")
		output.KeyValue(nil, "cipid", s.Version)
		output.KeyValue(nil, "Domains", "*."+s.TLD+"  "+checkMark(s.DNS.OK, s.DNS.Detail))
		output.KeyValue(nil, "HTTPS", checkMark(s.CA.OK, s.CA.Detail))
		output.KeyValue(nil, "Proxy", checkMark(s.Proxy.OK, s.Proxy.Detail))
		output.KeyValue(nil, "Data volume", checkMark(s.DataVolume.OK, s.DataVolume.Detail))
		output.KeyValue(nil, "PHP", s.PHP.Default+" (default) · installed "+strings.Join(s.PHP.Installed, ", "))
		output.KeyValue(nil, "Sites", fmt.Sprintf("%d", s.Sites))
		if len(s.Services) > 0 {
			fmt.Println()
			printServices(s.Services)
		}
		fmt.Println()
		return nil
	},
}

func printServices(services []local.Service) {
	t := output.NewTable("SERVICE", "VERSION", "STATE", "PORT", "MATCHES")
	for _, svc := range services {
		state := "stopped"
		if svc.Running {
			state = "running"
		}
		t.Row(svc.Name, svc.Version, state, fmt.Sprintf("%d", svc.Port), svc.Matches)
	}
	t.Flush()
}

var localSitesCmd = &cobra.Command{
	Use:     "sites",
	Aliases: []string{"ls", "list"},
	Short:   "Sites served on .test",
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		sites, err := localClient().Sites()
		if err != nil {
			return localFail(err)
		}
		if jsonFlag {
			output.PrintJSON(sites)
			return nil
		}
		if len(sites) == 0 {
			output.Info("No sites yet: 'cipi-cli local link' in a project, or 'cipi-cli local park ~/Code'.")
			return nil
		}
		t := output.NewTable("SITE", "URL", "KIND", "PHP", "FROM", "CIPI", "PATH")
		for _, s := range sites {
			scheme := "http://"
			if s.Secure {
				scheme = "https://"
			}
			bound := ""
			if s.Cipi != nil {
				bound = s.Cipi.Profile + "/" + s.Cipi.App
			}
			t.Row(s.Name, scheme+s.Domain, s.Kind, s.PHP, s.PHPFrom, bound, s.Path)
		}
		t.Flush()
		return nil
	},
}

var localLinkCmd = &cobra.Command{
	Use:   "link [name]",
	Short: "Serve the current folder on https://<name>.test",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		req := local.LinkRequest{Path: cwd()}
		if len(args) == 1 {
			req.Name = args[0]
		}
		site, err := localClient().Link(req)
		if err != nil {
			return localFail(err)
		}
		if jsonFlag {
			output.PrintJSON(site)
			return nil
		}
		output.Success("https://%s → %s (PHP %s, from %s)", site.Domain, site.Path, site.PHP, site.PHPFrom)
		return nil
	},
}

var localUnlinkCmd = &cobra.Command{
	Use:   "unlink [name]",
	Short: "Stop serving a site (the current folder's when no name is given)",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := localClient()
		site, err := siteFromArgs(c, args)
		if err != nil {
			return localFail(err)
		}
		if err := c.Unlink(site.Name); err != nil {
			return localFail(err)
		}
		output.Success("%s is no longer served — files and databases are untouched", site.Domain)
		return nil
	},
}

func siteFromArgs(c *local.Client, args []string) (*local.Site, error) {
	if len(args) > 0 {
		return c.Site(args[0], "")
	}
	return c.Site("", cwd())
}

var localParkCmd = &cobra.Command{
	Use:   "park [dir]",
	Short: "Serve every folder inside a directory on <folder>.test",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := cwd()
		if len(args) == 1 {
			dir = args[0]
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			return localFail(err)
		}
		if err := localClient().Park(abs); err != nil {
			return localFail(err)
		}
		output.Success("Every folder in %s is served on <folder>.test", abs)
		return nil
	},
}

var localForgetCmd = &cobra.Command{
	Use:   "forget [dir]",
	Short: "Stop serving the folders of a parked directory",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		dir := cwd()
		if len(args) == 1 {
			dir = args[0]
		}
		abs, err := filepath.Abs(dir)
		if err != nil {
			return localFail(err)
		}
		if err := localClient().Forget(abs); err != nil {
			return localFail(err)
		}
		output.Success("%s is no longer parked", abs)
		return nil
	},
}

var localPHPCmd = &cobra.Command{
	Use:   "php [version]",
	Short: "Show the site's PHP, or pin it to a version (\"auto\" follows cipi.yml again)",
	Long: `Without a version: the PHP versions of the environment and where this
site's version comes from — cipi.yml (app.php), .php-version, a pin, or the
default. With a version: pin the current site to it. "auto" removes the pin.`,
	Example: `  cipi-cli local php
  cipi-cli local php 8.5
  cipi-cli local php auto`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c := localClient()
		if len(args) == 0 {
			state, err := c.PHP()
			if err != nil {
				return localFail(err)
			}
			site, siteErr := c.Site("", cwd())
			if jsonFlag {
				out := map[string]interface{}{"php": state}
				if siteErr == nil {
					out["site"] = site
				}
				output.PrintJSON(out)
				return nil
			}
			output.Header("PHP")
			output.KeyValue(nil, "Default", state.Default)
			output.KeyValue(nil, "Installed", strings.Join(state.Installed, ", "))
			if siteErr == nil {
				output.KeyValue(nil, site.Name, site.PHP+" (from "+site.PHPFrom+")")
			}
			fmt.Println()
			return nil
		}
		site, err := c.Site("", cwd())
		if err != nil {
			return localFail(err)
		}
		version := args[0]
		updated, err := c.UpdateSite(site.Name, local.SiteUpdate{PHP: &version})
		if err != nil {
			return localFail(err)
		}
		output.Success("%s runs PHP %s (from %s)", updated.Domain, updated.PHP, updated.PHPFrom)
		return nil
	},
}

var localUseCmd = &cobra.Command{
	Use:   "use <version>",
	Short: "Set the default PHP of the environment (installs it if needed)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		state, err := localClient().UsePHP(args[0])
		if err != nil {
			return localFail(err)
		}
		output.Success("Default PHP: %s", state.Default)
		return nil
	},
}

var localServicesCmd = &cobra.Command{
	Use:   "services",
	Short: "Databases, Valkey, Meilisearch and the mail catcher",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		services, err := localClient().Services()
		if err != nil {
			return localFail(err)
		}
		if jsonFlag {
			output.PrintJSON(services)
			return nil
		}
		printServices(services)
		return nil
	},
}

func serviceActionCmd(action, short string) *cobra.Command {
	return &cobra.Command{
		Use:   action + " <service>",
		Short: short,
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			svc, err := localClient().ServiceAction(args[0], action)
			if err != nil {
				return localFail(err)
			}
			if jsonFlag {
				output.PrintJSON(svc)
				return nil
			}
			state := "stopped"
			if svc.Running {
				state = fmt.Sprintf("running on 127.0.0.1:%d", svc.Port)
			}
			output.Success("%s %s: %s", svc.Name, svc.Version, state)
			return nil
		},
	}
}

var localDBCmd = &cobra.Command{
	Use:   "db",
	Short: "Local databases",
}

var localDBCreateCmd = &cobra.Command{
	Use:   "create <name>",
	Short: "Create a database and its user on the local engine",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		engine, _ := cmd.Flags().GetString("engine")
		db, err := localClient().CreateDatabase(engine, args[0])
		if err != nil {
			return localFail(err)
		}
		if jsonFlag {
			output.PrintJSON(db)
			return nil
		}
		output.Success("Database %s on %s", db.Name, db.Engine)
		output.KeyValue(nil, "DB_HOST", db.Host)
		output.KeyValue(nil, "DB_PORT", fmt.Sprintf("%d", db.Port))
		output.KeyValue(nil, "DB_DATABASE", db.Name)
		output.KeyValue(nil, "DB_USERNAME", db.User)
		output.KeyValue(nil, "DB_PASSWORD", db.Password)
		return nil
	},
}

var localOpenCmd = &cobra.Command{
	Use:   "open [name]",
	Short: "Open the site in the browser",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		site, err := siteFromArgs(localClient(), args)
		if err != nil {
			return localFail(err)
		}
		scheme := "http://"
		if site.Secure {
			scheme = "https://"
		}
		if runtime.GOOS != "darwin" {
			fmt.Println(scheme + site.Domain)
			return nil
		}
		return exec.Command("open", scheme+site.Domain).Run()
	},
}

var localBindCmd = &cobra.Command{
	Use:   "bind <profile> <app>",
	Short: "Tie the current site to an app on a Cipi server",
	Long: `Tie the current site to an app on a server profile: Cipi Desktop then
shows what is deployed there next to the local branch, and deploys it from
the menu bar.`,
	Example: `  cipi-cli local bind prod shop`,
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if !config.ProfileExists(args[0]) {
			err := fmt.Errorf("server profile %q not found — run 'cipi-cli profiles'", args[0])
			return localFail(err)
		}
		c := localClient()
		site, err := c.Site("", cwd())
		if err != nil {
			return localFail(err)
		}
		updated, err := c.UpdateSite(site.Name, local.SiteUpdate{Cipi: &local.Binding{Profile: args[0], App: args[1]}})
		if err != nil {
			return localFail(err)
		}
		output.Success("%s deploys to %s on %s", updated.Domain, args[1], args[0])
		return nil
	},
}

func init() {
	localDBCreateCmd.Flags().String("engine", "mariadb", "mariadb, mysql or pgsql")
	localDBCmd.AddCommand(localDBCreateCmd)
	localCmd.AddCommand(
		localStatusCmd, localSitesCmd, localLinkCmd, localUnlinkCmd,
		localParkCmd, localForgetCmd, localPHPCmd, localUseCmd,
		localServicesCmd,
		serviceActionCmd("start", "Start a service"),
		serviceActionCmd("stop", "Stop a service"),
		serviceActionCmd("restart", "Restart a service"),
		localDBCmd, localOpenCmd, localBindCmd,
	)
	rootCmd.AddCommand(localCmd)
}
