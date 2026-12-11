package cmd

import (
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/api"
	"github.com/spf13/cobra"
)

// RDS, ElastiCache and SQS for an app (cipi/api 1.60.0, Cipi 5.32.0): the
// app's database on RDS, its cache on ElastiCache for Valkey, its jobs on SQS.
// Nothing here deletes a database, a cache, queues or an instance: that is
// the server's shell (sudo cipi aws database|cache|queues <app> destroy,
// sudo cipi aws instances destroy).

var awsDatabaseCmd = &cobra.Command{
	Use:   "database <app> on|off",
	Short: "The app's database on RDS: copied there, or back to the server",
	Long: `on: the app's database copied to RDS and the app pointed at it. The server's
shared instance (a database, a user and a password of the app's own), or one of
its own with --dedicated; created on first use, 5 to 15 minutes, and it costs by
the hour. The engine and version are the server's (MariaDB, MySQL, PostgreSQL),
so the copy is a dump and a restore; Laravel is in maintenance meanwhile.
WordPress and Symfony have no maintenance mode: copying them needs --force.
--no-copy switches without copying; a later move refuses to copy over what RDS
already holds without --replace.

off --yes: back to the database on the server, as it was when the app moved.
What the app wrote on RDS since then stays there.

  cipi-cli aws database shop on
  cipi-cli aws database big on --dedicated --class=db.m7g.large --storage=100
  cipi-cli aws database shop off --yes

Deleting it on RDS is the server's: sudo cipi aws database <app> destroy --confirm=<app>`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		app, action := args[0], args[1]
		var body map[string]interface{}
		switch action {
		case "on":
			dedicated, _ := cmd.Flags().GetBool("dedicated")
			class, _ := cmd.Flags().GetString("class")
			storage, _ := cmd.Flags().GetInt("storage")
			noCopy, _ := cmd.Flags().GetBool("no-copy")
			replace, _ := cmd.Flags().GetBool("replace")
			force, _ := cmd.Flags().GetBool("force")
			b, err := api.AwsDatabaseBody(dedicated, class, storage, !noCopy, replace, force)
			if err != nil {
				output.Error("%s", err)
				return err
			}
			body = b
		case "off":
			if yes, _ := cmd.Flags().GetBool("yes"); !yes {
				err := fmt.Errorf("'%s' goes back to the database on the server, as it was when it moved: what it wrote on RDS since then stays there. Add --yes", app)
				output.Error("%s", err)
				return err
			}
			body = api.AwsDatabaseOffBody()
		default:
			err := fmt.Errorf("on or off, not %q", action)
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		if action == "on" {
			output.Info("Moving the database of '%s' to RDS (a new instance takes 5 to 15 minutes)...", app)
			// The API gives this job two hours: an instance created, a database copied.
			if err := client.DoAsyncAndWaitFor("POST", api.AwsAppPath(app, "/database"), body, api.DeployJobWait); err != nil {
				return awsFail("Failed", err, "aws-manage")
			}
			output.Success("'%s' uses its database on RDS: cipi-cli aws status %s", app, app)
			return nil
		}
		output.Info("Putting '%s' back on the database of the server...", app)
		if err := client.DoAsyncAndWait("DELETE", api.AwsAppPath(app, "/database"), body); err != nil {
			return awsFail("Failed", err, "aws-manage")
		}
		output.Success("'%s' is back on the database of the server (its database on RDS is kept)", app)
		return nil
	},
}

