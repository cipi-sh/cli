package cmd

import (
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

// The Go of Laravel Go apps came with Cipi 5.25.0 and cipi/api 1.54
// (abilities of the Node family: node-view, node-runtimes-manage, node-manage).
const goMinAPI = "1.54.0"

// goApp is a Laravel Go app as GET /api/go lists it.
type goApp struct {
	App       string  `json:"app"`
	Queue     bool    `json:"queue"`
	Scheduler bool    `json:"scheduler"`
	SSR       bool    `json:"ssr"`
	SSRPort   *int    `json:"ssr_port"`
	Reverb    bool    `json:"reverb"`
	Main      string  `json:"main"`
	BuiltWith *string `json:"built_with"`
}

// goStatus is the data of GET /api/go.
type goStatus struct {
	Installed    bool    `json:"installed"`
	Version      *string `json:"version"`
	Channel      string  `json:"channel"`
	Root         *string `json:"root"`
	MinVersion   *string `json:"min_version"`
	MeetsMinimum bool    `json:"meets_minimum"`
	Apps         []goApp `json:"apps"`
}

type goResponse struct {
	Data goStatus `json:"data"`
}

// goAppOptions is what is on for a Laravel Go app, in a word each; SSR with
// the port of the app's own SSR server.
func goAppOptions(a goApp) string {
	on := []string{}
	if a.Queue {
		on = append(on, "queue")
	}
	if a.Scheduler {
		on = append(on, "scheduler")
	}
	if a.SSR {
		if a.SSRPort != nil {
			on = append(on, fmt.Sprintf("ssr :%d", *a.SSRPort))
		} else {
			on = append(on, "ssr")
		}
	}
	if a.Reverb {
		on = append(on, "reverb")
	}
	if len(on) == 0 {
		return "-"
	}
	return strings.Join(on, ", ")
}

// goAppBuiltWith is the Go a Laravel Go app runs on: the one its binary was
// built with, marked when it is not the server's (its go.mod asks for it, or
// the server's has changed since).
func goAppBuiltWith(a goApp, server *string) string {
	if a.BuiltWith == nil || *a.BuiltWith == "" {
		return "not deployed yet"
	}
	if server != nil && *server != *a.BuiltWith {
		return *a.BuiltWith + " (its own)"
	}
	return *a.BuiltWith
}

// goSummary is the first lines of `go status`: the server's Go and whether it
// is the one Laravel Go asks for.
func goSummary(s goStatus) [][2]string {
	if !s.Installed || s.Version == nil {
		return [][2]string{{"Go", "not installed — it comes with the first Laravel Go app, or: cipi-cli go install"}}
	}
	rows := [][2]string{{"Go", *s.Version + " (" + firstNonEmpty(s.Channel, "stable") + ")"}}
	if s.MinVersion != nil && !s.MeetsMinimum {
		rows = append(rows, [2]string{"Needs", "Go " + *s.MinVersion + " or later for Laravel Go: cipi-cli go update"})
	}
	return rows
}

var goCmd = &cobra.Command{
	Use:   "go",
	Short: "The Go of Laravel Go apps",
	Long: `The Go that Laravel Go apps are compiled with: the latest stable release
for the server ("cipi go" on the host). A go.mod that asks for a newer Go is
followed by the go command itself, in that app's own cache: status says which
Go each app's binary was built with.

  cipi-cli go status          the server's Go, the apps and the Go each runs on
  cipi-cli go install         the latest stable (it also comes with the first --go app)
  cipi-cli go update          the latest stable; apps are rebuilt by their next deploy
  cipi-cli go clean <app>     remove an app's module cache and build cache

Requires Cipi 5.25.0+ and cipi/api 1.54+. status needs the node-view ability,
install and update node-runtimes-manage, clean node-manage. Removing Go is a
command of the server (sudo cipi go remove).

` + multiServerTip,
	Example: `  cipi-cli go status
  cipi-cli prod go update
  cipi-cli go clean gopher`,
}

var goStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "The server's Go and the Laravel Go apps",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result goResponse
		if err := client.Get("/api/go", &result); err != nil {
			output.Error("Failed to read the server's Go: %s", featureErrorHint(err, goMinAPI, "node-view"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		output.Header("Go")
		for _, row := range goSummary(result.Data) {
			output.KeyValue(nil, row[0], row[1])
		}
		fmt.Println()
		if len(result.Data.Apps) == 0 {
			output.Dim.Println("  No Laravel Go app on this server")
			fmt.Println()
			return nil
		}
		t := output.NewTable("APP", "RUNS ON GO", "MAIN", "ON")
		for _, a := range result.Data.Apps {
			t.Row(a.App, goAppBuiltWith(a, result.Data.Version), firstNonEmpty(a.Main, "."), goAppOptions(a))
		}
		t.Flush()
		fmt.Println()
		return nil
	},
}

// goJob is install and update: a POST that queues a job.
func goJob(action, doing, done string) *cobra.Command {
	return &cobra.Command{
		Use:   action,
		Short: doing + " (async job)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			client, err := mustClient()
			if err != nil {
				return err
			}
			output.Info("%s...", doing)
			if err := client.DoAsyncAndWait("POST", "/api/go/"+action, nil); err != nil {
				output.Error("go %s failed: %s", action, featureErrorHint(err, goMinAPI, "node-runtimes-manage"))
				return err
			}
			output.Success("%s", done)
			fmt.Println()
			return nil
		},
	}
}

var goCleanCmd = &cobra.Command{
	Use:   "clean <app>",
	Short: "Remove a Laravel Go app's module cache and build cache (async job)",
	Long: `Remove what a build keeps between deploys for one app: Go's module cache
and build cache. The next deploy downloads and compiles from the start.

  cipi-cli go clean gopher`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		output.Info("Removing the caches of %s...", args[0])
		if err := client.DoAsyncAndWait("POST", appAPIPath(args[0], "/go/clean"), nil); err != nil {
			output.Error("go clean failed: %s", featureErrorHint(err, goMinAPI, "node-manage"))
			return err
		}
		output.Success("Caches of %s removed — the next deploy compiles from the start", args[0])
		fmt.Println()
		return nil
	},
}

func init() {
	goCmd.AddCommand(
		goStatusCmd,
		goJob("install", "Installing Go (latest stable)", "Go installed"),
		goJob("update", "Updating Go", "Go is up to date — each app is rebuilt by its next deploy"),
		goCleanCmd,
	)
	rootCmd.AddCommand(goCmd)
}
