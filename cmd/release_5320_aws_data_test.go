package cmd

import (
	"strings"
	"testing"
)

// Cipi 5.32.0 / cipi/api 1.60: an app's database on RDS, its cache on
// ElastiCache, its jobs on SQS. Nothing here deletes: destroy and instances
// destroy are the server's.

func TestAwsDataCommands(t *testing.T) {
	for _, c := range []struct {
		name  string
		flags []string
	}{
		{"database", []string{"dedicated", "class", "storage", "no-copy", "replace", "force", "yes"}},
		{"cache", []string{"dedicated", "class", "sessions", "no-sessions"}},
		{"queues", []string{"names"}},
		{"instances", nil},
	} {
		var found bool
		for _, sub := range awsCmd.Commands() {
			if sub.Name() != c.name {
				continue
			}
			found = true
			for _, f := range c.flags {
				if sub.Flags().Lookup(f) == nil {
					t.Errorf("aws %s --%s", c.name, f)
				}
			}
			if strings.Contains(sub.Use, "destroy") {
				t.Errorf("aws %s: destroy is the server's shell only", c.name)
			}
		}
		if !found {
			t.Errorf("aws %s is missing", c.name)
		}
	}
	for _, s := range []string{"sudo cipi aws database <app> destroy --confirm=<app>", "off --yes", "--no-copy", "--replace"} {
		if !strings.Contains(awsDatabaseCmd.Long, s) {
			t.Errorf("aws database help does not say %q", s)
		}
	}
	if !strings.Contains(awsCacheCmd.Long, "cache:clear is refused") || !strings.Contains(awsQueuesCmd.Long, "dead-letter queue") {
		t.Error("aws cache and queues help")
	}
	if !strings.Contains(awsCmd.Long, "sudo cipi aws instances destroy <id> --confirm=<id>") {
		t.Error("aws help: instances destroy is the server's")
	}
}

func TestAwsDataRefusesBeforeAnyCall(t *testing.T) {
	// Each fails before a client is made: no profile is configured here.
	for _, tc := range []struct {
		run  func() error
		want string
	}{
		{func() error { return awsDatabaseCmd.RunE(awsDatabaseCmd, []string{"shop", "destroy"}) }, "on or off"},
		{func() error { return awsDatabaseCmd.RunE(awsDatabaseCmd, []string{"shop", "off"}) }, "Add --yes"},
		{func() error { return awsCacheCmd.RunE(awsCacheCmd, []string{"shop", "flush"}) }, "on or off"},
		{func() error { return awsQueuesCmd.RunE(awsQueuesCmd, []string{"shop", "purge"}) }, "on or off"},
		{func() error { return awsQueuesCmd.RunE(awsQueuesCmd, []string{"shop", "on"}) }, "one to ten queues"},
	} {
		err := tc.run()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("want %q, got %v", tc.want, err)
		}
	}
}
