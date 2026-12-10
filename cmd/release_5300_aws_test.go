package cmd

import (
	"reflect"
	"strings"
	"testing"
)

// Cipi 5.30.0 / cipi/api 1.58: SES and S3 for an app. The commands follow the
// server's, but nothing here deletes: destroy and uninstall are the server's.

func TestAwsCommands(t *testing.T) {
	var subs []string
	for _, c := range awsCmd.Commands() {
		subs = append(subs, c.Name())
	}
	// cache, database, instances and queues: Cipi 5.32.0 (release_5320_aws_data_test.go).
	if !reflect.DeepEqual(subs, []string{"cache", "database", "doctor", "install", "instances", "keys", "mail", "policy", "queues", "status", "storage"}) {
		t.Errorf("subcommands: %v", subs)
	}
	for _, c := range append(awsCmd.Commands(), awsCmd) {
		for _, verb := range []string{"destroy", "uninstall", "delete", "remove"} {
			if strings.Contains(c.Name(), verb) || strings.Contains(c.Use, " "+verb) {
				t.Errorf("aws %s: %s is the server's shell only", c.Name(), verb)
			}
		}
	}
	found := false
	for _, c := range rootCmd.Commands() {
		found = found || c == awsCmd
	}
	if !found {
		t.Error("aws is not a command of cipi-cli")
	}
	for _, s := range []string{"sudo cipi aws uninstall", "destroy --confirm=<app>", "cipi-cli aws policy"} {
		if !strings.Contains(awsCmd.Long, s) {
			t.Errorf("the help does not say %q", s)
		}
	}
	for _, f := range []string{"domain", "force"} {
		if awsMailCmd.Flags().Lookup(f) == nil {
			t.Errorf("aws mail --%s", f)
		}
	}
	for _, f := range []string{"public", "force", "from", "to"} {
		if awsStorageCmd.Flags().Lookup(f) == nil {
			t.Errorf("aws storage --%s", f)
		}
	}
}

func TestAwsRefusesWhatTheAPIWouldBeforeAnyCall(t *testing.T) {
	// Each fails before a client is made: no profile is configured here.
	for _, tc := range []struct {
		run  func() error
		want string
	}{
		{func() error { return awsMailCmd.RunE(awsMailCmd, []string{"shop", "maybe"}) }, "on or off"},
		{func() error { return awsStorageCmd.RunE(awsStorageCmd, []string{"shop", "destroy"}) }, "on, off or sync"},
		{func() error { return awsKeysCmd.RunE(awsKeysCmd, []string{"shop", "delete"}) }, "rotate"},
	} {
		if err := tc.run(); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%v (want %q)", err, tc.want)
		}
	}
	_ = awsMailCmd.Flags().Set("domain", "not a domain")
	defer func() { _ = awsMailCmd.Flags().Set("domain", "") }()
	if err := awsMailCmd.RunE(awsMailCmd, []string{"shop", "on"}); err == nil || !strings.Contains(err.Error(), "not a domain") {
		t.Errorf("a bad domain: %v", err)
	}
}
