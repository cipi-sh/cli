package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/api"
	"github.com/spf13/cobra"
)

// The SBOM of an app (Cipi 5.29.0, cipi/api 1.57.0): what its release is
// made of, read on the server from the files its package managers left in
// it — Composer, Cargo.lock, the Go binary or go.mod, package-lock.json,
// WordPress core, plugins and themes.
const sbomMinAPI = "1.57.0"

var appsSbomCmd = &cobra.Command{
	Use:   "sbom <app>",
	Short: "What an app's release is made of (SBOM: CycloneDX, SPDX)",
	Long: `The Software Bill of Materials of an app (Cipi 5.29.0+, cipi/api 1.57.0+):
every component of its live release — or of one still kept on the server —
read from the files its package managers left in it, never fetched:
Composer (vendor/composer/installed.json, else composer.lock), Cargo.lock
(Laravel Rust), the Go binary or go.mod (Laravel Go), package-lock.json,
WordPress core, plugins and themes.

Without -o the components are listed; with -o the document is written to a
file: CycloneDX 1.6 by default (what Dependency-Track, OSV-Scanner and Grype
read), SPDX 2.3 with --format=spdx.

  cipi-cli apps sbom shop
  cipi-cli apps sbom shop -o shop.cdx.json
  cipi-cli apps sbom shop --format=spdx --dev -o shop.spdx.json
  cipi-cli apps sbom shop --release=20261209101500 -o before.cdx.json
  osv-scanner scan --sbom=shop.cdx.json`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		format, _ := cmd.Flags().GetString("format")
		dev, _ := cmd.Flags().GetBool("dev")
		release, _ := cmd.Flags().GetString("release")
		out, _ := cmd.Flags().GetString("output")
		if format == "" {
			format = "summary"
			if out != "" {
				format = "cyclonedx"
			}
		}
		path, err := api.SbomPath(args[0], format, dev, release)
		if err != nil {
			output.Error("%s", err)
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		raw, err := client.GetRaw(path)
		if err != nil {
			output.Error("Failed to read the SBOM: %s", featureErrorHint(err, sbomMinAPI, "apps-view"))
			return err
		}
		if out != "" {
			if err := os.WriteFile(out, raw, 0644); err != nil {
				output.Error("Cannot write %s: %s", out, err)
				return err
			}
			output.Success("SBOM of '%s' (%s) written to %s", args[0], format, out)
			return nil
		}
		if jsonFlag || format != "summary" {
			var v interface{}
			if err := json.Unmarshal(raw, &v); err != nil {
				return fmt.Errorf("parsing the SBOM: %w", err)
			}
			output.PrintJSON(v)
			return nil
		}
		var res struct {
			Data api.SbomSummary `json:"data"`
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			return fmt.Errorf("parsing the SBOM: %w", err)
		}
		printSbomSummary(res.Data)
		return nil
	},
}

func printSbomSummary(s api.SbomSummary) {
	title := fmt.Sprintf("SBOM: %s, release %s", s.App, s.Release)
	if len(s.Commit) >= 12 {
		title += " (" + s.Commit[:12] + ")"
	}
	output.Header(title)
	byEco := map[string][]api.SbomComponent{}
	for _, c := range s.Components {
		byEco[c.Ecosystem] = append(byEco[c.Ecosystem], c)
	}
	for _, eco := range []string{"composer", "cargo", "go", "npm", "wordpress"} {
		cs := byEco[eco]
		if len(cs) == 0 {
			continue
		}
		sort.Slice(cs, func(i, j int) bool { return strings.ToLower(cs[i].FullName()) < strings.ToLower(cs[j].FullName()) })
		fmt.Println()
		t := output.NewTable(strings.ToUpper(eco), "VERSION", "LICENSE", "")
		for _, c := range cs {
			lic := strings.Join(c.Licenses, " OR ")
			if lic == "" {
				lic = "-"
			}
			dev := ""
			if c.Dev {
				dev = "dev"
			}
			t.Row(c.FullName(), c.Version, lic, dev)
		}
		t.Flush()
	}
	fmt.Println()
	if s.Total == 0 {
		fmt.Println("  No dependency manifest found in the release.")
	} else {
		var parts []string
		for _, eco := range []string{"composer", "cargo", "go", "npm", "wordpress"} {
			if n := s.Counts[eco]; n > 0 {
				parts = append(parts, fmt.Sprintf("%s %d", eco, n))
			}
		}
		fmt.Printf("  %d component(s) — %s\n", s.Total, strings.Join(parts, ", "))
	}
	if len(s.Sources) > 0 {
		fmt.Printf("  Read from: %s\n", strings.Join(s.Sources, ", "))
	}
	for _, w := range s.Warnings {
		output.Warn("%s", w)
	}
	fmt.Println("  The document: -o <file> (CycloneDX), --format=spdx -o <file> (SPDX)")
	fmt.Println()
}

func init() {
	appsSbomCmd.Flags().String("format", "", "summary (the default on screen), cyclonedx (the default with -o) or spdx")
	appsSbomCmd.Flags().Bool("dev", false, "Development dependencies too")
	appsSbomCmd.Flags().String("release", "", "A release kept on the server (default: the live one)")
	appsSbomCmd.Flags().StringP("output", "o", "", "Write the document to this file")
	appsCmd.AddCommand(appsSbomCmd)
}
