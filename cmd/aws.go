package cmd

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/api"
	"github.com/spf13/cobra"
)

// AWS for an app (cipi/api 1.58.0, Cipi 5.30.0 on an EC2 instance): its mail
// through Amazon SES and its files on an S3 bucket of its own. The commands
// follow the server's (`sudo cipi aws …`) but nothing here deletes: an
// identity, a bucket and AWS itself are removed at the server's shell only.

var awsCmd = &cobra.Command{
	Use:   "aws",
	Short: "SES, S3, RDS, ElastiCache and SQS for an app (a Cipi server on EC2)",
	Long: `An app's mail through Amazon SES and its files on an S3 bucket of its own,
for Laravel, Symfony and WordPress apps (Cipi 5.30.0+ on EC2, cipi/api 1.58.0+;
abilities aws-view, aws-manage).

Each app gets an IAM user of its own, held by a permissions boundary the
account owner creates once and Cipi cannot change. The instance role is for
root only. Once per server:

  cipi-cli aws policy              # the IAM policies to create
  cipi-cli aws install             # after attaching the role to the instance

Then, per app:

  cipi-cli aws mail shop on --domain=example.com
  cipi-cli aws status shop         # the DKIM records to add at the DNS
  cipi-cli aws storage shop on --public=avatars/
  cipi-cli aws storage shop sync --from=storage/app/public --to=avatars/
  cipi-cli aws doctor shop         # what the app's code still needs
  cipi-cli aws keys shop rotate

With Cipi 5.32.0 (cipi/api 1.60.0), the database, the cache and the jobs:

  cipi-cli aws database shop on    # copied to RDS, the server's engine and version
  cipi-cli aws cache shop on --sessions
  cipi-cli aws queues shop on --names=default,pdf
  cipi-cli aws instances           # RDS and ElastiCache cost by the hour

Off puts the app's earlier settings back; the identity, the bucket and its
files, the database on RDS, the queues stay. Deleting them, and removing AWS
from the server, is the server's:
  sudo cipi aws mail|storage|database|cache|queues <app> destroy --confirm=<app>
  sudo cipi aws instances destroy <id> --confirm=<id>
  sudo cipi aws uninstall`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return awsShowServer()
	},
}

var awsStatusCmd = &cobra.Command{
	Use:   "status [app]",
	Short: "AWS on the server, or an app's SES identity and bucket",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return awsShowServer()
		}
		return awsShowApp(args[0])
	},
}

