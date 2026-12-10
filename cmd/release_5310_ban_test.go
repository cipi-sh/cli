package cmd

import (
	"reflect"
	"strings"
	"testing"
)

// Cipi 5.31.0 / cipi/api 1.59: one ban lifted at a time (recidive, sshd,
// crowdsec), and where an address is banned. unban is lift.

func TestBanCommands(t *testing.T) {
	var subs []string
	for _, c := range banCmd.Commands() {
		subs = append(subs, c.Name())
	}
	if !reflect.DeepEqual(subs, []string{"check", "lift", "list"}) {
		t.Errorf("subcommands: %v", subs)
	}
	if !reflect.DeepEqual(banLiftCmd.Aliases, []string{"unban"}) {
		t.Errorf("unban is lift: %v", banLiftCmd.Aliases)
	}
	for _, c := range []string{"lift", "list"} {
		cmd, _, err := banCmd.Find([]string{c})
		if err != nil || cmd.Flags().Lookup("from") == nil {
			t.Errorf("ban %s has no --from", c)
		}
	}
	found := false
	for _, c := range rootCmd.Commands() {
		found = found || c == banCmd
	}
	if !found {
		t.Error("ban is not a command of cipi-cli")
	}
	for _, s := range []string{"recidive (repeat offenders", "--from=recidive", "firewall-manage"} {
		if !strings.Contains(banCmd.Long, s) {
			t.Errorf("the help does not say %q", s)
		}
	}
}

func TestBanLiftRefusesBeforeSending(t *testing.T) {
	for _, c := range [][2]string{{"203.0.113.0/24", "recidive"}, {"203.0.113.7", "rec;id"}, {"1.2.3.4;id", ""}} {
		banLiftCmd.Flags().Set("from", c[1])
		if err := banLiftCmd.RunE(banLiftCmd, []string{c[0]}); err == nil || strings.Contains(err.Error(), "config") {
			t.Errorf("%v: %v", c, err)
		}
	}
	banLiftCmd.Flags().Set("from", "")
	if err := banCheckCmd.RunE(banCheckCmd, []string{"203.0.113.0/24"}); err == nil || !strings.Contains(err.Error(), "not an IP address") {
		t.Errorf("check of a range: %v", err)
	}
}
