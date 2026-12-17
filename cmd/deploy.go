package cmd

import (
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/api"
	"github.com/spf13/cobra"
)

var deployCmd = &cobra.Command{
	Use:   "deploy <app>",
	Short: "Deploy an application",
	Long: `Trigger a deployment for an application (pull + release).

Waits for the async job to finish before returning.

  cipi-cli deploy myapp
  cipi-cli prod deploy myapp

-v, -vv, -vvv run the Deployer with that verbosity (Cipi 5.34.0+, cipi/api
1.62+; an older server ignores it): -vvv shows every command it runs on the
server, which is how to find the one a deploy waits on. What the deploy
printed is shown when it ends; while it runs, from another terminal:
cipi-cli deploy status myapp --tail 60

  cipi-cli deploy myapp -vvv

Subcommands:
  cipi-cli deploy rollback myapp   previous release
  cipi-cli deploy unlock myapp     clear a stuck lock, resume a paused commit
  cipi-cli deploy status myapp     is a deploy running now (whoever started it)
  cipi-cli deploy history myapp    past deploys with their duration
  cipi-cli deploy last             the last deploy of every app
  cipi-cli deploy config show myapp
  cipi-cli deploy audit myapp

` + multiServerTip,
	Example: `  cipi-cli deploy myapp
  cipi-cli prod deploy myapp
  cipi-cli deploy myapp -vvv
  cipi-cli deploy rollback myapp
  cipi-cli deploy unlock myapp
  cipi-cli deploy status myapp --tail 40
  cipi-cli deploy history myapp
  cipi-cli deploy last`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		body, err := deployVerboseBody(cmd)
		if err != nil {
			output.Error("%s", err)
			return err
		}

		client, err := api.NewClient()
		if err != nil {
			output.Error("%s", err)
			return err
		}

		output.Info("Deploying '%s'...", args[0])
		// A deploy is the one job that is long by nature: the API gives it two hours.
		job, err := client.DoAsyncAndWaitResultFor("POST", fmt.Sprintf("/api/apps/%s/deploy", args[0]), body, api.DeployJobWait)
		printVerboseDeploy(body, job)
		if err != nil {
			output.Error("Deploy failed: %s", err)
			return err
		}

		output.Success("App '%s' deployed successfully", args[0])
		fmt.Println()
		return nil
	},
}

var deployRollbackCmd = &cobra.Command{
	Use:   "rollback <app>",
	Short: "Rollback to the previous release",
	Long: `Roll back an application to the previous release.

Prompts for confirmation unless -y / --yes is passed.

-v, -vv, -vvv run the Deployer with that verbosity, as for a deploy (Cipi
5.34.0+, cipi/api 1.62+).

  cipi-cli deploy rollback myapp
  cipi-cli deploy rollback myapp -y
  cipi-cli deploy rollback myapp -y -vv`,
	Example: `  cipi-cli deploy rollback myapp
  cipi-cli prod deploy rollback myapp -y`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		body, err := deployVerboseBody(cmd)
		if err != nil {
			output.Error("%s", err)
			return err
		}

		yes, _ := cmd.Flags().GetBool("yes")
		if !yes {
			if !output.Confirm(fmt.Sprintf("Rollback app '%s' to previous release?", args[0])) {
				output.Warn("Aborted")
				return nil
			}
		}

		client, err := api.NewClient()
		if err != nil {
			output.Error("%s", err)
			return err
		}

		output.Info("Rolling back '%s'...", args[0])
		job, err := client.DoAsyncAndWaitResult("POST", fmt.Sprintf("/api/apps/%s/deploy/rollback", args[0]), body)
		printVerboseDeploy(body, job)
		if err != nil {
			output.Error("Rollback failed: %s", err)
			return err
		}

		output.Success("App '%s' rolled back successfully", args[0])
		fmt.Println()
		return nil
	},
}

var deployUnlockCmd = &cobra.Command{
	Use:   "unlock <app>",
	Short: "Unlock a stuck deployment, resume automatic deploys",
	Long: `Clear a stuck deploy lock so a new deployment can run.

Use when a previous deploy crashed or was interrupted and left the
application locked.

With Cipi 5.13.0+ it also resumes the automatic deploys of a commit whose
deploy failed ("Paused" in deploy status): the webhook does not deploy that
commit again by itself — the next push does, and so does a deploy that
succeeds, or this command.

  cipi-cli deploy unlock myapp
  cipi-cli prod deploy unlock myapp`,
	Example: `  cipi-cli deploy unlock myapp
  cipi-cli staging deploy unlock myapp`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := api.NewClient()
		if err != nil {
			output.Error("%s", err)
			return err
		}

		output.Info("Unlocking deploy for '%s'...", args[0])
		job, err := client.DoAsyncAndWaitResult("POST", fmt.Sprintf("/api/apps/%s/deploy/unlock", args[0]), nil)
		if err != nil {
			output.Error("Unlock failed: %s", err)
			return err
		}

		// cipi/api 1.43+: unlocked, resumed, resumed_commit.
		var result map[string]interface{}
		if job != nil {
			result, _ = job.Result.(map[string]interface{})
		}
		if resumed, _ := result["resumed"].(bool); resumed {
			if c, _ := result["resumed_commit"].(string); c != "" {
				if len(c) > 12 {
					c = c[:12]
				}
				output.Success("Automatic deploys resumed for '%s' — commit %s deploys again on the next push or webhook", args[0], c)
			} else {
				output.Success("Automatic deploys resumed for '%s'", args[0])
			}
		} else {
			output.Success("Deploy unlocked for '%s'", args[0])
		}
		fmt.Println()
		return nil
	},
}

// deployVerboseBody is the body of a deploy or a rollback: none, or the
// Deployer's verbosity asked with -v, -vv, -vvv (--verbose=1 to 3).
// No verbosity sends no body at all, as before.
func deployVerboseBody(cmd *cobra.Command) (interface{}, error) {
	verbose, _ := cmd.Flags().GetCount("verbose")
	body, err := api.DeployBody(verbose)
	if err != nil || body == nil {
		return nil, err
	}
	return body, nil
}

// printVerboseDeploy prints what a deploy asked with -v printed on the
// server, whether it ended well or not: that output is what was asked for.
func printVerboseDeploy(body interface{}, job *api.JobStatus) {
	if body == nil || job == nil || jsonFlag || strings.TrimSpace(job.Output) == "" {
		return
	}
	fmt.Println()
	printCLIOutput(job.Output)
	fmt.Println()
}

const deployVerboseUsage = "The Deployer's verbosity: -v, -vv, -vvv (Cipi 5.34.0+)"

func init() {
	deployCmd.Flags().CountP("verbose", "v", deployVerboseUsage)
	deployRollbackCmd.Flags().CountP("verbose", "v", deployVerboseUsage)
	deployRollbackCmd.Flags().BoolP("yes", "y", false, "Skip confirmation")

	deployCmd.AddCommand(deployRollbackCmd, deployUnlockCmd)
	rootCmd.AddCommand(deployCmd)
}
