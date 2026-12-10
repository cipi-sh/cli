package cmd

import (
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/api"
	"github.com/spf13/cobra"
)

// Lambda for a Laravel app (cipi/api 1.59.0, Cipi 5.31.0 with AWS set up).
// The commands follow the server's (`sudo cipi serverless …`) but artisan on
// Lambda and removing Lambda from the server are the server's shell only.

var serverlessCmd = &cobra.Command{
	Use:     "serverless",
	Aliases: []string{"lambda"},
	Short:   "A Laravel app on AWS Lambda with Bref: some routes, or the whole app behind CloudFront",
	Long: `A Laravel app on AWS Lambda with Bref, driven from its Cipi server (Cipi 5.31.0+
with AWS set up, cipi/api 1.59.0+; abilities serverless-view, serverless-manage).
The database, Valkey, the queues and the scheduler stay on the server; every
deploy and rollback of the app moves Lambda with it.

  offload  some prefixes on Lambda (PDFs, exports), the rest on nginx as before
  primary  the whole app behind CloudFront and API Gateway, the assets on S3

The account owner adds the Lambda statements to cipi-app-boundary and the
cipi-server-lambda policy to the role (cipi-cli aws policy). The app needs
bref/bref 3, bref/laravel-bridge and bref/secrets-loader.

  cipi-cli serverless doctor shop
  cipi-cli serverless enable shop --mode=offload --routes=/pdf/,/exports/
  cipi-cli serverless status shop
  cipi-cli serverless logs shop --since=30m

  cipi-cli serverless enable shop --mode=primary --routes-vps=/exports/
  cipi-cli serverless status shop          # the DNS records of the certificate
  cipi-cli serverless enable shop --mode=primary   # once they are in place: CloudFront
  cipi-cli serverless cutover shop         # checks, then the CNAME records to set
  cipi-cli serverless failback shop        # the A records back to the server

artisan on Lambda, and removing Lambda from the server, are the server's:
  sudo cipi serverless run <app> -- <artisan arguments>
  sudo cipi serverless uninstall`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return serverlessShowServer()
	},
}

func serverlessFail(what string, err error, ability string) error {
	if api.ServerlessNotSetUp(err) {
		output.Error("%s: %s", what, err)
		return err
	}
	output.Error("%s: %s", what, featureErrorHint(err, api.ServerlessMinAPI, ability))
	return err
}

var serverlessStatusCmd = &cobra.Command{
	Use:   "status [app]",
	Short: "Lambda on the server, or an app on Lambda",
	Args:  cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return serverlessShowServer()
		}
		return serverlessShowApp(args[0])
	},
}

func serverlessShowServer() error {
	client, err := mustClient()
	if err != nil {
		return err
	}
	var res struct {
		Data api.ServerlessServer `json:"data"`
	}
	if err := client.Get("/api/serverless", &res); err != nil {
		return serverlessFail("Failed to read Lambda on the server", err, "serverless-view")
	}
	if jsonFlag {
		output.PrintJSON(res)
		return nil
	}
	s := res.Data
	output.Header("Lambda")
	if !s.Setup {
		fmt.Printf("  Set up:   no\n\n")
		output.Info("cipi-cli serverless enable <app> … sets it up the first time (or cipi-cli serverless setup)")
		fmt.Println()
		return nil
	}
	fmt.Printf("  Subnet:   %s (%s)\n", dash(s.Subnet), dash(s.CIDR))
	fmt.Printf("  NAT:      %s\n", dash(s.Nat))
	fmt.Printf("  Bucket:   %s\n", dash(s.Bucket))
	if s.Proxy {
		fmt.Printf("  Proxy:    on\n")
	} else {
		output.Warn("Proxy: off — the offloaded routes answer 502. cipi-cli serverless setup")
	}
	ports := []string{}
	for _, p := range s.Ports {
		ports = append(ports, fmt.Sprint(p))
	}
	fmt.Printf("  Ports open to the functions: %s\n\n", dash(strings.Join(ports, ", ")))
	if len(s.Apps) == 0 {
		fmt.Println("  No app on Lambda yet")
		fmt.Println()
		return nil
	}
	t := output.NewTable("APP", "MODE", "VERSION", "ROUTES / TRAFFIC")
	for _, a := range s.Apps {
		what := strings.Join(a.Routes, ", ")
		if a.Mode == "primary" {
			what = "on this server"
			if a.Live {
				what = "on CloudFront (cut over)"
			}
		}
		t.Row(a.App, a.Mode, dash(a.Version), dash(what))
	}
	t.Flush()
	fmt.Println()
	return nil
}

