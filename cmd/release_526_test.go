package cmd

import (
	"reflect"
	"strings"
	"testing"
)

// Cipi 5.26.0 / cipi/api 1.55: shared directories, the deploy switch, the
// clone of a custom app, the status of an app, the commit of each deploy.

func TestSharedDirsAreDirectoriesOfTheRepository(t *testing.T) {
	for in, want := range map[string][]string{
		"public/uploads":                {"public/uploads"},
		" public/uploads/, ./var/data ": {"public/uploads", "var/data"},
		"media,media":                   {"media"},
		"none":                          {},
		"":                              {},
	} {
		got, err := sharedDirsArg(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %v %v", in, got, err)
		}
	}
	for _, bad := range []string{"../etc", "/etc", "a/../b", ".git", "x/.env", "vendor/x", "node_modules", ".ssh", "a b", "x;id", "$(id)", "a//b", "./."} {
		if _, err := sharedDirsArg(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	if _, err := sharedDirsArg("a,b,c,d,e,f,g,h,i,j,k"); err == nil || !strings.Contains(err.Error(), "at most 10") {
		t.Errorf("eleven directories: %v", err)
	}
}

func TestTheSwitchIsBlueGreenOrRecreate(t *testing.T) {
	for in, want := range map[string]string{"bluegreen": "bluegreen", "Blue-Green": "bluegreen", "recreate": "recreate", " stop-then-start ": "recreate"} {
		if got, err := switchArg(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "rolling", "restart"} {
		if _, err := switchArg(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestADeployRunSaysItsCommitAndTitle(t *testing.T) {
	run := map[string]interface{}{"commit": "3f9c2ab1d0e4c7b85a6f1e2d3c4b5a6978899aab", "subject": "Fix the invoice totals"}
	if got := deployRunCommit(run); got != "3f9c2ab Fix the invoice totals" {
		t.Errorf("commit and title: %q", got)
	}
	if got := deployRunCommit(map[string]interface{}{"commit": "3f9c2ab1d0e4"}); got != "3f9c2ab" {
		t.Errorf("commit alone: %q", got)
	}
	if got := deployRunCommit(map[string]interface{}{"result": "failed"}); got != "—" {
		t.Errorf("a run that did not go live: %q", got)
	}
	long := deployRunCommit(map[string]interface{}{"commit": "abcdef1", "subject": strings.Repeat("x", 120)})
	if len(long) > 7+1+48 {
		t.Errorf("a long title is cut to the column: %d", len(long))
	}
}

func TestAppsShowSaysTheSharedDirectoriesWhenTheServerDoes(t *testing.T) {
	if s, ok := appSharedSummary(map[string]interface{}{"shared_dirs": []interface{}{"public/uploads", "var/data"}}); !ok || s != "public/uploads, var/data (and what the type shares)" {
		t.Errorf("list: %q %v", s, ok)
	}
	if s, ok := appSharedSummary(map[string]interface{}{"shared_dirs": []interface{}{}}); !ok || s != "only what the type shares" {
		t.Errorf("empty: %q %v", s, ok)
	}
	if _, ok := appSharedSummary(map[string]interface{}{"app": "shop"}); ok {
		t.Error("a server that does not say: nothing shown")
	}
}

func TestCloneAndStatusAreAppsCommands(t *testing.T) {
	names := map[string]bool{}
	for _, c := range appsCmd.Commands() {
		names[c.Name()] = true
	}
	if !names["clone"] || !names["status"] {
		t.Fatalf("apps has %v", names)
	}
	for _, f := range []string{"domain", "name", "branch", "env", "no-db"} {
		if appsCloneCmd.Flags().Lookup(f) == nil {
			t.Errorf("apps clone --%s", f)
		}
	}
	for _, c := range []string{"shared-dirs", "switch"} {
		if appsCreateCmd.Flags().Lookup(c) == nil || appsEditCmd.Flags().Lookup(c) == nil {
			t.Errorf("--%s on create and edit", c)
		}
	}
}
