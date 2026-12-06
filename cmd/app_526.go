package cmd

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

// Cipi 5.26.0 / cipi/api 1.55: directories shared between releases for every
// type of app, the switch of a deploy, the clone of a custom app, the status of
// an app from inside, and the commit of each deploy with its title.

const appStatusMinAPI = "1.55.0"

var sharedDirRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._/-]{0,120}$`)

// sharedDirsArg is what --shared-dirs takes: directories of the repository,
// separated by commas. "none" (or nothing) is an empty list: only what the type
// shares. What overlaps what the type shares is the server's to refuse.
func sharedDirsArg(v string) ([]string, error) {
	v = strings.TrimSpace(v)
	if v == "" || v == "none" {
		return []string{}, nil
	}
	seen := map[string]bool{}
	dirs := []string{}
	for _, d := range strings.Split(v, ",") {
		d = strings.TrimSpace(d)
		for strings.HasPrefix(d, "./") {
			d = d[2:]
		}
		d = strings.TrimRight(d, "/")
		if d == "" || seen[d] {
			continue
		}
		bad := !sharedDirRe.MatchString(d) || strings.Contains(d, "..") || strings.Contains(d, "//")
		for _, seg := range strings.Split(d, "/") {
			if seg == "." || seg == ".ssh" || seg == "node_modules" || seg == "vendor" || strings.HasPrefix(seg, ".git") || strings.HasPrefix(seg, ".env") {
				bad = true
			}
		}
		if bad {
			return nil, fmt.Errorf("--shared-dirs: '%s' is not a directory inside the repository (e.g. public/uploads)", d)
		}
		seen[d] = true
		dirs = append(dirs, d)
	}
	if len(dirs) > 10 {
		return nil, fmt.Errorf("--shared-dirs: at most 10 directories")
	}
	return dirs, nil
}

// switchArg is what --switch takes: bluegreen or recreate.
func switchArg(v string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "bluegreen", "blue-green", "blue/green":
		return "bluegreen", nil
	case "recreate", "stop-start", "stop-then-start":
		return "recreate", nil
	}
	return "", fmt.Errorf("--switch must be bluegreen (the new release starts beside the one serving) or recreate (the one serving stops first)")
}

// deployRunCommit is the COMMIT cell of a deploy run: the short hash of the
// release's commit and its title, cut to the column; "—" for a run that did not
// go live or a server that does not say.
func deployRunCommit(run map[string]interface{}) string {
	commit, _ := run["commit"].(string)
	if commit == "" {
		return "—"
	}
	if len(commit) > 7 {
		commit = commit[:7]
	}
	if subject, _ := run["subject"].(string); strings.TrimSpace(subject) != "" {
		return commit + " " + truncate(strings.TrimSpace(subject), 48)
	}
	return commit
}

// appSharedSummary is the "Shared dirs" line of apps show: the list, or nothing
// for a server that does not report it.
func appSharedSummary(app map[string]interface{}) (string, bool) {
	raw, ok := app["shared_dirs"]
	if !ok {
		return "", false
	}
	var dirs []string
	switch v := raw.(type) {
	case []interface{}:
		for _, d := range v {
			if s, ok := d.(string); ok && s != "" {
				dirs = append(dirs, s)
			}
		}
	case string:
		for _, d := range strings.Split(v, ",") {
			if d = strings.TrimSpace(d); d != "" {
				dirs = append(dirs, d)
			}
		}
	default:
		return "", false
	}
	if len(dirs) == 0 {
		return "only what the type shares", true
	}
	return strings.Join(dirs, ", ") + " (and what the type shares)", true
}

var appsCloneCmd = &cobra.Command{
	Use:   "clone <app>",
	Short: "Clone an app into an app of its own on another domain",
	Long: `Copy an app as an app of its own on another domain — a staging copy, a demo
("cipi app clone" on the host).

A Laravel app gets the .env without its secrets, Octane, Reverb, search and
the shared directories, and a copy of its database. A custom app (Cipi 5.26.0+
/ cipi/api 1.55+) gets its files and, for each of its databases, one of its
own whose user signs in with the source's password; the lines of the copied
files that name the database (wp-config.php, an .env, a DSN) are pointed at
the clone's. --no-db makes the databases empty.