func serverlessShowApp(app string) error {
	client, err := mustClient()
	if err != nil {
		return err
	}
	var res struct {
		Data api.ServerlessApp `json:"data"`
	}
	if err := client.Get(api.ServerlessAppPath(app, ""), &res); err != nil {
		return serverlessFail("Failed to read "+app, err, "serverless-view")
	}
	if jsonFlag {
		output.PrintJSON(res)
		return nil
	}
	a := res.Data
	output.Header("Lambda: " + app)
	if !a.Enabled {
		fmt.Printf("  Off\n\n")
		output.Info("cipi-cli serverless doctor %s, then cipi-cli serverless enable %s --mode=offload --routes=/pdf/", app, app)
		fmt.Println()
		return nil
	}
	fmt.Printf("  Mode:         %s\n", a.Mode)
	fmt.Printf("  Version:      %s (release %s, %s)\n", dash(a.AliasVersion), dash(a.Release), dash(a.DeployedAt))
	if !a.InSync {
		output.Warn("EC2 runs release %s — cipi-cli serverless deploy %s", dash(a.ReleaseOnEC2), app)
	}
	conc := fmt.Sprint(a.Concurrency)
	if a.ConcurrencyReserved != nil && !*a.ConcurrencyReserved {
		conc += " (not reserved: the account's quota is too low)"
	}
	fmt.Printf("  Function:     %d MB, %d s, concurrency %s, PHP %s %s\n", a.Memory, a.Timeout, conc, dash(a.PHP), a.Arch)
	if a.Env.SSM != nil {
		fmt.Printf("  Environment:  %d secrets in SSM, %d inline (synced %s)\n", *a.Env.SSM, derefInt(a.Env.Inline), dash(a.Env.SyncedAt))
	}
	if a.Mode == "offload" {
		fmt.Printf("  Routes:       %s\n", dash(strings.Join(a.Routes, ", ")))
	}
	if p := a.Primary; p != nil {
		fmt.Printf("  Domains:      %s\n", dash(strings.Join(p.Domains, ", ")))
		fmt.Printf("  Certificate:  %s\n", dash(p.CertStatus))
		if p.CertStatus != "ISSUED" && len(p.CertRecords) > 0 {
			fmt.Println()
			output.Info("Add these DNS records, then: cipi-cli serverless enable %s --mode=primary", app)
			t := output.NewTable("TYPE", "NAME", "VALUE")
			for _, r := range p.CertRecords {
				t.Row(r.Type, r.Name, r.Value)
			}
			t.Flush()
		}
		if p.DistributionDomain != "" {
			fmt.Printf("  CloudFront:   https://%s\n", p.DistributionDomain)
			if p.Live {
				fmt.Printf("  Traffic:      on CloudFront (cut over %s)\n", dash(p.CutoverAt))
			} else {
				fmt.Printf("  Traffic:      on this server — cipi-cli serverless cutover %s when the CloudFront URL works\n", app)
			}
		}
	}
	fmt.Println()
	return nil
}

func derefInt(p *int) int {
	if p == nil {
		return 0
	}
	return *p
}

var serverlessSetupCmd = &cobra.Command{
	Use:   "setup",
	Short: "Set up Lambda on the server: private subnet, NAT, proxy, bucket",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		nat, _ := cmd.Flags().GetString("nat")
		var body map[string]interface{}
		if nat != "" {
			if nat != "instance" && nat != "gateway" {
				err := fmt.Errorf("--nat is instance or gateway")
				output.Error("%s", err)
				return err
			}
			body = map[string]interface{}{"nat": nat}
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		output.Info("Setting up the functions' subnet, the NAT and the proxy...")
		if err := client.DoAsyncAndWaitFor("POST", "/api/serverless/setup", body, api.DeployJobWait); err != nil {
			return serverlessFail("Failed", err, "serverless-manage")
		}
		output.Success("Lambda is set up on the server")
		return nil
	},
}

