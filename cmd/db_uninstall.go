package cmd

import (
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/api"
	"github.com/spf13/cobra"
)

// A database server uninstalled from here came with Cipi 5.34.0 and cipi/api
// 1.62: replaced by the other server of port 3306, or removed — for a machine
// whose apps read their database elsewhere (RDS).

var dbUninstallCmd = &cobra.Command{
	Use:   "uninstall <engine>",
	Short: "Replace a database server with the other one, or remove it (mariadb|mysql|pgsql)",
	Long: `Uninstall a database server from the selected server (async job). Two ways:

  replace   MariaDB with MySQL, or MySQL with MariaDB (--switch). Only on a
            server with no databases and no apps on port 3306: data is not
            converted.
  remove    no such server on the machine any more (--remove) — for apps that
            read their database elsewhere, like RDS. A last dump of every
            database is kept, the data directory is moved aside (not deleted)
            and the command-line clients stay.

The name is the server that runs: mariadb or mysql for port 3306, pgsql.

On a terminal, without --switch or --remove, the plan is shown and you choose
between the two (or neither). --plan only shows it. Without a terminal nothing
is ever implicit: --switch or --remove, with --yes.

A removal is refused while the .env of an app still reads this server, unless
--force (on a terminal you are asked, with the names of the apps): those apps
stop working. --no-dump skips the last dump — needed when the server does not
answer any more.

Requires Cipi 5.34.0+, cipi/api 1.62+ and the dbs-manage ability.

  cipi-cli db uninstall mariadb --plan
  cipi-cli db uninstall mariadb
  cipi-cli db uninstall mariadb --remove --yes
  cipi-cli db uninstall mariadb --switch --yes`,
	Example: `  cipi-cli db uninstall mariadb --plan
  cipi-cli db uninstall mariadb
  cipi-cli prod db uninstall mariadb --remove --yes
  cipi-cli db uninstall mysql --switch --yes
  cipi-cli db uninstall pgsql --remove --force --no-dump --yes`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		engine := args[0]
		var opts dbUninstallOptions
		planOnly, _ := cmd.Flags().GetBool("plan")
		opts.Switch, _ = cmd.Flags().GetBool("switch")
		opts.Remove, _ = cmd.Flags().GetBool("remove")
		opts.Force, _ = cmd.Flags().GetBool("force")
		opts.NoDump, _ = cmd.Flags().GetBool("no-dump")
		opts.Yes, _ = cmd.Flags().GetBool("yes")

		path, err := api.DbUninstallPath(engine)
		if err == nil {
			err = opts.check(planOnly, stdinIsTerminal())
		}
		if err != nil {
			output.Error("%s", err)
			return err
		}

		client, err := mustClient()
		if err != nil {
			return err
		}
		readPlan := func() (*api.DbUninstallPlan, error) {
			plan, err := client.DbUninstallPlan(engine)
			if err != nil {
				output.Error("Failed to read the plan: %s", featureErrorHint(err, api.DbUninstallMinAPI, "dbs-manage"))
			}
			return plan, err
		}

		if planOnly {
			plan, err := readPlan()
			if err != nil {
				return err
			}
			if jsonFlag {
				output.PrintJSON(plan)
				return nil
			}
			printDbUninstallPlan(*plan)
			return nil
		}

		decision, err := opts.decide(stdinIsTerminal(), readPlan, terminalAsker{})
		if err != nil {
			return err
		}
		if decision.Action == "" {
			output.Warn("Aborted: nothing changed")
			return nil
		}
		body, err := api.DbUninstallBody(decision.Action, decision.Force, decision.NoDump)
		if err != nil {
			output.Error("%s", err)
			return err
		}

		if decision.Action == api.DbUninstallSwitch {
			output.Info("Replacing the database server '%s'...", engine)
		} else {
			output.Info("Removing the database server '%s'...", engine)
		}
		// A removal dumps every database first: the panel gives it two
		// hours, as it gives a deploy. A replacement is a job like any other.
		wait := api.JobWait
		if decision.Action != api.DbUninstallSwitch {
			wait = api.DeployJobWait
		}
		job, err := client.DoAsyncAndWaitResultFor("POST", path, body, wait)
		if err != nil {
			output.Error("Uninstall failed: %s", featureErrorHint(err, api.DbUninstallMinAPI, "dbs-manage"))
			return err
		}

		result, ok := api.DbUninstallResultOf(job)
		if jsonFlag {
			var data interface{}
			if job != nil {
				data = job.Result
			}
			output.PrintJSON(map[string]interface{}{"data": data})
			return nil
		}
		if !ok {
			// The job ended well and says no more: what was asked is done.
			output.Success("Database server '%s': %s done", engine, decision.Action)
			if job != nil && job.Output != "" {
				printCLIOutput(job.Output)
			}
			fmt.Println()
			return nil
		}
		for _, line := range dbUninstallResultLines(*result) {
			line.print()
		}
		for _, row := range dbUninstallResultRows(*result) {
			output.KeyValue(nil, row[0], row[1])
		}
		fmt.Println()
		return nil
	},
}