Node, Laravel Rust, Laravel Go, WordPress and Symfony apps are copied as the
preview of a branch: cipi-cli previews create <app> <branch>.

  cipi-cli apps clone shop --domain staging.shop.example.com --env staging
  cipi-cli apps clone blog --domain demo.blog.example.com --name blogdemo`,
	Example: `  cipi-cli apps clone shop --domain staging.shop.example.com --env staging
  cipi-cli apps clone blog --domain demo.blog.example.com --no-db`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		domain, _ := cmd.Flags().GetString("domain")
		name, _ := cmd.Flags().GetString("name")
		branch, _ := cmd.Flags().GetString("branch")
		env, _ := cmd.Flags().GetString("env")
		noDB, _ := cmd.Flags().GetBool("no-db")
		domain = strings.ToLower(strings.TrimSpace(domain))
		if domain == "" {
			err := fmt.Errorf("--domain is required: the domain the copy answers on")
			output.Error("%s", err)
			return err
		}
		if env != "" {
			if err := validateEnvLabel(env); err != nil {
				output.Error("%s", err)
				return err
			}
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		body := map[string]interface{}{"domain": domain, "with_db": !noDB}
		if v := strings.TrimSpace(name); v != "" {
			body["name"] = v
		}
		if v := strings.TrimSpace(branch); v != "" {
			body["branch"] = v
		}
		if env != "" {
			body["env"] = env
		}

		output.Info("Cloning '%s' to %s...", args[0], domain)
		job, err := client.DoAsyncAndWaitResult("POST", appAPIPath(args[0], "/clone"), body)
		if err != nil {
			output.Error("Failed to clone the app: %s", featureErrorHint(err, appStatusMinAPI, "apps-create"))
			return err
		}
		result, _ := jobResultMap(job)
		if jsonFlag {
			output.PrintJSON(map[string]interface{}{"data": result})
			return nil
		}
		clone := str(result, "app")
		if clone == "—" {
			clone = strings.TrimSpace(name)
		}
		output.Success("Cloned '%s' → '%s'", args[0], clone)
		printAppCreateResult(result)
		printCloneDatabases(result)
		fmt.Println()
		output.Dim.Printf("  Deploy it when ready: cipi-cli deploy %s\n\n", clone)
		return nil
	},
}

// printCloneDatabases says, for a custom app's clone, each database made for
// it and how its user signs in, then what in the copy still names the source's.
func printCloneDatabases(result map[string]interface{}) {
	dbs := sliceVal(result, "databases")
	if len(dbs) > 0 {
		fmt.Println()
		output.Dim.Println("  Databases of the clone")
		for _, d := range dbs {
			m, ok := d.(map[string]interface{})
			if !ok {
				continue
			}
			if of, _ := m["password_of"].(string); of != "" {
				fmt.Printf("    %s — user %s, the password of %s (the copied files keep working)\n", str(m, "name"), str(m, "user"), of)
			} else {
				fmt.Printf("    %s — user %s, password %s (a new one: set it in the clone's files)\n", str(m, "name"), str(m, "user"), str(m, "password"))
			}
		}
	}
	for _, w := range sliceVal(result, "warnings") {
		if s, ok := w.(string); ok && s != "" {
			output.Warn("%s", s)
		}
	}
}

var appsStatusCmd = &cobra.Command{
	Use:     "status <app>",
	Aliases: []string{"health"},
	Short:   "How an app is doing inside: scheduler, processes, data, .env",
	Long: `What the HTTP check of an app cannot see ("cipi app status" on the host,
read from GET /api/apps/{name}/status): the last run of the scheduler and how
it ended, the processes Supervisor runs for the app (queue workers, Horizon,
Reverb, Octane, its own server), the size of its databases and of its Valkey,
and checks on its .env and setup — APP_DEBUG on in production, no APP_KEY, a
queue with no worker, Horizon not running, an SQLite file inside the release.