var awsCacheCmd = &cobra.Command{
	Use:   "cache <app> on|off",
	Short: "The app's cache (and sessions) on ElastiCache for Valkey",
	Long: `on: cache — and with --sessions the sessions, everyone signing in again once —
on ElastiCache for Valkey (Laravel and Symfony). The server's shared instance,
where the app's user reaches only its keys (php artisan cache:clear is refused
there: it would empty the others' too), or one of its own with --dedicated.
One node, TLS, encryption at rest; created on first use, about ten minutes.

off: back to Valkey on the server.

  cipi-cli aws cache shop on --sessions
  cipi-cli aws cache shop off

Deleting the app's user (a dedicated instance: the instance) is the server's:
  sudo cipi aws cache <app> destroy --confirm=<app>`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		app, action := args[0], args[1]
		var body map[string]interface{}
		switch action {
		case "on":
			dedicated, _ := cmd.Flags().GetBool("dedicated")
			class, _ := cmd.Flags().GetString("class")
			on, _ := cmd.Flags().GetBool("sessions")
			off, _ := cmd.Flags().GetBool("no-sessions")
			if on && off {
				err := fmt.Errorf("--sessions or --no-sessions, not both")
				output.Error("%s", err)
				return err
			}
			var sessions *bool
			if on || off {
				v := on
				sessions = &v
			}
			b, err := api.AwsCacheBody(dedicated, class, sessions)
			if err != nil {
				output.Error("%s", err)
				return err
			}
			body = b
		case "off":
		default:
			err := fmt.Errorf("on or off, not %q", action)
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		if action == "on" {
			output.Info("Putting the cache of '%s' on ElastiCache (a new instance takes about ten minutes)...", app)
			if err := client.DoAsyncAndWaitFor("POST", api.AwsAppPath(app, "/cache"), body, api.DeployJobWait); err != nil {
				return awsFail("Failed", err, "aws-manage")
			}
			output.Success("'%s' keeps its cache on ElastiCache", app)
			return nil
		}
		output.Info("Putting the cache of '%s' back on the server...", app)
		if err := client.DoAsyncAndWait("DELETE", api.AwsAppPath(app, "/cache"), nil); err != nil {
			return awsFail("Failed", err, "aws-manage")
		}
		output.Success("'%s' is back on Valkey on the server", app)
		return nil
	},
}

var awsQueuesCmd = &cobra.Command{
	Use:   "queues <app> on|off",
	Short: "The app's jobs on SQS queues of its own",
	Long: `on --names=default,pdf: SQS queues of the app's own, <queue>-cipi-<app>, each
with a dead-letter queue after 5 receives; the first name is the default queue.
They replace the app's list. Laravel gets QUEUE_CONNECTION=sqs and its workers of
those queues read SQS; Symfony gets MESSENGER_TRANSPORT_DSN and SQS_<NAME>_DSN.
Refused with Horizon (Redis only).

off: back to the app's own queue connection; the queues and what they hold stay.

  cipi-cli aws queues shop on --names=default,pdf
  cipi-cli aws queues shop off

Deleting the queues is the server's: sudo cipi aws queues <app> destroy --confirm=<app>`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		app, action := args[0], args[1]
		var body map[string]interface{}
		switch action {
		case "on":
			csv, _ := cmd.Flags().GetString("names")
			names, err := api.AwsQueueNames(csv)
			if err != nil {
				output.Error("%s", err)
				return err
			}
			body = map[string]interface{}{"names": names}
		case "off":
		default:
			err := fmt.Errorf("on or off, not %q", action)
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		if action == "on" {
			output.Info("Sending the jobs of '%s' to SQS...", app)
			if err := client.DoAsyncAndWait("POST", api.AwsAppPath(app, "/queues"), body); err != nil {
				return awsFail("Failed", err, "aws-manage")
			}
			output.Success("'%s' sends its jobs to SQS: %s", app, strings.Join(body["names"].([]string), ", "))
			return nil
		}
		output.Info("Putting the queue connection of '%s' back...", app)
		if err := client.DoAsyncAndWait("DELETE", api.AwsAppPath(app, "/queues"), nil); err != nil {
			return awsFail("Failed", err, "aws-manage")
		}
		output.Success("'%s' is back on its own queue connection (the SQS queues stay)", app)
		return nil
	},
}

