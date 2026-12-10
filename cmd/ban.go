package cmd

import (
	"fmt"
	"strings"

	"github.com/cipi-sh/cli/internal/output"
	"github.com/cipi-sh/cli/pkg/api"
	"github.com/spf13/cobra"
)

// banCmd follows `sudo cipi ban` on the server: who is banned, where one
// address is banned and until when, and lifting its bans — every one, or
// one source (a jail such as recidive, or crowdsec).
var banCmd = &cobra.Command{
	Use:   "ban",
	Short: "Banned addresses (fail2ban, CrowdSec): list, check one, lift one ban or all",
	Long: `The addresses fail2ban and CrowdSec keep out, as sudo cipi ban shows them.

A source is a fail2ban jail, or crowdsec:

  sshd                          failed SSH logins
  recidive (repeat offenders)   banned again and again within a day: out for a week
  any other jail fail2ban runs
  crowdsec                      CrowdSec's decisions

  cipi-cli ban list [--from=recidive]
  cipi-cli ban check 203.0.113.7
  cipi-cli ban lift 203.0.113.7 --from=recidive     that ban only
  cipi-cli ban lift 203.0.113.7                     every ban of the address

check and lift --from need cipi/api ` + api.BansMinAPI + ` (Cipi 5.31.0). Abilities:
firewall-view to read, firewall-manage to lift.`,
}

var banListCmd = &cobra.Command{
	Use:   "list",
	Short: "Who is banned, by jail, with what is left of each ban",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		from, _ := cmd.Flags().GetString("from")
		if from != "" && !api.BanSourceOK(from) {
			return fmt.Errorf("--from is a jail (sshd, recidive) or crowdsec, not %q", from)
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		var res struct {
			Data struct {
				Fail2ban struct {
					Running bool          `json:"running"`
					Jails   []api.BanJail `json:"jails"`
				} `json:"fail2ban"`
				CrowdSec struct {
					Running   bool              `json:"running"`
					Decisions []api.BanDecision `json:"decisions"`
				} `json:"crowdsec"`
			} `json:"data"`
		}
		if err := client.Get("/api/firewall", &res); err != nil {
			output.Error("Failed to read the bans: %s", featureErrorHint(err, "1.44.0", "firewall-view"))
			return err
		}
		jails := res.Data.Fail2ban.Jails
		decisions := res.Data.CrowdSec.Decisions
		if from != "" {
			var only []api.BanJail
			for _, j := range jails {
				if j.Jail == from {
					only = append(only, j)
				}
			}
			jails = only
			if from != "crowdsec" {
				decisions = nil
			}
			if from != "crowdsec" && len(only) == 0 {
				return fmt.Errorf("no jail %q on the server", from)
			}
			if from == "crowdsec" {
				jails = nil
			}
		}
		if jsonFlag {
			output.PrintJSON(map[string]interface{}{"jails": jails, "crowdsec_decisions": decisions})
			return nil
		}
		output.Header("Banned addresses")
		found := false
		for _, j := range jails {
			if len(j.Banned) == 0 && len(j.Bans) == 0 {
				continue
			}
			found = true
			fmt.Printf("\n  fail2ban:%s\n", api.BanJailLabel(j.Jail))
			if len(j.Bans) > 0 {
				for _, b := range j.Bans {
					fmt.Printf("    %-40s %s\n", b.IP, b.BanLeft())
				}
			} else {
				for _, ip := range j.Banned {
					fmt.Printf("    %s\n", ip)
				}
			}
		}
		if len(decisions) > 0 {
			found = true
			fmt.Printf("\n  crowdsec\n")
			for _, d := range decisions {
				left := ""
				if d.Duration != "" {
					left = ", " + d.Duration + " left"
				}
				fmt.Printf("    %-40s %s%s\n", d.IP, d.Reason, left)
			}
		}
		if !found {
			output.Success("Nobody is banned")
		}
		fmt.Println()
		return nil
	},
}

var banCheckCmd = &cobra.Command{
	Use:   "check <ip>",
	Short: "Where one address is banned now, and until when",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ip := strings.TrimSpace(args[0])
		if !api.BanAddressOK(ip, false) {
			return fmt.Errorf("not an IP address: %s", ip)
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		var res struct {
			Data api.BanCheck `json:"data"`
		}
		if err := client.Get(api.BanCheckPath(ip), &res); err != nil {
			output.Error("Failed to check %s: %s", ip, featureErrorHint(err, api.BansMinAPI, "firewall-view"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(res.Data)
			return nil
		}
		c := res.Data
		if !c.Banned {
			output.Success("%s is not banned", ip)
			return nil
		}
		output.Header(ip + " is banned")
		first := ""
		for _, b := range c.Bans {
			if b.Source == "crowdsec" {
				left := ""
				if b.Duration != "" {
					left = ", " + b.Duration + " left"
				}
				fmt.Printf("  crowdsec  %s%s\n", b.Reason, left)
				if first == "" {
					first = "crowdsec"
				}
				continue
			}
			line := "  fail2ban:" + api.BanJailLabel(b.Jail)
			if l := b.BanLeft(); l != "" {
				line += "  " + l
				if b.Until != nil && !b.Permanent {
					line += " (until " + *b.Until + ")"
				}
			}
			fmt.Println(line)
			if first == "" {
				first = b.Jail
			}
		}
		fmt.Printf("\n  Lift them all: cipi-cli ban lift %s · one: cipi-cli ban lift %s --from=%s\n\n", ip, ip, first)
		return nil
	},
}

var banLiftCmd = &cobra.Command{
	Use:     "lift <ip>",
	Aliases: []string{"unban"},
	Short:   "Lift every ban of an address, or one source with --from (recidive, sshd, crowdsec)",
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		ip := strings.TrimSpace(args[0])
		from, _ := cmd.Flags().GetString("from")
		body, err := api.BanLiftBody(ip, strings.TrimSpace(from))
		if err != nil {
			return err
		}
		client, err := mustClient()
		if err != nil {
			return err
		}
		var res struct {
			Message string `json:"message"`
		}
		minAPI := "1.44.0"
		if from != "" {
			minAPI = api.BansMinAPI
		}
		if err := client.Delete("/api/firewall/bans", body, &res); err != nil {
			output.Error("Not lifted: %s", featureErrorHint(err, minAPI, "firewall-manage"))
			return err
		}
		if jsonFlag {
			output.PrintJSON(res)
			return nil
		}
		lines := cliOutputLines(res.Message)
		if len(lines) == 0 {
			output.Success("Ban lifted: %s", ip)
		}
		for _, line := range lines {
			fmt.Println("  " + strings.TrimSpace(line))
		}
		fmt.Println()
		return nil
	},
}

func init() {
	banListCmd.Flags().String("from", "", "One source: a jail (sshd, recidive) or crowdsec")
	banLiftCmd.Flags().String("from", "", "One source only: a jail (sshd, recidive, …) or crowdsec; left out, every ban")
	banCmd.AddCommand(banListCmd, banCheckCmd, banLiftCmd)
	rootCmd.AddCommand(banCmd)
}
