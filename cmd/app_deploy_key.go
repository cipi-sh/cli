package cmd

import (
	"errors"
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/api"
	"github.com/spf13/cobra"
)

// The deploy key of an app came with Cipi 5.34.0 and cipi/api 1.62: read it,
// make a new one — with the Git provider, or without it (--manual).

var appsDeployKeyCmd = &cobra.Command{
	Use:   "deploy-key",
	Short: "The SSH key an app reads its repository with",
	Long: `The deploy key of an application: the SSH key it reads its Git repository with.

  cipi-cli apps deploy-key show myapp                  the key, its fingerprint, where it is
  cipi-cli apps deploy-key show myapp --raw            the key and nothing else
  cipi-cli apps deploy-key regenerate myapp            a new key, put on the repository by Cipi
  cipi-cli apps deploy-key regenerate myapp --manual   a new key you add to the repository yourself

As on the server, "cipi-cli apps deploy-key myapp" shows it and
"cipi-cli apps deploy-key myapp --regenerate [--manual]" makes a new one.

Requires Cipi 5.34.0+ and cipi/api 1.62+. show needs the apps-view or the
deploy-manage token ability, regenerate deploy-manage.`,
	Example: `  cipi-cli apps deploy-key show myapp
  cipi-cli apps deploy-key show myapp --raw | pbcopy
  cipi-cli apps deploy-key regenerate myapp
  cipi-cli prod apps deploy-key regenerate myapp --manual -y`,
	Args: cobra.ArbitraryArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			return cmd.Help()
		}
		if len(args) > 1 {
			err := fmt.Errorf("one app: cipi-cli apps deploy-key show <name>")
			output.Error("%s", err)
			return err
		}
		regenerate, _ := cmd.Flags().GetBool("regenerate")
		manual, _ := cmd.Flags().GetBool("manual")
		if regenerate {
			yes, _ := cmd.Flags().GetBool("yes")
			return deployKeyRegenerate(args[0], manual, yes)
		}
		if manual {
			err := fmt.Errorf("--manual goes with --regenerate")
			output.Error("%s", err)
			return err
		}
		raw, _ := cmd.Flags().GetBool("raw")
		return deployKeyShow(args[0], raw)
	},
}

var appsDeployKeyShowCmd = &cobra.Command{
	Use:   "show <name>",
	Short: "The key, its fingerprint, the repository and whether Cipi put it there",
	Long: `The deploy key of an app: the public key — alone on its line, to be copied —
its fingerprint, the repository it reads, whether Cipi put it on the Git
provider and, when it did not, where to add it.

An app with no repository, or with a public one, needs no key: it says so.

--raw prints the key and nothing else; --json the whole answer.

  cipi-cli apps deploy-key show myapp
  cipi-cli apps deploy-key show myapp --raw`,
	Example: `  cipi-cli apps deploy-key show myapp
  cipi-cli apps deploy-key show myapp --raw
  cipi-cli prod apps deploy-key show myapp --json`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		raw, _ := cmd.Flags().GetBool("raw")
		return deployKeyShow(args[0], raw)
	},
}

var appsDeployKeyRegenerateCmd = &cobra.Command{
	Use:     "regenerate <name>",
	Aliases: []string{"regen", "rotate"},
	Short:   "A new deploy key: the old one stops reading the repository",
	Long: `Make a new deploy key for an app. When the server has a token for the Git
provider, the new key is put on the repository first, checked, and the old
one is taken off: a deploy never finds the repository closed.

When the provider refuses the new key — typically HTTP 404: the saved token
may not manage that repository's deploy keys — nothing changes, and the
command says why. Then either fix the token on the server, or go on without
the provider:

  cipi-cli apps deploy-key regenerate myapp --manual

--manual does not ask the provider at all: the key is made and printed, you
add it to the repository (the command says where), and deploys of the app
fail until you do.

Asks for confirmation on a terminal; without one it needs -y / --yes. It is
refused while a deploy of the app is running.

  cipi-cli apps deploy-key regenerate myapp
  cipi-cli apps deploy-key regenerate myapp --manual -y`,
	Example: `  cipi-cli apps deploy-key regenerate myapp
  cipi-cli prod apps deploy-key regenerate myapp --manual -y`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		manual, _ := cmd.Flags().GetBool("manual")
		yes, _ := cmd.Flags().GetBool("yes")
		return deployKeyRegenerate(args[0], manual, yes)
	},
}