func awsFail(what string, err error, ability string) error {
	if api.AwsNotSetUp(err) {
		output.Error("%s: %s", what, err)
		output.Info("Set it up: cipi-cli aws policy, then cipi-cli aws install")
		return err
	}
	output.Error("%s: %s", what, featureErrorHint(err, api.AwsMinAPI, ability))
	return err
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

func awsShowServer() error {
	client, err := mustClient()
	if err != nil {
		return err
	}
	var res struct {
		Data api.AwsServer `json:"data"`
	}
	if err := client.Get("/api/aws", &res); err != nil {
		return awsFail("Failed to read AWS on the server", err, "aws-view")
	}
	if jsonFlag {
		output.PrintJSON(res)
		return nil
	}
	s := res.Data
	output.Header("AWS")
	fmt.Printf("  EC2 instance:    %s\n", yesNo(s.EC2))
	if !s.Installed {
		fmt.Printf("  Set up:          no\n\n")
		if s.EC2 {
			output.Info("Create the IAM policies (cipi-cli aws policy), attach the role %s to the instance, then: cipi-cli aws install", dash(s.SuggestedRole))
		} else {
			output.Info("SES and S3 for apps need a Cipi server on EC2")
		}
		fmt.Println()
		return nil
	}
	fmt.Printf("  Account:         %s (%s)\n", dash(s.Account), dash(s.Region))
	fmt.Printf("  Role:            %s\n", dash(s.Role))
	fmt.Printf("  Set up:          %s\n", dash(s.InstalledAt))
	if s.Guard {
		fmt.Printf("  Metadata guard:  on — only root can use the role\n")
	} else {
		output.Warn("Metadata guard: not working — any user could use the role. Run cipi-cli aws install again")
	}
	fmt.Println()
	if len(s.Apps) == 0 {
		fmt.Println("  No app uses SES or S3 yet")
		fmt.Println()
		return nil
	}
	t := output.NewTable("APP", "MAIL (SES)", "BUCKET (S3)", "DATABASE (RDS)", "CACHE", "QUEUES (SQS)")
	for _, a := range s.Apps {
		mail, bucket, db, cache, queues := dash(a.Mail), dash(a.Bucket), dash(a.Database), dash(a.Cache), dash(strings.Join(a.Queues, ","))
		if a.Mail != "" && !a.MailAttached {
			mail += " (off)"
		}
		if a.Bucket != "" && !a.StorageAttached {
			bucket += " (off)"
		}
		if a.Database != "" && !a.DatabaseAttached {
			db += " (off)"
		}
		if a.Cache != "" && !a.CacheAttached {
			cache += " (off)"
		}
		if len(a.Queues) > 0 && !a.QueuesAttached {
			queues += " (off)"
		}
		t.Row(a.App, mail, bucket, db, cache, queues)
	}
	t.Flush()
	fmt.Println()
	if len(s.Instances) > 0 {
		fmt.Printf("  Instances: %d (RDS, ElastiCache) — cipi-cli aws instances\n\n", len(s.Instances))
	}
	return nil
}

func awsShowApp(app string) error {
	client, err := mustClient()
	if err != nil {
		return err
	}
	var res struct {
		Data api.AwsApp `json:"data"`
	}
	if err := client.Get(api.AwsAppPath(app, ""), &res); err != nil {
		return awsFail("Failed to read AWS for "+app, err, "aws-view")
	}
	if jsonFlag {
		output.PrintJSON(res)
		return nil
	}
	a := res.Data
	output.Header(fmt.Sprintf("AWS: %s", app))
	fmt.Printf("  Wired as:        %s, %s\n", a.TargetLabel(), dash(a.Region))
	fmt.Printf("  IAM user:        %s   access key: %s\n", dash(a.User), dash(a.KeyID))
	fmt.Println()
	if m := a.Mail; m == nil {
		fmt.Printf("  Mail (SES):      off — cipi-cli aws mail %s on --domain=<domain>\n", app)
	} else {
		state := "on"
		if !m.Attached {
			state = "off (the identity stays)"
		}
		verified := "not verified yet"
		if m.Verified {
			verified = "verified"
		}
		fmt.Printf("  Mail (SES):      %s — %s, %s (DKIM %s)\n", state, m.Domain, verified, dash(strings.ToLower(m.DkimStatus)))
		if !m.Verified && len(m.Records) > 0 {
			fmt.Println("  Add these records at the DNS of the domain:")
			t := output.NewTable("TYPE", "NAME", "VALUE")
			for _, r := range m.Records {
				t.Row(r.Type, r.Name, r.Value)
			}
			t.Flush()
		}
		if m.Sandbox != nil && *m.Sandbox {
			output.Warn("The account is in the SES sandbox: it sends only to verified addresses. Ask AWS for production access in the SES console")
		}
		if m.Max24h != nil {
			fmt.Printf("  Daily quota:     %d messages\n", *m.Max24h)
		}
	}
	fmt.Println()
	if s := a.Storage; s == nil {
		fmt.Printf("  Storage (S3):    off — cipi-cli aws storage %s on [--public=avatars/]\n", app)
	} else {
		state := "on"
		if !s.Attached {
			state = "off (the bucket and its files stay)"
		}
		public := "none (private)"
		if len(s.Public) > 0 {
			public = strings.Join(s.Public, ", ")
		}
		fmt.Printf("  Storage (S3):    %s — %s\n", state, s.Bucket)
		fmt.Printf("  Public prefixes: %s\n", public)
	}
	fmt.Println()
	awsShowData(app, a)
	return nil
}

var awsPolicyCmd = &cobra.Command{
	Use:   "policy",
	Short: "The IAM policies to create once, with the server's account filled in (a third for Lambda)",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var res struct {
			Data api.AwsPolicy `json:"data"`
		}
		if err := client.Get("/api/aws/policy", &res); err != nil {
			return awsFail("Failed to read the policies", err, "aws-view")
		}
		if jsonFlag {
			output.PrintJSON(res)
			return nil
		}
		p := res.Data
		output.Header(fmt.Sprintf("AWS for Cipi: account %s, %s", p.Account, p.Region))
		fmt.Printf("  1. IAM → Policies → Create policy → JSON → paste → name it %s\n", p.BoundaryName)
		fmt.Printf("     The most any app of this server can ever do. Cipi cannot change it.\n\n")
		fmt.Println(indentJSON(p.BoundaryPolicy))
		fmt.Printf("\n  2. IAM → Policies → Create policy → JSON → paste → name it %s\n\n", p.RoleName)
		fmt.Println(indentJSON(p.ServerPolicy))
		step := 3
		if len(p.ServerLambdaPolicy) > 0 && string(p.ServerLambdaPolicy) != "null" {
			// A server that knows Lambda: the third policy, for the same role.
			name := p.ServerLambdaPolicyName
			if name == "" {
				name = p.RoleName + "-lambda"
			}
			fmt.Printf("\n  3. Only for Lambda (cipi-cli serverless): IAM → Policies → Create policy → JSON → paste → name it %s\n", name)
			fmt.Printf("     The statements whose Sid starts with Primary are for primary mode only.\n\n")
			fmt.Println(indentJSON(p.ServerLambdaPolicy))
			fmt.Printf("\n  4. IAM → Roles → Create role → AWS service: EC2 → attach %s (and %s) → name it %s\n", p.RoleName, name, p.RoleName)
			step = 5
		} else {
			fmt.Printf("\n  3. IAM → Roles → Create role → AWS service: EC2 → attach %s → name it %s\n", p.RoleName, p.RoleName)
			step = 4
		}
		if len(p.ServerDataPolicy) > 0 && string(p.ServerDataPolicy) != "null" {
			// A server that knows RDS, ElastiCache and SQS: one more policy for the role.
			name := p.ServerDataPolicyName
			if name == "" {
				name = p.RoleName + "-data"
			}
			fmt.Printf("  %d. Only for RDS, ElastiCache and SQS (cipi-cli aws database|cache|queues): IAM → Policies → Create policy → JSON → paste → name it %s, and attach it to the role too\n\n", step, name)
			fmt.Println(indentJSON(p.ServerDataPolicy))
			fmt.Println()
			step++
		}
		fmt.Printf("  %d. EC2 → this instance → Actions → Security → Modify IAM role → %s\n", step, p.RoleName)
		fmt.Printf("  %d. cipi-cli aws install\n\n", step+1)
		return nil
	},
}