// dbUninstallOptions are the flags of db uninstall.
type dbUninstallOptions struct {
	Switch, Remove, Force, NoDump, Yes bool
}

// dbUninstallDecision is what is sent: Action "" when the person said no.
type dbUninstallDecision struct {
	Action        string
	Force, NoDump bool
}

// check refuses what cannot be meant, before anything is read or asked.
func (o dbUninstallOptions) check(planOnly, terminal bool) error {
	switch {
	case o.Switch && o.Remove:
		return fmt.Errorf("--switch or --remove, not both")
	case planOnly && (o.Switch || o.Remove):
		return fmt.Errorf("--plan only shows what would happen: without --switch or --remove")
	case planOnly:
		return nil
	case o.Switch && (o.Force || o.NoDump):
		return fmt.Errorf("--force and --no-dump are of a removal: a server is replaced only when it has no databases")
	case terminal || o.Yes && (o.Switch || o.Remove):
		return nil
	case o.Remove:
		return fmt.Errorf("removing a database server is never implicit: a last dump is kept and its data directory moved aside, the apps that read it stop working. Add --yes")
	case o.Switch:
		return fmt.Errorf("replacing a database server is never implicit. Add --yes")
	}
	return fmt.Errorf("nobody is here to choose: --switch (replace it with the other server of port 3306) or --remove, with --yes. --plan shows what each would do")
}

// asker is who answers on a terminal: replaced in tests.
type asker interface {
	// choose returns the number typed, from 1, or 0 for none of them.
	choose(question string, options []string) int
	confirm(question string) bool
}

type terminalAsker struct{}

func (terminalAsker) choose(question string, options []string) int {
	for i, o := range options {
		fmt.Printf("    %d) %s\n", i+1, o)
	}
	fmt.Println()
	answer := output.ReadInput(fmt.Sprintf("%s [1-%d]", question, len(options)))
	for i := range options {
		if answer == fmt.Sprint(i+1) {
			return i + 1
		}
	}
	return 0
}

func (terminalAsker) confirm(question string) bool {
	return output.Confirm(question)
}