var awsInstancesCmd = &cobra.Command{
	Use:   "instances",
	Short: "The RDS and ElastiCache instances of the server, and the apps on each",
	Long: `The server's shared RDS and ElastiCache instances and the dedicated ones, with
the apps on each. They cost by the hour, used or not: deleting one no app uses
is the server's — sudo cipi aws instances destroy <id> --confirm=<id>.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var res struct {
			Data api.AwsInstances `json:"data"`
		}
		if err := client.Get("/api/aws/instances", &res); err != nil {
			return awsFail("Failed to read the instances", err, "aws-view")
		}
		if jsonFlag {
			output.PrintJSON(res)
			return nil
		}
		output.Header("AWS instances: RDS and ElastiCache")
		if len(res.Data.Instances) == 0 {
			fmt.Println("  None: cipi-cli aws database|cache <app> on creates the shared one")
			fmt.Println()
			return nil
		}
		t := output.NewTable("ID", "SERVICE", "CLASS", "KIND", "STATUS", "APPS")
		for _, i := range res.Data.Instances {
			t.Row(i.ID, i.Label(), i.Class, i.SharedLabel(), dash(i.Status), dash(strings.Join(i.Apps, ", ")))
		}
		t.Flush()
		fmt.Println()
		output.Info("They cost by the hour: delete one no app uses at the server — sudo cipi aws instances destroy <id> --confirm=<id>")
		return nil
	},
}

// awsShowData prints the database, cache and queues of an app (cipi aws status <app>).
func awsShowData(app string, a api.AwsApp) {
	if d := a.Database; d == nil {
		fmt.Printf("  Database (RDS):  off — cipi-cli aws database %s on\n", app)
	} else {
		state := "in use"
		if d.Pending {
			state = "waiting for its instance (cipi-cli aws database " + app + " on finishes the move)"
		} else if !d.Attached {
			state = "not in use (the database on RDS stays)"
		}
		kind := "shared"
		if d.Shared != nil && !*d.Shared {
			kind = "dedicated"
		}
		fmt.Printf("  Database (RDS):  %s — %s, %s %s, %s %s\n", state, d.Instance, d.Engine, dash(d.Version), kind, dash(d.Class))
		if d.Endpoint != "" {
			fmt.Printf("                   %s:%d, database %s, user %s\n", d.Endpoint, d.Port, d.Name, d.User)
		}
	}
	fmt.Println()
	if c := a.Cache; c == nil {
		fmt.Printf("  Cache (Valkey):  off — cipi-cli aws cache %s on [--sessions]\n", app)
	} else {
		state := "in use"
		if c.Pending {
			state = "waiting for its instance"
		} else if !c.Attached {
			state = "not in use"
		}
		if c.Sessions {
			state += ", sessions too"
		}
		fmt.Printf("  Cache (Valkey):  %s — %s, keys %s*\n", state, c.Instance, c.Prefix)
	}
	fmt.Println()
	if q := a.Queues; q == nil {
		fmt.Printf("  Queues (SQS):    off — cipi-cli aws queues %s on --names=default\n", app)
	} else {
		state := "in use"
		if !q.Attached {
			state = "not in use (the queues stay)"
		}
		fmt.Printf("  Queues (SQS):    %s — %s\n", state, strings.Join(q.Names, ", "))
		if len(q.Queues) > 0 {
			t := output.NewTable("QUEUE", "SQS", "WAITING", "IN FLIGHT")
			for _, x := range q.Queues {
				t.Row(x.Queue, x.Name, intOrDash(x.Waiting), intOrDash(x.InFlight))
			}
			t.Flush()
		}
	}
	fmt.Println()
}

func intOrDash(n *int) string {
	if n == nil {
		return "-"
	}
	return fmt.Sprintf("%d", *n)
}

func init() {
	awsDatabaseCmd.Flags().Bool("dedicated", false, "With on: an RDS instance of the app's own")
	awsDatabaseCmd.Flags().String("class", "", "With on: the class of a new instance (db.t4g.micro)")
	awsDatabaseCmd.Flags().Int("storage", 0, "With on: GB of a new instance, 20 to 6000 (default 20; it grows by itself)")
	awsDatabaseCmd.Flags().Bool("no-copy", false, "With on: switch without copying")
	awsDatabaseCmd.Flags().Bool("replace", false, "With on: copy over what RDS already holds of the app")
	awsDatabaseCmd.Flags().Bool("force", false, "With on: copy a WordPress or Symfony app, which has no maintenance mode")
	awsDatabaseCmd.Flags().Bool("yes", false, "With off: what was written on RDS stays there")
	awsCacheCmd.Flags().Bool("dedicated", false, "With on: an ElastiCache instance of the app's own")
	awsCacheCmd.Flags().String("class", "", "With on: the node type of a new instance (cache.t4g.micro)")
	awsCacheCmd.Flags().Bool("sessions", false, "With on: sessions too")
	awsCacheCmd.Flags().Bool("no-sessions", false, "With on: sessions back on the app's own driver")
	awsQueuesCmd.Flags().String("names", "", "With on: the queues, comma-separated; the first is the default")

	awsCmd.AddCommand(awsDatabaseCmd, awsCacheCmd, awsQueuesCmd, awsInstancesCmd)
}
