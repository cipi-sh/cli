package cmd

import (
	"reflect"
	"strings"
	"testing"
)

// Cipi 5.28.1 / cipi/api 1.56: PHP functions disabled for one app — list and
// add from the panel; taking one off is the server's shell only.

func TestDisableFunctionNamesAreFunctionNames(t *testing.T) {
	for _, tc := range []struct {
		in   []string
		want []string
	}{
		{[]string{"exec"}, []string{"exec"}},
		{[]string{"exec,Shell_Exec", "system exec"}, []string{"exec", "shell_exec", "system"}},
		{[]string{" proc_open , popen "}, []string{"proc_open", "popen"}},
	} {
		got, err := disableFunctionNames(tc.in)
		if err != nil || !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%q: %v %v", tc.in, got, err)
		}
	}
	for _, bad := range []string{"exec;id", "../x", "1exec", "$(id)", "a-b", strings.Repeat("x", 65)} {
		if _, err := disableFunctionNames([]string{bad}); err == nil || !strings.Contains(err.Error(), "not a PHP function name") {
			t.Errorf("%q: %v", bad, err)
		}
	}
	if _, err := disableFunctionNames([]string{","}); err == nil {
		t.Error("no name was accepted")
	}
	many := make([]string, 101)
	for i := range many {
		many[i] = "fn_" + strings.Repeat("a", i%5) + string(rune('a'+i%26)) + strings.Repeat("b", i/26)
	}
	if _, err := disableFunctionNames(many); err == nil || !strings.Contains(err.Error(), "at most 100") {
		t.Errorf("101 functions: %v", err)
	}
}

func TestDisableFunctionsHasListAndAddOnly(t *testing.T) {
	var subs []string
	for _, c := range appsDisableFunctionsCmd.Commands() {
		subs = append(subs, c.Name())
	}
	if !reflect.DeepEqual(subs, []string{"add", "list"}) {
		t.Errorf("subcommands: %v (remove is the server's shell only)", subs)
	}
	found := false
	for _, c := range appsCmd.Commands() {
		if c == appsDisableFunctionsCmd {
			found = true
		}
	}
	if !found {
		t.Error("apps disable-functions is not under apps")
	}
	if !strings.Contains(appsDisableFunctionsCmd.Long, "sudo cipi ini disable remove") {
		t.Error("the help does not say where a function is taken off the list")
	}
}