func deployKeyShow(app string, raw bool) error {
	client, err := mustClient()
	if err != nil {
		return err
	}
	key, err := client.DeployKey(app)
	if err != nil {
		output.Error("Failed to read the deploy key: %s", featureErrorHint(err, api.DeployKeyMinAPI, "apps-view or deploy-manage"))
		return err
	}
	if jsonFlag {
		output.PrintJSON(key)
		return nil
	}
	if raw {
		if key.PublicKey == nil || *key.PublicKey == "" {
			err := fmt.Errorf("'%s' has no deploy key", app)
			output.Error("%s", err)
			return err
		}
		fmt.Println(*key.PublicKey)
		return nil
	}
	output.Header("Deploy key of " + app)
	printDeployKey(*key)
	return nil
}

func deployKeyRegenerate(app string, manual, yes bool) error {
	if !yes {
		if !stdinIsTerminal() {
			err := fmt.Errorf("a new deploy key replaces the one '%s' reads its repository with. Add --yes", app)
			output.Error("%s", err)
			return err
		}
		question := fmt.Sprintf("Make a new deploy key for '%s'? The old one stops reading the repository", app)
		if manual {
			question = fmt.Sprintf("Make a new deploy key for '%s' without the Git provider? Deploys fail until you add it to the repository", app)
		}
		if !output.Confirm(question) {
			output.Warn("Aborted")
			return nil
		}
	}

	client, err := mustClient()
	if err != nil {
		return err
	}
	if !jsonFlag {
		output.Info("Making a new deploy key for '%s'...", app)
	}
	key, err := client.RegenerateDeployKey(app, manual)
	if err != nil {
		if api.DeployKeyForgeRefused(err) {
			for _, line := range deployKeyRefusedLines(app, err) {
				line.print()
			}
			return err
		}
		output.Error("Failed to make a new deploy key: %s", featureErrorHint(err, api.DeployKeyMinAPI, "deploy-manage"))
		return err
	}
	if jsonFlag {
		output.PrintJSON(key)
		return nil
	}

	output.Success("New deploy key for '%s'", app)
	printDeployKey(*key)
	for _, line := range deployKeyRegeneratedLines(*key) {
		line.print()
	}
	fmt.Println()
	return nil
}

// reportLine is a line of a report and how it is said: error, warn, info, ok.
type reportLine struct {
	level, text string
}

func (l reportLine) print() {
	switch l.level {
	case "error":
		output.Error("%s", l.text)
	case "warn":
		output.Warn("%s", l.text)
	case "ok":
		output.Success("%s", l.text)
	default:
		output.Info("%s", l.text)
	}
}

// deployKeyRefusedLines is what is said when the Git provider did not take
// the new key: why, that nothing changed, and the way on.
func deployKeyRefusedLines(app string, err error) []reportLine {
	reason := err.Error()
	var apiErr *api.APIError
	if errors.As(err, &apiErr) {
		if apiErr.ErrorText != "" {
			reason = apiErr.ErrorText
		} else if apiErr.Message != "" {
			reason = apiErr.Message
		}
	}
	return []reportLine{
		{"error", reason},
		{"info", fmt.Sprintf("Nothing changed: '%s' still reads the repository with the key it had", app)},
		{"info", fmt.Sprintf("To go on without the Git provider: cipi-cli apps deploy-key regenerate %s --manual", app)},
		{"info", "That makes the key anyway and prints it: you add it to the repository's deploy keys, and deploys fail until you do"},
		{"info", "Or save on the server a token that may manage the repository's deploy keys, and regenerate again"},
	}
}