var serverlessEnableCmd = &cobra.Command{
	Use:   "enable <app>",
	Short: "Put the app on Lambda (offload or primary), or change its settings",
	Long: `--mode=offload: the --routes (prefixes such as /pdf/) on Lambda, the rest on
nginx as before. --mode=primary: the whole app behind CloudFront and API
Gateway, the --assets of public/ on S3 (left out: what public/ has but
index.php), the --routes-vps back to the server (none: nothing), --origin a
hostname of the server (left out: its public DNS name).

Settings left out keep their value: 1024 MB, 30 s (28 in primary mode) and a
concurrency of 10 the first time. The release live on EC2 is deployed and
checked before it goes live. Primary mode needs its certificate issued: the
first call prints nothing more than the job; cipi-cli serverless status <app>
shows the DNS records, and a second enable creates CloudFront.

  cipi-cli serverless enable shop --mode=offload --routes=/pdf/,/exports/ --memory=2048 --timeout=120
  cipi-cli serverless enable shop --mode=primary --assets=build,favicon.ico --routes-vps=/exports/`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		s := api.ServerlessSettings{}
		s.Mode, _ = cmd.Flags().GetString("mode")
		s.Memory, _ = cmd.Flags().GetInt("memory")
		s.Timeout, _ = cmd.Flags().GetInt("timeout")
		s.Concurrency, _ = cmd.Flags().GetInt("concurrency")
		s.Origin, _ = cmd.Flags().GetString("origin")
		s.Nat, _ = cmd.Flags().GetString("nat")
		routes, _ := cmd.Flags().GetString("routes")
		assets, _ := cmd.Flags().GetString("assets")
		vps, _ := cmd.Flags().GetString("routes-vps")
		var err error
		if routes != "" {
			if s.Routes, err = api.ServerlessPrefixes("--routes", 10, routes); err != nil {
				output.Error("%s", err)
				return err
			}
		}
		if vps != "" {
			if s.RoutesVps, err = api.ServerlessPrefixes("--routes-vps", 4, vps); err != nil {
				output.Error("%s", err)
				return err
			}
		}
		for _, a := range strings.FieldsFunc(assets, func(r rune) bool { return r == ',' || r == ' ' }) {
			s.Assets = append(s.Assets, a)
		}
		body, err := s.Body()
		if err != nil {
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		output.Info("Putting %s on Lambda (%s): role, functions, secrets, then the live release...", args[0], s.Mode)
		if err := client.DoAsyncAndWaitFor("POST", api.ServerlessAppPath(args[0], ""), body, api.DeployJobWait); err != nil {
			return serverlessFail("Failed", err, "serverless-manage")
		}
		output.Success("%s is on Lambda (%s)", args[0], s.Mode)
		if s.Mode == "primary" {
			output.Info("cipi-cli serverless status %s: the certificate's DNS records, then CloudFront", args[0])
		}
		return nil
	},
}

func serverlessJob(app, method, suffix, doing, done, ability string, body map[string]interface{}, long bool) error {
	client, err := mustClient()
	if err != nil {
		return err
	}
	output.Info("%s", doing)
	wait := api.JobWait
	if long {
		wait = api.DeployJobWait
	}
	job, err := client.DoAsyncAndWaitResultFor(method, api.ServerlessAppPath(app, suffix), body, wait)
	if err != nil {
		return serverlessFail("Failed", err, ability)
	}
	if job != nil && job.Output != "" && (suffix == "/cutover" || suffix == "/failback") {
		printCLIOutput(job.Output)
	}
	output.Success("%s", done)
	return nil
}

var serverlessDisableCmd = &cobra.Command{
	Use:   "disable <app>",
	Short: "Take the app off Lambda: functions, secrets, routes and CDN removed",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return serverlessJob(args[0], "DELETE", "", "Taking "+args[0]+" off Lambda (CloudFront takes several minutes to go)...",
			args[0]+" runs on the server only", "serverless-manage", nil, true)
	},
}

var serverlessDeployCmd = &cobra.Command{
	Use:   "deploy <app>",
	Short: "The release live on EC2, to Lambda (a deploy and a rollback do it)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		force, _ := cmd.Flags().GetBool("force")
		var body map[string]interface{}
		if force {
			body = map[string]interface{}{"force": true}
		}
		return serverlessJob(args[0], "POST", "/deploy", "Deploying "+args[0]+" to Lambda...", "Done: cipi-cli serverless status "+args[0], "serverless-manage", body, true)
	},
}

var serverlessEnvCmd = &cobra.Command{
	Use:   "env sync <app>",
	Short: "The app's .env to SSM, then a version that reads it",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != "sync" {
			err := fmt.Errorf("env sync <app>, not env %s", args[0])
			output.Error("%s", err)
			return err
		}
		return serverlessJob(args[1], "POST", "/env/sync", "Syncing the .env of "+args[1]+"...", "The new environment is live on Lambda", "serverless-manage", nil, true)
	},
}

var serverlessCutoverCmd = &cobra.Command{
	Use:   "cutover <app>",
	Short: "Primary: check CloudFront, then the DNS records to move",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return serverlessJob(args[0], "POST", "/cutover", "Checking CloudFront for "+args[0]+"...", "Set the records above at your DNS", "serverless-manage", nil, false)
	},
}

var serverlessFailbackCmd = &cobra.Command{
	Use:   "failback <app>",
	Short: "Primary: the DNS records back to the server",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return serverlessJob(args[0], "POST", "/failback", "Failing "+args[0]+" back to the server...", "Set the records above at your DNS", "serverless-manage", nil, false)
	},
}