func indentJSON(raw json.RawMessage) string {
	var v interface{}
	if err := json.Unmarshal(raw, &v); err != nil {
		return string(raw)
	}
	b, err := json.MarshalIndent(v, "     ", "  ")
	if err != nil {
		return string(raw)
	}
	return "     " + string(b)
}

var awsInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Set up AWS on the server: the role checked, only root may use it",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		output.Info("Checking the instance role and letting only root reach the instance metadata...")
		if err := client.DoAsyncAndWait("POST", "/api/aws/install", nil); err != nil {
			return awsFail("Failed", err, "aws-manage")
		}
		output.Success("AWS is set up. Next: cipi-cli aws mail <app> on --domain=…, cipi-cli aws storage <app> on")
		return nil
	},
}

var awsDoctorCmd = &cobra.Command{
	Use:   "doctor <app>",
	Short: "What the app's code still needs for SES and S3 (exits 1 when something is missing)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var res struct {
			Data api.AwsDoctor `json:"data"`
		}
		if err := client.Get(api.AwsAppPath(args[0], "/doctor"), &res); err != nil {
			return awsFail("Failed to check "+args[0], err, "aws-view")
		}
		if jsonFlag {
			output.PrintJSON(res)
		} else {
			output.Header(fmt.Sprintf("AWS doctor: %s", args[0]))
			t := output.NewTable("", "CHECK", "WHAT TO DO")
			for _, c := range res.Data.Checks {
				mark := map[string]string{"ok": "✓", "fail": "✗", "warn": "!", "info": "·"}[c.Status]
				t.Row(mark, c.Item, dash(c.Hint))
			}
			t.Flush()
			fmt.Println()
		}
		if !res.Data.OK {
			return fmt.Errorf("%s still needs something for AWS", args[0])
		}
		return nil
	},
}

var awsMailCmd = &cobra.Command{
	Use:   "mail <app> on|off",
	Short: "The app's mail through SES, on or off",
	Long: `on: the SES identity of --domain (with DKIM), the app's IAM user, and the
mailer the app reads — Laravel MAIL_MAILER=ses, Symfony MAILER_DSN, WordPress
WP Offload SES. AWS keys the app already has are refused without --force.
Then add the DKIM records: cipi-cli aws status <app>.

off: the app's earlier mail settings come back; the identity stays.

  cipi-cli aws mail shop on --domain=example.com
  cipi-cli aws mail shop off`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		app, action := args[0], args[1]
		var body map[string]interface{}
		switch action {
		case "on":
			domain, _ := cmd.Flags().GetString("domain")
			force, _ := cmd.Flags().GetBool("force")
			b, err := api.AwsMailBody(domain, force)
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
			output.Info("Sending the mail of '%s' through SES from %s...", app, body["domain"])
			if err := client.DoAsyncAndWait("POST", api.AwsAppPath(app, "/mail"), body); err != nil {
				return awsFail("Failed", err, "aws-manage")
			}
			output.Success("'%s' sends through SES. Add the DKIM records: cipi-cli aws status %s", app, app)
			return nil
		}
		output.Info("Putting the earlier mail settings of '%s' back...", app)
		if err := client.DoAsyncAndWait("DELETE", api.AwsAppPath(app, "/mail"), nil); err != nil {
			return awsFail("Failed", err, "aws-manage")
		}
		output.Success("'%s' no longer sends through SES (the identity stays)", app)
		return nil
	},
}