func strOf(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// deployKeyRows is the key/value report of a deploy key, without the key.
func deployKeyRows(k api.DeployKey) [][2]string {
	var rows [][2]string
	if repo := strOf(k.Repository); repo != "" {
		if b := strOf(k.Branch); b != "" {
			repo += " (" + b + ")"
		}
		rows = append(rows, [2]string{"Repository", repo})
	} else {
		rows = append(rows, [2]string{"Repository", "none"})
	}
	if fp := strOf(k.Fingerprint); fp != "" {
		if t := strOf(k.Type); t != "" {
			fp += " (" + t + ")"
		}
		rows = append(rows, [2]string{"Fingerprint", fp})
	}
	provider := strOf(k.ProviderLabel)
	if provider == "" {
		provider = strOf(k.Provider)
	}
	if provider == "" {
		provider = "the Git provider"
	}
	switch {
	case strOf(k.PublicKey) == "":
		rows = append(rows, [2]string{"Key", "none"})
	case !k.Needed && k.PublicRepository:
		rows = append(rows, [2]string{"On the repository", "not needed: the repository is public"})
	case !k.Needed:
		rows = append(rows, [2]string{"On the repository", "not needed: the app has no repository"})
	case k.Registered:
		put := "yes — Cipi put it on " + provider
		var of []string
		if k.Title != "" {
			of = append(of, k.Title)
		}
		if id := strOf(k.KeyID); id != "" {
			of = append(of, "id "+id)
		}
		if len(of) > 0 {
			put += " (" + strings.Join(of, ", ") + ")"
		}
		rows = append(rows, [2]string{"On the repository", put})
	case k.Token:
		rows = append(rows, [2]string{"On the repository", "not put there by Cipi: add it by hand, or regenerate it (the server has a token for " + provider + ")"})
	default:
		rows = append(rows, [2]string{"On the repository", "not put there by Cipi (the server has no token for " + provider + "): add it by hand"})
	}
	return rows
}

// deployKeyWhere is where to add the key by hand: nothing when Cipi put it
// on the repository, or when no key is needed.
func deployKeyWhere(k api.DeployKey) []string {
	if !k.Needed || k.Registered {
		return nil
	}
	return k.Where
}

func printDeployKey(k api.DeployKey) {
	for _, row := range deployKeyRows(k) {
		output.KeyValue(nil, row[0], row[1])
	}
	if key := strOf(k.PublicKey); key != "" {
		// Alone on its line, from the first column: what is copied.
		fmt.Println()
		fmt.Println(key)
	}
	if where := deployKeyWhere(k); len(where) > 0 {
		fmt.Println()
		output.Dim.Println("  Add it here:")
		for _, line := range where {
			fmt.Printf("    %s\n", line)
		}
	}
	fmt.Println()
}

// deployKeyRegeneratedLines says what a regeneration left to do, or did.
func deployKeyRegeneratedLines(k api.DeployKey) []reportLine {
	var lines []reportLine
	if prev := strOf(k.PreviousFingerprint); prev != "" {
		lines = append(lines, reportLine{"info", "The key before: " + prev})
	}
	if !k.Registered {
		if !k.Needed {
			return lines
		}
		if msg := strOf(k.ForgeError); msg != "" {
			lines = append(lines, reportLine{"warn", msg})
		}
		return append(lines, reportLine{"warn", fmt.Sprintf("Deploys of '%s' fail until the repository has this key: add it where said above", k.App)})
	}
	if k.PreviousRemoved != nil {
		if *k.PreviousRemoved {
			lines = append(lines, reportLine{"info", "The old key is off the repository"})
		} else {
			lines = append(lines, reportLine{"warn", "The old key is still on the repository: remove it from its deploy keys"})
		}
	}
	switch strOf(k.RepositoryAccess) {
	case "ok":
		lines = append(lines, reportLine{"ok", "The repository answers to the new key"})
	case "nobranch":
		lines = append(lines, reportLine{"warn", fmt.Sprintf("The repository answers to the new key, but has no branch %s", dash(strOf(k.Branch)))})
	case "denied":
		msg := "The repository does not answer to the new key"
		if e := strOf(k.RepositoryError); e != "" {
			msg += ": " + e
		}
		lines = append(lines, reportLine{"warn", msg})
	}
	return lines
}

func init() {
	appsDeployKeyCmd.Flags().Bool("regenerate", false, "Make a new key (as: deploy-key regenerate <name>)")
	appsDeployKeyCmd.Flags().Bool("manual", false, "With --regenerate: do not ask the Git provider, the key is added by hand")
	appsDeployKeyCmd.Flags().BoolP("yes", "y", false, "With --regenerate: skip confirmation")
	appsDeployKeyCmd.Flags().Bool("raw", false, "Print the key and nothing else")

	appsDeployKeyShowCmd.Flags().Bool("raw", false, "Print the key and nothing else")

	appsDeployKeyRegenerateCmd.Flags().Bool("manual", false, "Do not ask the Git provider: the key is made, you add it to the repository by hand")
	appsDeployKeyRegenerateCmd.Flags().BoolP("yes", "y", false, "Skip confirmation")

	appsDeployKeyCmd.AddCommand(appsDeployKeyShowCmd, appsDeployKeyRegenerateCmd)
	appsCmd.AddCommand(appsDeployKeyCmd)
}