Measured on request. Requires Cipi 5.26.0+, cipi/api 1.55+ and the apps-view or
health-view ability.

  cipi-cli apps status shop
  cipi-cli prod apps status shop --json`,
	Example: `  cipi-cli apps status shop
  cipi-cli apps status shop --json`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result struct {
			Data map[string]interface{} `json:"data"`
		}
		if err := client.Get(appAPIPath(args[0], "/status"), &result); err != nil {
			output.Error("Failed to read the status of the app: %s", featureErrorHint(err, appStatusMinAPI, "apps-view or health-view"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result)
			return nil
		}
		printAppStatus(args[0], result.Data)
		return nil
	},
}

func schedulerStateLabel(state string) string {
	switch state {
	case "ok":
		return output.Green.Sprint("running on time")
	case "late":
		return output.Yellow.Sprint("late")
	case "failing":
		return output.Red.Sprint("last run failed")
	case "waiting":
		return "no run yet"
	case "off":
		return "off"
	}
	return "not for this app"
}

func statusBytes(v interface{}) string {
	f, ok := v.(float64)
	if !ok {
		return "—"
	}
	switch {
	case f >= 1<<30:
		return fmt.Sprintf("%.1f GB", f/(1<<30))
	case f >= 1<<20:
		return fmt.Sprintf("%.1f MB", f/(1<<20))
	case f >= 1<<10:
		return fmt.Sprintf("%.0f KB", f/(1<<10))
	}
	return fmt.Sprintf("%.0f B", f)
}

func printAppStatus(app string, st map[string]interface{}) {
	output.Header(fmt.Sprintf("Status: %s", app))
	if sched, ok := st["scheduler"].(map[string]interface{}); ok {
		state := str(sched, "state")
		line := schedulerStateLabel(state)
		if age, ok := intVal(sched, "age_seconds"); ok && state != "off" && state != "n/a" {
			line += fmt.Sprintf(" — last run %s ago", formatSeconds(age))
			if exit, ok := intVal(sched, "last_exit"); ok {
				line += fmt.Sprintf(", exit %d", exit)
			}
		}
		output.KeyValue(nil, "Scheduler", line)
	}
	if vk, ok := st["valkey"].(map[string]interface{}); ok {
		if reachable, ok := vk["reachable"].(bool); ok && !reachable {
			output.KeyValue(nil, "Valkey", output.Red.Sprintf("%s, port %s — does not answer", str(vk, "target"), str(vk, "port")))
		} else {
			line := fmt.Sprintf("%s, port %s — %s", str(vk, "target"), str(vk, "port"), statusBytes(vk["used_memory"]))
			if _, ok := vk["maxmemory"].(float64); ok {
				line += " of " + statusBytes(vk["maxmemory"])
			}
			line += ", " + str(vk, "keys") + " keys"
			output.KeyValue(nil, "Valkey", line)
		}
	}
	if procs := sliceVal(st, "processes"); len(procs) > 0 {
		fmt.Println()
		t := output.NewTable("PROCESS", "ROLE", "STATE")
		for _, p := range procs {
			m, ok := p.(map[string]interface{})
			if !ok {
				continue
			}
			state := str(m, "state")
			switch state {
			case "RUNNING":
				state = output.Green.Sprint(state)
			case "FATAL", "EXITED", "BACKOFF":
				state = output.Red.Sprint(state)
			}
			t.Row(str(m, "name"), str(m, "role"), state)
		}
		t.Flush()
	}
	if dbs := sliceVal(st, "databases"); len(dbs) > 0 {
		fmt.Println()
		t := output.NewTable("DATABASE", "ENGINE", "SIZE", "TABLES")
		for _, d := range dbs {
			m, ok := d.(map[string]interface{})
			if !ok {
				continue
			}
			t.Row(str(m, "name"), str(m, "engine"), statusBytes(m["bytes"]), str(m, "tables"))
		}
		t.Flush()
	}
	fmt.Println()
	checks := sliceVal(st, "checks")
	if len(checks) == 0 {
		output.Success("Nothing found in the .env or the setup of this app")
	}
	for _, c := range checks {
		m, ok := c.(map[string]interface{})
		if !ok {
			continue
		}
		switch str(m, "level") {
		case "crit":
			output.Red.Printf("  ✗ %s\n", str(m, "message"))
		case "warn":
			output.Warn("%s", str(m, "message"))
		default:
			output.Dim.Printf("  · %s\n", str(m, "message"))
		}
	}
	fmt.Println()
}

func init() {
	appsCloneCmd.Flags().String("domain", "", "The clone's domain (required)")
	appsCloneCmd.Flags().String("name", "", "The clone's name, its user (from the domain when omitted)")
	appsCloneCmd.Flags().String("branch", "", "Laravel apps: the branch the clone deploys (the source's when omitted)")
	appsCloneCmd.Flags().String("env", "", "The clone's environment label, e.g. staging (the source's when omitted)")
	appsCloneCmd.Flags().Bool("no-db", false, "Create the clone's databases empty, without the source's data")

	appsCreateCmd.Flags().String("shared-dirs", "", "Directories kept between releases beyond what the type shares, separated by commas: public/uploads,var/data (Cipi 5.26.0+)")
	appsCreateCmd.Flags().String("switch", "", "Node SSR, Laravel Rust, Laravel Go: bluegreen (default) or recreate — the serving release stops first (Cipi 5.26.0+)")
	appsEditCmd.Flags().String("shared-dirs", "", "Directories kept between releases beyond what the type shares, the whole list (none: only what the type shares)")
	appsEditCmd.Flags().String("switch", "", "Node SSR, Laravel Rust, Laravel Go: bluegreen or recreate")

	appsCmd.AddCommand(appsCloneCmd, appsStatusCmd)
}
