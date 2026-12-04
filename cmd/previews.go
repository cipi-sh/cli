package cmd

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/cipi-sh/cli/internal/api"
	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

var previewsCmd = &cobra.Command{
	Use:     "previews [app]",
	Aliases: []string{"preview"},
	Short:   "Previews of a branch: an app of its own, removed with the branch",
	Long: `A preview is a branch of an app's repository on an address of its own —
<app>-<branch>-<random>.<the server's domain> — with its own database and
HTTPS. It is made like the app it comes from, deploys at every push to the
branch and is removed when the branch is deleted from the repository.

A preview is an app: deploy it, read its logs or edit its .env by its name.
Its environment is "preview", so cipi-preview.yml is read before cipi.yml.

  cipi-cli previews                              every preview on the server
  cipi-cli previews myapp                        those of one app
  cipi-cli previews create myapp feature/x       create one
  cipi-cli previews keep myappfeaturex7asfy      keep it when its branch is deleted
  cipi-cli previews delete myappfeaturex7asfy    delete it

Needs a server domain (cipi-cli server domain), Cipi 5.24.0+ and cipi/api
1.53+. For Laravel, WordPress, Symfony, Node, Laravel Rust and Laravel Go apps.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		path := "/api/previews"
		if len(args) == 1 {
			path = appAPIPath(args[0], "/previews")
		}
		var result struct {
			Data previewList `json:"data"`
		}
		if err := client.Get(path, &result); err != nil {
			output.Error("Failed to list previews: %s", featureErrorHint(err, serverDomainMinAPI, "apps-view"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		output.Header("Previews")
		if len(result.Data.Previews) == 0 {
			if result.Data.ServerDomain == nil || *result.Data.ServerDomain == "" {
				output.Warn("This server has no domain of its own yet: previews live under one (cipi-cli server domain set '*.example.com')")
			} else {
				output.Dim.Println("  None. Create one with: cipi-cli previews create <app> <branch>")
			}
			fmt.Println()
			return nil
		}
		t := output.NewTable("PREVIEW", "APP", "BRANCH", "URL", "DATABASE", "DEPLOYS")
		for _, p := range result.Data.Previews {
			db := "-"
			if p.Database != nil && *p.Database != "" {
				db = *p.Database
			}
			t.Row(p.Name, p.App, p.Branch, p.URL, db, previewDeploys(p))
		}
		t.Flush()
		fmt.Println()
		return nil
	},
}

var previewsCreateCmd = &cobra.Command{
	Use:   "create <app> <branch>",
	Short: "Create the preview of a branch",
	Long: `Create the preview of a branch of an app: an app like it — type, PHP, build,
the .env without the app's own keys — on <app>-<branch>-<random>.<domain>,
with a database and a certificate of its own, deployed at once.

  cipi-cli previews create myapp feature/new-cart
  cipi-cli previews create myapp feature/new-cart --db copy    with a copy of the app's database
  cipi-cli previews create myapp feature/new-cart --keep       not removed when the branch is deleted

--db is empty (default: a new, empty database), copy or none (not for a
Laravel app). Runs as a job that ends with the first deploy.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		db, _ := cmd.Flags().GetString("db")
		keep, _ := cmd.Flags().GetBool("keep")
		noDeploy, _ := cmd.Flags().GetBool("no-deploy")
		noSSL, _ := cmd.Flags().GetBool("no-ssl")

		db = strings.ToLower(strings.TrimSpace(db))
		if !isPreviewDB(db) {
			err := fmt.Errorf("--db is one of: empty, copy, none")
			output.Error("%s", err)
			return err
		}

		client, err := mustClient()
		if err != nil {
			return err
		}
		body := map[string]interface{}{"branch": args[1]}
		if db != "" {
			body["db"] = db
		}
		if keep {
			body["keep"] = true
		}
		if noDeploy {
			body["deploy"] = false
		}
		if noSSL {
			body["ssl"] = false
		}

		output.Info("Creating the preview of '%s' for '%s'...", args[1], args[0])
		job, err := client.DoAsyncAndWaitResultFor("POST", appAPIPath(args[0], "/previews"), body, api.DeployJobWait)
		if err != nil {
			output.Error("Failed to create the preview: %s", featureErrorHint(err, serverDomainMinAPI, "apps-create"))
			return err
		}
		result, _ := jobResultMap(job)
		if jsonFlag {
			output.PrintJSON(map[string]interface{}{"data": result})
			return nil
		}
		output.Success("Preview of '%s' created", args[1])
		if result != nil {
			if v, ok := result["preview"]; ok && v != nil {
				output.KeyValue(nil, "Preview", formatFieldValue(v))
			}
			if v, ok := result["url"]; ok && v != nil {
				output.KeyValue(nil, "URL", formatFieldValue(v))
			}
		}
		fmt.Println()
		return nil
	},
}

var previewsKeepCmd = &cobra.Command{
	Use:   "keep <preview> [on|off]",
	Short: "Keep a preview when its branch is deleted (or not)",
	Long: `Keep a preview when its branch is deleted from the repository, or let it go
with the branch again.

  cipi-cli previews keep myappfeaturex7asfy        keep it
  cipi-cli previews keep myappfeaturex7asfy off    removed with its branch`,
	Args: cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		keep := true
		if len(args) == 2 {
			v, err := onOff(args[1])
			if err != nil {
				output.Error("%s", err)
				return err
			}
			keep = v
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result struct {
			Data preview `json:"data"`
		}
		path := "/api/previews/" + url.PathEscape(args[0]) + "/keep"
		if err := client.Put(path, map[string]interface{}{"keep": keep}, &result); err != nil {
			output.Error("Failed to update the preview: %s", featureErrorHint(err, serverDomainMinAPI, "apps-edit"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		if keep {
			output.Success("'%s' stays when its branch is deleted", args[0])
		} else {
			output.Success("'%s' is removed when its branch is deleted", args[0])
		}
		fmt.Println()
		return nil
	},
}

var previewsDeleteCmd = &cobra.Command{
	Use:   "delete <preview>",
	Short: "Delete a preview: its address, certificate, database and files",
	Long: `Delete a preview. Only what is a preview: an app is deleted with
"cipi-cli apps delete".

Prompts for confirmation unless -y / --yes is passed.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		yes, _ := cmd.Flags().GetBool("yes")
		if !yes && !output.Confirm(fmt.Sprintf("Delete the preview '%s' with its database and files?", args[0])) {
			output.Warn("Aborted")
			return nil
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		output.Info("Deleting the preview '%s'...", args[0])
		if err := client.DoAsyncAndWait("DELETE", "/api/previews/"+url.PathEscape(args[0]), nil); err != nil {
			output.Error("Failed to delete the preview: %s", featureErrorHint(err, serverDomainMinAPI, "apps-delete"))
			return err
		}
		output.Success("Preview '%s' deleted", args[0])
		fmt.Println()
		return nil
	},
}

func init() {
	previewsCreateCmd.Flags().String("db", "", "The preview's database: empty (default), copy or none")
	previewsCreateCmd.Flags().Bool("keep", false, "Not removed when the branch is deleted")
	previewsCreateCmd.Flags().Bool("no-deploy", false, "Do not deploy at once")
	previewsCreateCmd.Flags().Bool("no-ssl", false, "No certificate now")
	previewsDeleteCmd.Flags().BoolP("yes", "y", false, "Skip confirmation")

	previewsCmd.AddCommand(previewsCreateCmd, previewsKeepCmd, previewsDeleteCmd)
	rootCmd.AddCommand(previewsCmd)
}
