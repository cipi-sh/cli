package cmd

import (
	"reflect"
	"strings"
	"testing"
)

// Cipi 5.31.0 / cipi/api 1.59: a Laravel app on Lambda. The commands follow
// the server's, but artisan on Lambda and uninstall are the server's shell.

func TestServerlessCommands(t *testing.T) {
	var subs []string
	for _, c := range serverlessCmd.Commands() {
		subs = append(subs, c.Name())
	}
	if !reflect.DeepEqual(subs, []string{"cutover", "deploy", "disable", "doctor", "eject", "enable", "env", "failback", "logs", "setup", "status"}) {
		t.Errorf("subcommands: %v", subs)
	}
	for _, c := range append(serverlessCmd.Commands(), serverlessCmd) {
		for _, verb := range []string{"run", "artisan", "uninstall"} {
			if c.Name() == verb || strings.HasPrefix(c.Use, verb+" ") {
				t.Errorf("serverless %s: %s is the server's shell only", c.Name(), verb)
			}
		}
	}
	found := false
	for _, c := range rootCmd.Commands() {
		found = found || c == serverlessCmd
	}
	if !found {
		t.Error("serverless is not a command of cipi-cli")
	}
	for _, s := range []string{"sudo cipi serverless uninstall", "sudo cipi serverless run", "cipi-server-lambda", "--mode=offload --routes=/pdf/"} {
		if !strings.Contains(serverlessCmd.Long, s) {
			t.Errorf("the help does not say %q", s)
		}
	}
	for _, f := range []string{"mode", "routes", "memory", "timeout", "concurrency", "assets", "routes-vps", "origin", "nat"} {
		if serverlessEnableCmd.Flags().Lookup(f) == nil {
			t.Errorf("serverless enable --%s", f)
		}
	}
	for _, f := range []string{"since", "function"} {
		if serverlessLogsCmd.Flags().Lookup(f) == nil {
			t.Errorf("serverless logs --%s", f)
		}
	}
	if serverlessDeployCmd.Flags().Lookup("force") == nil || serverlessSetupCmd.Flags().Lookup("nat") == nil || serverlessDoctorCmd.Flags().Lookup("mode") == nil {
		t.Error("deploy --force, setup --nat, doctor --mode")
	}
}

func TestServerlessRefusesWhatTheAPIWouldBeforeAnyCall(t *testing.T) {
	// Each fails before a client is made: no profile is configured here.
	if err := serverlessEnvCmd.RunE(serverlessEnvCmd, []string{"push", "shop"}); err == nil || !strings.Contains(err.Error(), "env sync <app>") {
		t.Errorf("env: %v", err)
	}
	_ = serverlessSetupCmd.Flags().Set("nat", "none")
	defer func() { _ = serverlessSetupCmd.Flags().Set("nat", "") }()
	if err := serverlessSetupCmd.RunE(serverlessSetupCmd, nil); err == nil || !strings.Contains(err.Error(), "--nat") {
		t.Errorf("setup --nat=none: %v", err)
	}
	for _, tc := range []struct {
		flags map[string]string
		want  string
	}{
		{map[string]string{"mode": "lambda"}, "--mode"},
		{map[string]string{"mode": "offload", "routes": "/pdf"}, "--routes"},
		{map[string]string{"mode": "primary", "timeout": "60"}, "at most 28"},
		{map[string]string{"mode": "offload", "assets": "build"}, "primary mode"},
	} {
		for k, v := range tc.flags {
			_ = serverlessEnableCmd.Flags().Set(k, v)
		}
		err := serverlessEnableCmd.RunE(serverlessEnableCmd, []string{"shop"})
		for k := range tc.flags {
			_ = serverlessEnableCmd.Flags().Set(k, map[string]string{"timeout": "0", "memory": "0", "concurrency": "0"}[k])
		}
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v: %v (want %q)", tc.flags, err, tc.want)
		}
	}
	_ = serverlessLogsCmd.Flags().Set("since", "yesterday")
	defer func() { _ = serverlessLogsCmd.Flags().Set("since", "1h") }()
	if err := serverlessLogsCmd.RunE(serverlessLogsCmd, []string{"shop"}); err == nil || !strings.Contains(err.Error(), "--since") {
		t.Errorf("logs --since: %v", err)
	}
}
