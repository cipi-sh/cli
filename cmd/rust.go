package cmd

import (
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/spf13/cobra"
)

// The Rust toolchain of Laravel Rust apps came with Cipi 5.23.0 and cipi/api
// 1.52 (abilities of the Node family: node-view, node-runtimes-manage,
// node-manage).
const rustMinAPI = "1.52.0"

// rustApp is a Laravel Rust app as GET /api/rust lists it.
type rustApp struct {
	App       string `json:"app"`
	Queue     bool   `json:"queue"`
	Scheduler bool   `json:"scheduler"`
	SSR       bool   `json:"ssr"`
	Reverb    bool   `json:"reverb"`
	Toolchain string `json:"toolchain"`
}

// rustToolchain is a toolchain an app's rust-toolchain.toml pins beside stable.
type rustToolchain struct {
	Name string   `json:"name"`
	Apps []string `json:"apps"`
}

// rustStatus is the data of GET /api/rust.
type rustStatus struct {
	Installed     bool            `json:"installed"`
	Version       *string         `json:"version"`
	Cargo         *string         `json:"cargo"`
	Channel       string          `json:"channel"`
	Root          *string         `json:"root"`
	MinVersion    *string         `json:"min_version"`
	MeetsMinimum  bool            `json:"meets_minimum"`
	Apps          []rustApp       `json:"apps"`
	Toolchains    []rustToolchain `json:"toolchains"`
	ToolchainsMax *int            `json:"toolchains_max"`
}

type rustResponse struct {
	Data rustStatus `json:"data"`
}

// rustAppOptions is what is on for a Laravel Rust app, in a word each.
func rustAppOptions(a rustApp) string {
	on := []string{}
	if a.Queue {
		on = append(on, "queue")
	}
	if a.Scheduler {
		on = append(on, "scheduler")
	}
	if a.SSR {
		on = append(on, "ssr")
	}
	if a.Reverb {
		on = append(on, "reverb")
	}
	if len(on) == 0 {
		return "-"
	}
	return strings.Join(on, ", ")
}

// rustSummary is the first lines of `rust status`: the toolchain and whether
// it is the one Laravel Rust asks for.
func rustSummary(s rustStatus) [][2]string {
	if !s.Installed || s.Version == nil {
		return [][2]string{{"Rust", "not installed — it comes with the first Laravel Rust app, or: cipi-cli rust install"}}
	}
	rows := [][2]string{{"Rust", *s.Version + " (" + firstNonEmpty(s.Channel, "stable") + ")"}}
	if s.Cargo != nil {
		rows = append(rows, [2]string{"cargo", *s.Cargo})
	}
	if s.MinVersion != nil && !s.MeetsMinimum {
		rows = append(rows, [2]string{"Needs", "Rust " + *s.MinVersion + " or later for Laravel Rust: cipi-cli rust update"})
	}
	return rows
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

var rustCmd = &cobra.Command{
	Use:   "rust",
	Short: "The Rust toolchain of Laravel Rust apps",
	Long: `The Rust toolchain Laravel Rust apps are compiled with: one stable Rust
for the server, and the toolchains a repository pins with rust-toolchain.toml
beside it ("cipi rust" on the host).

  cipi-cli rust status          the toolchain, pinned toolchains, the apps
  cipi-cli rust install         stable Rust (it also comes with the first --rust app)
  cipi-cli rust update          the latest stable; apps are rebuilt by their next deploy
  cipi-cli rust prune           remove the pinned toolchains no app builds with
  cipi-cli rust clean <app>     remove an app's build cache

Requires Cipi 5.23.0+ and cipi/api 1.52+. status needs the node-view ability,
install, update and prune node-runtimes-manage, clean node-manage. Removing
Rust is a command of the server (sudo cipi rust remove).

` + multiServerTip,
	Example: `  cipi-cli rust status
  cipi-cli prod rust update
  cipi-cli rust clean fast`,
}

var rustStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "The server's Rust, the pinned toolchains and the Laravel Rust apps",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		var result rustResponse
		if err := client.Get("/api/rust", &result); err != nil {
			output.Error("Failed to read the Rust toolchain: %s", featureErrorHint(err, rustMinAPI, "node-view"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(result.Data)
			return nil
		}
		output.Header("Rust")
		for _, row := range rustSummary(result.Data) {
			output.KeyValue(nil, row[0], row[1])
		}
		for _, t := range result.Data.Toolchains {
			who := strings.Join(t.Apps, ", ")
			if who == "" {
				who = "no app builds with it — cipi-cli rust prune"
			}
			output.KeyValue(nil, "Toolchain", t.Name+"  ("+who+")")
		}
		fmt.Println()
		if len(result.Data.Apps) == 0 {
			output.Dim.Println("  No Laravel Rust app on this server")
			fmt.Println()
			return nil
		}
		t := output.NewTable("APP", "TOOLCHAIN", "ON")
		for _, a := range result.Data.Apps {
			t.Row(a.App, firstNonEmpty(a.Toolchain, "stable"), rustAppOptions(a))
		}
		t.Flush()
		fmt.Println()
		return nil
	},
}

// rustJob is install, update and prune: a POST that queues a job.
func rustJob(action, doing, done string) *cobra.Command {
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
			if err := client.DoAsyncAndWait("POST", "/api/rust/"+action, nil); err != nil {
				output.Error("rust %s failed: %s", action, featureErrorHint(err, rustMinAPI, "node-runtimes-manage"))
				return err
			}
			output.Success("%s", done)
			fmt.Println()
			return nil
		},
	}
}

var rustCleanCmd = &cobra.Command{
	Use:   "clean <app>",
	Short: "Remove a Laravel Rust app's build cache (async job)",
	Long: `Remove what a build keeps between deploys for one app: cargo's target
directory and its registry cache. Gigabytes, after a while. The next deploy
compiles every crate again.

  cipi-cli rust clean fast`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		client, err := mustClient()
		if err != nil {
			return err
		}
		output.Info("Removing the build cache of %s...", args[0])
		if err := client.DoAsyncAndWait("POST", appAPIPath(args[0], "/rust/clean"), nil); err != nil {
			output.Error("rust clean failed: %s", featureErrorHint(err, rustMinAPI, "node-manage"))
			return err
		}
		output.Success("Build cache of %s removed — the next deploy compiles from the start", args[0])
		fmt.Println()
		return nil
	},
}

func init() {
	rustCmd.AddCommand(
		rustStatusCmd,
		rustJob("install", "Installing Rust (stable)", "Rust installed"),
		rustJob("update", "Updating Rust", "Rust is up to date — each app is rebuilt by its next deploy"),
		rustJob("prune", "Removing unused toolchains", "Toolchains no app builds with are removed"),
		rustCleanCmd,
	)
	rootCmd.AddCommand(rustCmd)
}