// decide turns the flags, and on a terminal the answers, into what is sent.
// With --yes nothing is read nor asked: the server refuses what needs more
// (--force, --no-dump) and says so. check has run before.
func (o dbUninstallOptions) decide(terminal bool, readPlan func() (*api.DbUninstallPlan, error), ask asker) (dbUninstallDecision, error) {
	none := dbUninstallDecision{}
	d := dbUninstallDecision{Force: o.Force, NoDump: o.NoDump}
	switch {
	case o.Switch:
		d.Action = api.DbUninstallSwitch
	case o.Remove:
		d.Action = api.DbUninstallRemove
	}
	if o.Yes && d.Action != "" {
		return d, nil
	}
	if !terminal {
		return none, fmt.Errorf("nothing is implicit without a terminal")
	}

	plan, err := readPlan()
	if err != nil {
		return none, err
	}
	printDbUninstallPlan(*plan)
	label := dbServerLabel(plan.Label, plan.Server, plan.Engine)

	if d.Action == "" {
		// The choice is the consent: nothing else is asked for what it says.
		var options, actions []string
		if plan.CanSwitch() {
			options = append(options, fmt.Sprintf("Replace %s with %s", label, dbServerLabel(plan.Switch.Label, plan.Switch.To, "")))
			actions = append(actions, api.DbUninstallSwitch)
		}
		options = append(options, fmt.Sprintf("Remove %s: %s", label, dbUninstallAfter(plan.Remove)), "Cancel")
		actions = append(actions, api.DbUninstallRemove, "")
		n := ask.choose("What to do", options)
		if n == 0 {
			return none, nil
		}
		d.Action = actions[n-1]
		if d.Action == "" {
			return none, nil
		}
	} else {
		question := fmt.Sprintf("Remove %s from this server?", label)
		if d.Action == api.DbUninstallSwitch {
			if !plan.CanSwitch() {
				err := fmt.Errorf("%s cannot be replaced here: %s", label, dbUninstallSwitchWhyNot(*plan))
				output.Error("%s", err)
				return none, err
			}
			question = fmt.Sprintf("Replace %s with %s?", label, dbServerLabel(plan.Switch.Label, plan.Switch.To, ""))
		}
		if !ask.confirm(question) {
			return none, nil
		}
	}
	if d.Action == api.DbUninstallSwitch {
		return dbUninstallDecision{Action: d.Action}, nil
	}

	// A removal: what it breaks is asked for by name, what it cannot keep too.
	if plan.Remove.NeedsForce && !d.Force {
		apps := strings.Join(plan.AppsLocal, ", ")
		if apps == "" {
			apps = "some apps"
		}
		if !ask.confirm(fmt.Sprintf("The .env of %s still reads %s: they stop working without it. Remove it anyway (--force)?", apps, label)) {
			return none, nil
		}
		d.Force = true
	}
	if !plan.Answers && !d.NoDump {
		if !ask.confirm(fmt.Sprintf("%s does not answer: no last dump of its databases can be made. Remove it without one (--no-dump)?", label)) {
			return none, nil
		}
		d.NoDump = true
	}
	return d, nil
}

func dbServerLabel(label, server, engine string) string {
	for _, s := range []string{label, server, engine} {
		if s != "" {
			if known, ok := map[string]string{"mariadb": "MariaDB", "mysql": "MySQL", "pgsql": "PostgreSQL"}[s]; ok {
				return known
			}
			return s
		}
	}
	return "the database server"
}

// dbUninstallAfter says what the machine has after a removal.
func dbUninstallAfter(r api.DbUninstallRemovePlan) string {
	if r.DefaultAfter == nil || *r.DefaultAfter == "" {
		return "no database server on this machine afterwards"
	}
	return fmt.Sprintf("%s is the default engine afterwards", *r.DefaultAfter)
}

func dbUninstallSwitchWhyNot(p api.DbUninstallPlan) string {
	if p.Switch == nil {
		return "only MariaDB and MySQL replace each other"
	}
	return "only on a server with no databases and no apps on port 3306 (data is not converted)"
}