var awsStorageCmd = &cobra.Command{
	Use:   "storage <app> on|off|sync",
	Short: "The app's files on an S3 bucket of its own: on, off, or copy existing files",
	Long: `on: a bucket of the app's own (versioning, ACLs off, HTTPS only), readable by
anyone only under the --public prefixes (none: all private), and the settings
the app reads — Laravel FILESYSTEM_DISK=s3, Symfony AWS_BUCKET, WordPress WP
Offload Media. Run it again to change the prefixes: those given replace the
bucket's. AWS keys the app already has are refused without --force.

sync: copies a folder of the app's ~/shared (--from) to the bucket (--to, a
prefix). Nothing is deleted on either side; a copy that stops resumes when run
again. A classic WordPress copies wp-content/uploads without --from.

off: back to the server's disk; the bucket and its files stay.

  cipi-cli aws storage shop on --public=avatars/,media/
  cipi-cli aws storage shop sync --from=storage/app/public --to=avatars/
  cipi-cli aws storage shop off`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		app, action := args[0], args[1]
		var body map[string]interface{}
		switch action {
		case "on":
			public, _ := cmd.Flags().GetString("public")
			force, _ := cmd.Flags().GetBool("force")
			prefixes, err := api.AwsPublicPrefixes(public)
			if err != nil {
				output.Error("%s", err)
				return err
			}
			body = api.AwsStorageBody(prefixes, force)
		case "sync":
			from, _ := cmd.Flags().GetString("from")
			to, _ := cmd.Flags().GetString("to")
			b, err := api.AwsSyncBody(from, to)
			if err != nil {
				output.Error("%s", err)
				return err
			}
			body = b
		case "off":
		default:
			err := fmt.Errorf("on, off or sync, not %q", action)
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		switch action {
		case "on":
			output.Info("Putting the files of '%s' on S3...", app)
			if err := client.DoAsyncAndWait("POST", api.AwsAppPath(app, "/storage"), body); err != nil {
				return awsFail("Failed", err, "aws-manage")
			}
			output.Success("'%s' keeps its files on S3. Existing files: cipi-cli aws storage %s sync --from=<folder in ~/shared>", app, app)
		case "sync":
			output.Info("Copying the files of '%s' to its bucket (nothing is deleted)...", app)
			// As long as a transfer between servers may take: the API gives this job two hours.
			if err := client.DoAsyncAndWaitFor("POST", api.AwsAppPath(app, "/storage/sync"), body, api.DeployJobWait); err != nil {
				return awsFail("Failed", err, "aws-manage")
			}
			output.Success("Copied")
		case "off":
			output.Info("Putting the earlier storage settings of '%s' back...", app)
			if err := client.DoAsyncAndWait("DELETE", api.AwsAppPath(app, "/storage"), nil); err != nil {
				return awsFail("Failed", err, "aws-manage")
			}
			output.Success("'%s' is back on the server's disk (the bucket and its files stay)", app)
		}
		return nil
	},
}

var awsKeysCmd = &cobra.Command{
	Use:   "keys <app> rotate",
	Short: "A new access key for the app's IAM user; the old one is deleted",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[1] != "rotate" {
			err := fmt.Errorf("rotate, not %q", args[1])
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		output.Info("Rotating the AWS access key of '%s'...", args[0])
		if err := client.DoAsyncAndWait("POST", api.AwsAppPath(args[0], "/keys/rotate"), nil); err != nil {
			return awsFail("Failed", err, "aws-manage")
		}
		output.Success("New key in place for '%s'; the old one is deleted (AWS can take a minute before the new one works)", args[0])
		return nil
	},
}

func init() {
	awsMailCmd.Flags().String("domain", "", "With on: the domain the app sends from")
	awsMailCmd.Flags().Bool("force", false, "With on: replace AWS keys the app already has")
	awsStorageCmd.Flags().String("public", "", "With on: prefixes anyone may read, comma-separated (avatars/,media/); none: private")
	awsStorageCmd.Flags().Bool("force", false, "With on: replace AWS keys the app already has")
	awsStorageCmd.Flags().String("from", "", "With sync: a folder inside the app's ~/shared")
	awsStorageCmd.Flags().String("to", "", "With sync: the prefix in the bucket, ending with /")

	awsCmd.AddCommand(awsStatusCmd, awsPolicyCmd, awsInstallCmd, awsDoctorCmd, awsMailCmd, awsStorageCmd, awsKeysCmd)
	rootCmd.AddCommand(awsCmd)
}