var serverlessDoctorCmd = &cobra.Command{
	Use:   "doctor <app>",
	Short: "What the app still needs for Lambda (exits 1 when something is missing)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		mode, _ := cmd.Flags().GetString("mode")
		if mode != "" && mode != "primary" && mode != "offload" {
			err := fmt.Errorf("--mode is offload or primary")
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		path := api.ServerlessAppPath(args[0], "/doctor")
		if mode == "primary" {
			path += "?mode=primary"
		}
		var res struct {
			Data api.ServerlessDoctor `json:"data"`
		}
		if err := client.Get(path, &res); err != nil {
			return serverlessFail("Failed to check "+args[0], err, "serverless-view")
		}
		if jsonFlag {
			output.PrintJSON(res)
		} else {
			output.Header(fmt.Sprintf("Lambda doctor: %s (%s)", args[0], dash(res.Data.Mode)))
			t := output.NewTable("", "CHECK", "WHAT TO DO")
			for _, c := range res.Data.Checks {
				mark := map[string]string{"ok": "✓", "fail": "✗", "warn": "!", "info": "·"}[c.Status]
				t.Row(mark, c.Item, dash(c.Hint))
			}
			t.Flush()
			fmt.Println()
		}
		if !res.Data.OK {
			return fmt.Errorf("%s still needs something for Lambda", args[0])
		}
		return nil
	},
}

var serverlessLogsCmd = &cobra.Command{
	Use:   "logs <app>",
	Short: "The function's CloudWatch logs",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		since, _ := cmd.Flags().GetString("since")
		fn, _ := cmd.Flags().GetString("function")
		q, err := api.ServerlessLogsQuery(since, fn)
		if err != nil {
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		var res struct {
			Data api.ServerlessLogs `json:"data"`
		}
		if err := client.Get(api.ServerlessAppPath(args[0], "/logs")+q, &res); err != nil {
			return serverlessFail("Failed to read the logs of "+args[0], err, "serverless-view")
		}
		if jsonFlag {
			output.PrintJSON(res)
			return nil
		}
		for _, l := range res.Data.Lines {
			fmt.Println(l)
		}
		return nil
	},
}

var serverlessEjectCmd = &cobra.Command{
	Use:   "eject <app>",
	Short: "A serverless.yml for plain Bref, on standard output",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var res struct {
			Data api.ServerlessEject `json:"data"`
		}
		if err := client.Get(api.ServerlessAppPath(args[0], "/eject"), &res); err != nil {
			return serverlessFail("Failed", err, "serverless-view")
		}
		if jsonFlag {
			output.PrintJSON(res)
			return nil
		}
		fmt.Print(res.Data.YAML)
		return nil
	},
}

func init() {
	serverlessSetupCmd.Flags().String("nat", "", "instance (through the server, no extra cost) or gateway (an AWS NAT gateway)")
	serverlessEnableCmd.Flags().String("mode", "", "offload or primary")
	serverlessEnableCmd.Flags().String("routes", "", "offload: the prefixes Lambda serves, comma-separated (/pdf/,/exports/)")
	serverlessEnableCmd.Flags().Int("memory", 0, "MB, 128 to 10240 (left out: kept, 1024 the first time)")
	serverlessEnableCmd.Flags().Int("timeout", 0, "Seconds, up to 900 (28 in primary mode)")
	serverlessEnableCmd.Flags().Int("concurrency", 0, "Reserved concurrency, 1 to 1000: a cap that protects the database")
	serverlessEnableCmd.Flags().String("assets", "", "primary: files and folders of public/ served from S3 (build,favicon.ico)")
	serverlessEnableCmd.Flags().String("routes-vps", "", "primary: prefixes sent back to the server (/exports/), or none")
	serverlessEnableCmd.Flags().String("origin", "", "primary: a hostname of the server with the app's certificate")
	serverlessEnableCmd.Flags().String("nat", "", "When this sets Lambda up: instance or gateway")
	serverlessDeployCmd.Flags().Bool("force", false, "Publish again even if the release has a version")
	serverlessDoctorCmd.Flags().String("mode", "", "primary: check for primary mode")
	serverlessLogsCmd.Flags().String("since", "1h", "30m, 2h, 1d")
	serverlessLogsCmd.Flags().String("function", "web", "web or artisan")
	serverlessCmd.AddCommand(serverlessStatusCmd, serverlessSetupCmd, serverlessEnableCmd, serverlessDisableCmd, serverlessDeployCmd,
		serverlessEnvCmd, serverlessDoctorCmd, serverlessLogsCmd, serverlessEjectCmd, serverlessCutoverCmd, serverlessFailbackCmd)
	rootCmd.AddCommand(serverlessCmd)
}