// dbUninstallPlanRows is the key/value report of a plan.
func dbUninstallPlanRows(p api.DbUninstallPlan) [][2]string {
	server := dbServerLabel(p.Label, p.Server, p.Engine) + " (engine " + p.Engine
	if p.Default {
		server += ", the default"
	}
	server += ")"

	databases := "none"
	switch {
	case !p.Answers:
		databases = "unknown — the server does not answer (a removal then needs --no-dump)"
	case len(p.Databases) > 0:
		databases = fmt.Sprintf("%d — %s", len(p.Databases), strings.Join(p.Databases, ", "))
	}

	rows := [][2]string{{"Server", server}, {"Databases", databases}}
	if len(p.AppsLocal) > 0 {
		rows = append(rows, [2]string{"Apps here", strings.Join(p.AppsLocal, ", ") + " — their .env reads this server: they stop working if it is removed"})
	} else {
		rows = append(rows, [2]string{"Apps here", "none — no app's .env reads this server"})
	}
	if len(p.AppsElsewhere) > 0 {
		where := make(map[string]string, len(p.Apps))
		for _, a := range p.Apps {
			where[a.App] = a.Database
		}
		var apps []string
		for _, a := range p.AppsElsewhere {
			if w := where[a]; w != "" && w != "local" {
				a += " (" + w + ")"
			}
			apps = append(apps, a)
		}
		rows = append(rows, [2]string{"Apps elsewhere", strings.Join(apps, ", ")})
	}

	switch {
	case p.CanSwitch():
		rows = append(rows, [2]string{"Replace", "with " + dbServerLabel(p.Switch.Label, p.Switch.To, "") + ": possible (--switch)"})
	default:
		rows = append(rows, [2]string{"Replace", "not possible — " + dbUninstallSwitchWhyNot(p)})
	}

	remove := "a last dump of every database is kept, the data directory is moved aside (--remove)"
	if p.Remove.NeedsForce {
		remove += "; needs --force: apps still read this server"
	}
	rows = append(rows, [2]string{"Remove", remove}, [2]string{"Then", dbUninstallAfter(p.Remove)})
	return rows
}

func printDbUninstallPlan(p api.DbUninstallPlan) {
	output.Header("Uninstall " + dbServerLabel(p.Label, p.Server, p.Engine))
	for _, row := range dbUninstallPlanRows(p) {
		output.KeyValue(nil, row[0], row[1])
	}
	fmt.Println()
}

// dbUninstallResultLines is what the job did, and what it left broken.
func dbUninstallResultLines(r api.DbUninstallResult) []reportLine {
	if r.Action == "switched" {
		return []reportLine{{"ok", fmt.Sprintf("%s replaced with %s", dbServerLabel("", r.From, r.Engine), dbServerLabel("", r.Server, ""))}}
	}
	lines := []reportLine{{"ok", fmt.Sprintf("%s removed from the server", dbServerLabel("", r.Server, r.Engine))}}
	if len(r.AppsLocal) > 0 {
		lines = append(lines, reportLine{"warn", fmt.Sprintf("The .env of %s still reads it: they do not work until it points at another database", strings.Join(r.AppsLocal, ", "))})
	}
	return lines
}

// dbUninstallResultRows: where the dumps are, where the data went, what the
// default engine is now.
func dbUninstallResultRows(r api.DbUninstallResult) [][2]string {
	if r.Action == "switched" {
		return [][2]string{{"Engine", r.Engine}, {"Server", dbServerLabel("", r.Server, "")}}
	}
	var rows [][2]string
	if len(r.Databases) > 0 {
		rows = append(rows, [2]string{"Databases", strings.Join(r.Databases, ", ")})
	}
	if d := strOf(r.Dumps); d != "" {
		rows = append(rows, [2]string{"Dumps", d})
	} else {
		rows = append(rows, [2]string{"Dumps", "none"})
	}
	if d := strOf(r.DataKept); d != "" {
		rows = append(rows, [2]string{"Data kept", d})
	}
	if def := strOf(r.Default); def != "" {
		rows = append(rows, [2]string{"Default engine", def})
	} else {
		rows = append(rows, [2]string{"Default engine", "none — no database server on this machine"})
	}
	return rows
}

func init() {
	dbUninstallCmd.Flags().Bool("plan", false, "Only show what would happen")
	dbUninstallCmd.Flags().Bool("switch", false, "Replace it with the other server of port 3306 (MariaDB ↔ MySQL)")
	dbUninstallCmd.Flags().Bool("remove", false, "Remove it: no such server on the machine any more")
	dbUninstallCmd.Flags().Bool("force", false, "With --remove: even if the .env of an app still reads this server")
	dbUninstallCmd.Flags().Bool("no-dump", false, "With --remove: without a last dump of every database")
	dbUninstallCmd.Flags().BoolP("yes", "y", false, "Skip confirmation (required without a terminal)")
	dbUninstallCmd.ValidArgs = []string{"mariadb", "mysql", "pgsql"}

	dbCmd.AddCommand(dbUninstallCmd)
}
