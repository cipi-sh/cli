package cmd

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/cipi-sh/cli/pkg/api"
)

// Cipi 5.34.0 / cipi/api 1.62: the deploy key of an app (shown, regenerated,
// --manual when the Git provider refuses), the Deployer's verbosity on a
// deploy and a rollback, a database server replaced or removed.

type apiCall struct{ method, path, body string }

// testServer answers as the API and makes it the server of the one profile.
func testServer(t *testing.T, handler func(w http.ResponseWriter, r *http.Request, body string)) *[]apiCall {
	t.Helper()
	var calls []apiCall
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		body := strings.TrimSpace(string(b))
		calls = append(calls, apiCall{r.Method, r.URL.Path, body})
		handler(w, r, body)
	}))
	t.Cleanup(srv.Close)

	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("CIPI_NO_KEYCHAIN", "1")
	if err := os.MkdirAll(filepath.Join(home, ".cipi"), 0700); err != nil {
		t.Fatal(err)
	}
	cfg, _ := json.Marshal(map[string]interface{}{
		"default":  "test",
		"profiles": map[string]interface{}{"test": map[string]string{"endpoint": srv.URL, "token": "t0ken"}},
	})
	if err := os.WriteFile(filepath.Join(home, ".cipi", "config.json"), cfg, 0600); err != nil {
		t.Fatal(err)
	}
	return &calls
}

func noTerminal(t *testing.T, terminal bool) {
	t.Helper()
	was := stdinIsTerminal
	stdinIsTerminal = func() bool { return terminal }
	t.Cleanup(func() { stdinIsTerminal = was })
}

// withFlags sets flags of a command for one test, and puts them back.
func withFlags(t *testing.T, set func(name, value string) error, flags map[string]string, defaults map[string]string) {
	t.Helper()
	for name, value := range flags {
		if err := set(name, value); err != nil {
			t.Fatalf("--%s=%s: %v", name, value, err)
		}
	}
	t.Cleanup(func() {
		for name := range flags {
			_ = set(name, defaults[name])
		}
	})
}

func ptr(s string) *string { return &s }

func testDeployKey() api.DeployKey {
	return api.DeployKey{
		App: "shop", PublicKey: ptr("ssh-ed25519 AAAAC3 shop@cipi"), Type: ptr("ed25519"), Fingerprint: ptr("SHA256:new"),
		Repository: ptr("git@github.com:acme/shop.git"), Branch: ptr("main"), Needed: true,
		Provider: ptr("github"), ProviderLabel: ptr("GitHub"), Token: true, Registered: true, KeyID: ptr("100"), Title: "cipi:shop",
		Where: []string{"GitHub: repository → Settings → Deploy keys → Add deploy key"},
	}
}

func TestDeployKeyCommands(t *testing.T) {
	var subs []string
	for _, c := range appsDeployKeyCmd.Commands() {
		subs = append(subs, c.Name())
	}
	if !reflect.DeepEqual(subs, []string{"regenerate", "show"}) {
		t.Errorf("subcommands: %v", subs)
	}
	found := false
	for _, c := range appsCmd.Commands() {
		found = found || c == appsDeployKeyCmd
	}
	if !found {
		t.Error("deploy-key is not a command of apps")
	}
	for _, f := range []string{"manual", "yes"} {
		if appsDeployKeyRegenerateCmd.Flags().Lookup(f) == nil {
			t.Errorf("deploy-key regenerate --%s", f)
		}
	}
	for _, f := range []string{"regenerate", "manual", "yes", "raw"} {
		if appsDeployKeyCmd.Flags().Lookup(f) == nil {
			t.Errorf("deploy-key --%s", f)
		}
	}
	if appsDeployKeyShowCmd.Flags().Lookup("raw") == nil {
		t.Error("deploy-key show --raw")
	}
	for _, s := range []string{"--manual", "nothing changes", "fail until you do", "without one it needs -y"} {
		if !strings.Contains(appsDeployKeyRegenerateCmd.Long, s) {
			t.Errorf("the help of regenerate does not say %q", s)
		}
	}
}

func TestDeployKeyRows(t *testing.T) {
	k := testDeployKey()
	want := [][2]string{
		{"Repository", "git@github.com:acme/shop.git (main)"},
		{"Fingerprint", "SHA256:new (ed25519)"},
		{"On the repository", "yes — Cipi put it on GitHub (cipi:shop, id 100)"},
	}
	if got := deployKeyRows(k); !reflect.DeepEqual(got, want) {
		t.Errorf("registered: %v", got)
	}
	if deployKeyWhere(k) != nil {
		t.Error("a key Cipi put on the repository is not to be added by hand")
	}

	k.Registered, k.KeyID = false, nil
	if last := deployKeyRows(k)[2][1]; !strings.Contains(last, "add it by hand, or regenerate it") {
		t.Errorf("not registered, with a token: %s", last)
	}
	if !reflect.DeepEqual(deployKeyWhere(k), k.Where) {
		t.Error("where to add it")
	}
	k.Token = false
	if last := deployKeyRows(k)[2][1]; !strings.Contains(last, "the server has no token for GitHub") {
		t.Errorf("not registered, no token: %s", last)
	}

	k.Needed, k.PublicRepository = false, true
	if last := deployKeyRows(k)[2][1]; last != "not needed: the repository is public" || deployKeyWhere(k) != nil {
		t.Errorf("a public repository: %s", last)
	}
	none := api.DeployKey{App: "docs"}
	if got := deployKeyRows(none); !reflect.DeepEqual(got, [][2]string{{"Repository", "none"}, {"Key", "none"}}) {
		t.Errorf("no repository, no key: %v", got)
	}
}

func TestDeployKeyRegeneratedLines(t *testing.T) {
	yes, ok := true, "ok"
	k := testDeployKey()
	k.Regenerated, k.PreviousFingerprint, k.PreviousRemoved, k.RepositoryAccess = true, ptr("SHA256:old"), &yes, &ok
	want := []reportLine{
		{"info", "The key before: SHA256:old"},
		{"info", "The old key is off the repository"},
		{"ok", "The repository answers to the new key"},
	}
	if got := deployKeyRegeneratedLines(k); !reflect.DeepEqual(got, want) {
		t.Errorf("registered: %v", got)
	}

	no := false
	k.PreviousRemoved, k.RepositoryAccess, k.RepositoryError = &no, ptr("denied"), ptr("Permission denied (publickey)")
	got := deployKeyRegeneratedLines(k)
	if got[1].level != "warn" || !strings.Contains(got[1].text, "still on the repository") || got[2].level != "warn" || !strings.Contains(got[2].text, "Permission denied (publickey)") {
		t.Errorf("old key left, repository closed: %v", got)
	}
	k.RepositoryAccess = ptr("nobranch")
	if got := deployKeyRegeneratedLines(k); !strings.Contains(got[2].text, "no branch main") {
		t.Errorf("no branch: %v", got)
	}

	// --manual: nobody put it on the repository.
	k = testDeployKey()
	k.Regenerated, k.Manual, k.Registered, k.RepositoryAccess = true, true, false, nil
	got = deployKeyRegeneratedLines(k)
	if len(got) != 1 || got[0].level != "warn" || !strings.Contains(got[0].text, "Deploys of 'shop' fail until the repository has this key") {
		t.Errorf("manual: %v", got)
	}
}

func TestDeployKeyRefusedSaysHowToGoOn(t *testing.T) {
	err := &api.APIError{Status: 422, ErrorText: "GitHub did not take the new key: GitHub deploy key failed (HTTP 404): 'acme/shop' is not visible to the saved token", ForgeRefused: true, Hint: "manual"}
	lines := deployKeyRefusedLines("shop", err)
	if lines[0].level != "error" || lines[0].text != err.ErrorText {
		t.Errorf("the reason, as the server gave it: %+v", lines[0])
	}
	text := ""
	for _, l := range lines[1:] {
		text += l.text + "\n"
	}
	for _, s := range []string{"Nothing changed", "cipi-cli apps deploy-key regenerate shop --manual", "deploys fail until you do", "token"} {
		if !strings.Contains(text, s) {
			t.Errorf("after a refusal, not said: %q", s)
		}
	}
}

func TestDeployKeyRegenerateAsksFirst(t *testing.T) {
	calls := testServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
		if strings.Contains(body, `"manual":true`) {
			_, _ = w.Write([]byte(`{"data":{"app":"shop","public_key":"ssh-ed25519 NEW shop@cipi","needed":true,"registered":false,"regenerated":true,"manual":true,"where":["GitHub: …"]}}`))
			return
		}
		w.WriteHeader(422)
		_, _ = w.Write([]byte(`{"error":"GitHub did not take the new key: HTTP 404","forge_refused":true,"hint":"manual"}`))
	})
	noTerminal(t, false)

	// Without a terminal and without --yes: refused before any call.
	err := appsDeployKeyRegenerateCmd.RunE(appsDeployKeyRegenerateCmd, []string{"shop"})
	if err == nil || !strings.Contains(err.Error(), "Add --yes") || len(*calls) != 0 {
		t.Fatalf("no terminal, no --yes: %v, calls %v", err, *calls)
	}

	withFlags(t, appsDeployKeyRegenerateCmd.Flags().Set, map[string]string{"yes": "true"}, map[string]string{"yes": "false", "manual": "false"})
	err = appsDeployKeyRegenerateCmd.RunE(appsDeployKeyRegenerateCmd, []string{"shop"})
	if !api.DeployKeyForgeRefused(err) {
		t.Fatalf("the forge refused: %v", err)
	}
	withFlags(t, appsDeployKeyRegenerateCmd.Flags().Set, map[string]string{"manual": "true"}, map[string]string{"manual": "false"})
	if err := appsDeployKeyRegenerateCmd.RunE(appsDeployKeyRegenerateCmd, []string{"shop"}); err != nil {
		t.Fatalf("--manual: %v", err)
	}
	want := []apiCall{
		{"POST", "/api/apps/shop/deploy-key/regenerate", `{"manual":false}`},
		{"POST", "/api/apps/shop/deploy-key/regenerate", `{"manual":true}`},
	}
	if !reflect.DeepEqual(*calls, want) {
		t.Errorf("calls: %+v", *calls)
	}
}

func TestDeployKeyAsOnTheServer(t *testing.T) {
	calls := testServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
		_, _ = w.Write([]byte(`{"data":{"app":"shop","public_key":"ssh-ed25519 K shop@cipi","needed":true,"registered":true,"where":[]}}`))
	})
	noTerminal(t, false)
	defaults := map[string]string{"regenerate": "false", "manual": "false", "yes": "false", "raw": "false"}

	if err := appsDeployKeyCmd.RunE(appsDeployKeyCmd, []string{"shop"}); err != nil {
		t.Fatalf("deploy-key shop: %v", err)
	}
	if err := appsDeployKeyShowCmd.RunE(appsDeployKeyShowCmd, []string{"my app"}); err != nil {
		t.Fatalf("deploy-key show: %v", err)
	}
	withFlags(t, appsDeployKeyCmd.Flags().Set, map[string]string{"manual": "true"}, defaults)
	if err := appsDeployKeyCmd.RunE(appsDeployKeyCmd, []string{"shop"}); err == nil || !strings.Contains(err.Error(), "--manual goes with --regenerate") {
		t.Errorf("--manual alone: %v", err)
	}
	withFlags(t, appsDeployKeyCmd.Flags().Set, map[string]string{"regenerate": "true"}, defaults)
	if err := appsDeployKeyCmd.RunE(appsDeployKeyCmd, []string{"shop"}); err == nil || !strings.Contains(err.Error(), "Add --yes") {
		t.Errorf("--regenerate without --yes: %v", err)
	}
	withFlags(t, appsDeployKeyCmd.Flags().Set, map[string]string{"yes": "true"}, defaults)
	if err := appsDeployKeyCmd.RunE(appsDeployKeyCmd, []string{"shop"}); err != nil {
		t.Errorf("--regenerate --manual --yes: %v", err)
	}
	want := []apiCall{
		{"GET", "/api/apps/shop/deploy-key", ""},
		{"GET", "/api/apps/my%20app/deploy-key", ""},
		{"POST", "/api/apps/shop/deploy-key/regenerate", `{"manual":true}`},
	}
	got := *calls
	if len(got) == 3 {
		got[1].path = "/api/apps/my%20app/deploy-key" // the server sees the path decoded
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("calls: %+v", *calls)
	}
}

func TestDeployVerboseFlag(t *testing.T) {
	// -v is free: no flag of the whole CLI has that letter.
	if f := rootCmd.PersistentFlags().ShorthandLookup("v"); f != nil {
		t.Fatalf("-v is --%s of every command", f.Name)
	}
	for _, tc := range []struct {
		args []string
		want interface{}
		bad  bool
	}{
		{nil, nil, false},
		{[]string{"-v"}, map[string]interface{}{"verbose": 1}, false},
		{[]string{"-vv"}, map[string]interface{}{"verbose": 2}, false},
		{[]string{"-vvv"}, map[string]interface{}{"verbose": 3}, false},
		{[]string{"-v", "-v"}, map[string]interface{}{"verbose": 2}, false},
		{[]string{"--verbose"}, map[string]interface{}{"verbose": 1}, false},
		{[]string{"--verbose=3"}, map[string]interface{}{"verbose": 3}, false},
		{[]string{"-vvvv"}, nil, true},
		{[]string{"--verbose=7"}, nil, true},
	} {
		for _, cmd := range []string{"deploy", "rollback"} {
			c := deployCmd
			if cmd == "rollback" {
				c = deployRollbackCmd
			}
			_ = c.Flags().Set("verbose", "0")
			if err := c.ParseFlags(tc.args); err != nil {
				t.Fatalf("%s %v: %v", cmd, tc.args, err)
			}
			body, err := deployVerboseBody(c)
			if tc.bad != (err != nil) || !reflect.DeepEqual(body, tc.want) {
				t.Errorf("%s %v: %v %v", cmd, tc.args, body, err)
			}
			_ = c.Flags().Set("verbose", "0")
		}
	}
}

func TestDeployAndRollbackSendTheVerbosity(t *testing.T) {
	calls := testServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
		if r.Method == "GET" {
			_, _ = w.Write([]byte(`{"data":{"id":"j1","status":"completed","output":"[shop] run git fetch\n"}}`))
			return
		}
		w.WriteHeader(202)
		_, _ = w.Write([]byte(`{"job_id":"j1","status":"pending"}`))
	})

	if err := deployCmd.RunE(deployCmd, []string{"shop"}); err != nil {
		t.Fatalf("deploy: %v", err)
	}
	_ = deployCmd.Flags().Set("verbose", "3")
	t.Cleanup(func() { _ = deployCmd.Flags().Set("verbose", "0") })
	if err := deployCmd.RunE(deployCmd, []string{"shop"}); err != nil {
		t.Fatalf("deploy -vvv: %v", err)
	}
	_ = deployRollbackCmd.Flags().Set("verbose", "2")
	_ = deployRollbackCmd.Flags().Set("yes", "true")
	t.Cleanup(func() {
		_ = deployRollbackCmd.Flags().Set("verbose", "0")
		_ = deployRollbackCmd.Flags().Set("yes", "false")
	})
	if err := deployRollbackCmd.RunE(deployRollbackCmd, []string{"shop"}); err != nil {
		t.Fatalf("rollback -vv: %v", err)
	}

	var posts []apiCall
	for _, c := range *calls {
		if c.method == "POST" {
			posts = append(posts, c)
		}
	}
	want := []apiCall{
		{"POST", "/api/apps/shop/deploy", ""},
		{"POST", "/api/apps/shop/deploy", `{"verbose":3}`},
		{"POST", "/api/apps/shop/deploy/rollback", `{"verbose":2}`},
	}
	if !reflect.DeepEqual(posts, want) {
		t.Errorf("calls: %+v", posts)
	}

	// More than -vvv is refused here, before anything is sent.
	n := len(*calls)
	_ = deployCmd.Flags().Set("verbose", "4")
	if err := deployCmd.RunE(deployCmd, []string{"shop"}); err == nil || len(*calls) != n {
		t.Errorf("-vvvv: %v", err)
	}
}

func testUninstallPlan() *api.DbUninstallPlan {
	return &api.DbUninstallPlan{
		Engine: "mariadb", Server: "mariadb", Label: "MariaDB", Default: true, Answers: true,
		Databases: []string{"shop", "wpdb"}, Registry: []string{"shop"},
		Apps: []api.DbUninstallApp{{App: "shop", Database: "local"}, {App: "ext", Database: "prod.abc.rds.amazonaws.com"},
			{App: "rds", Database: "rds"}, {App: "lite", Database: "sqlite"}},
		AppsLocal: []string{"shop"}, AppsElsewhere: []string{"ext", "rds", "lite"},
		Switch: &api.DbUninstallSwitchPlan{To: "mysql", Label: "MySQL"},
		Remove: api.DbUninstallRemovePlan{NeedsForce: true},
	}
}

func TestDbUninstallCommand(t *testing.T) {
	found := false
	for _, c := range dbCmd.Commands() {
		found = found || c == dbUninstallCmd
	}
	if !found {
		t.Fatal("uninstall is not a command of db")
	}
	for _, f := range []string{"plan", "switch", "remove", "force", "no-dump", "yes"} {
		if dbUninstallCmd.Flags().Lookup(f) == nil {
			t.Errorf("db uninstall --%s", f)
		}
	}
	for _, s := range []string{"data is not\n            converted", "moved aside (not deleted)", "ever implicit", "RDS", "dbs-manage"} {
		if !strings.Contains(dbUninstallCmd.Long, s) {
			t.Errorf("the help does not say %q", s)
		}
	}
}

func TestDbUninstallCheck(t *testing.T) {
	for _, tc := range []struct {
		o        dbUninstallOptions
		plan     bool
		terminal bool
		want     string
	}{
		{dbUninstallOptions{Switch: true, Remove: true}, false, true, "not both"},
		{dbUninstallOptions{Remove: true}, true, true, "--plan only shows"},
		{dbUninstallOptions{Switch: true, Force: true, Yes: true}, false, true, "of a removal"},
		{dbUninstallOptions{Switch: true, NoDump: true, Yes: true}, false, false, "of a removal"},
		{dbUninstallOptions{Remove: true}, false, false, "never implicit"},
		{dbUninstallOptions{Remove: true, Force: true}, false, false, "Add --yes"},
		{dbUninstallOptions{Switch: true}, false, false, "Add --yes"},
		{dbUninstallOptions{}, false, false, "nobody is here to choose"},
		{dbUninstallOptions{Yes: true}, false, false, "nobody is here to choose"},
		{dbUninstallOptions{}, true, false, ""},
		{dbUninstallOptions{}, false, true, ""},
		{dbUninstallOptions{Remove: true}, false, true, ""},
		{dbUninstallOptions{Remove: true, Yes: true, Force: true, NoDump: true}, false, false, ""},
		{dbUninstallOptions{Switch: true, Yes: true}, false, false, ""},
	} {
		err := tc.o.check(tc.plan, tc.terminal)
		if (tc.want == "") != (err == nil) || (err != nil && !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%+v plan=%v terminal=%v: %v, want %q", tc.o, tc.plan, tc.terminal, err, tc.want)
		}
	}
}

// answers is who sits at the terminal in a test: the option taken, then a
// yes or a no to each question, in order.
type answers struct {
	pick      int
	yes       []bool
	options   []string
	questions []string
}

func (a *answers) choose(_ string, options []string) int {
	a.options = options
	return a.pick
}

func (a *answers) confirm(question string) bool {
	a.questions = append(a.questions, question)
	if len(a.yes) == 0 {
		return false
	}
	y := a.yes[0]
	a.yes = a.yes[1:]
	return y
}

func TestDbUninstallDecide(t *testing.T) {
	planRead := 0
	read := func(p *api.DbUninstallPlan) func() (*api.DbUninstallPlan, error) {
		return func() (*api.DbUninstallPlan, error) { planRead++; return p, nil }
	}

	// --yes: nothing read, nothing asked, the flags as they are.
	a := &answers{}
	d, err := dbUninstallOptions{Remove: true, Yes: true, NoDump: true}.decide(false, read(testUninstallPlan()), a)
	if err != nil || d != (dbUninstallDecision{Action: "remove", NoDump: true}) || planRead != 0 || a.questions != nil {
		t.Errorf("--remove --yes: %+v %v", d, err)
	}
	d, _ = dbUninstallOptions{Switch: true, Yes: true}.decide(true, read(testUninstallPlan()), a)
	if d != (dbUninstallDecision{Action: "switch"}) || planRead != 0 {
		t.Errorf("--switch --yes: %+v", d)
	}

	// On a terminal, no flag: the plan, then the choice. Apps still read the
	// server: no replacement offered, and the removal asks for them by name.
	a = &answers{pick: 1, yes: []bool{true}}
	d, err = dbUninstallOptions{}.decide(true, read(testUninstallPlan()), a)
	if err != nil || d != (dbUninstallDecision{Action: "remove", Force: true}) || planRead != 1 {
		t.Errorf("remove chosen, force said yes: %+v %v", d, err)
	}
	if len(a.options) != 2 || !strings.HasPrefix(a.options[0], "Remove MariaDB: no database server on this machine afterwards") || a.options[1] != "Cancel" {
		t.Errorf("options: %v", a.options)
	}
	if len(a.questions) != 1 || !strings.Contains(a.questions[0], "The .env of shop still reads MariaDB") {
		t.Errorf("the apps, by name: %v", a.questions)
	}
	a = &answers{pick: 1, yes: []bool{false}}
	if d, _ := (dbUninstallOptions{}).decide(true, read(testUninstallPlan()), a); d.Action != "" {
		t.Errorf("force said no: %+v", d)
	}
	for _, pick := range []int{0, 2} {
		a = &answers{pick: pick}
		if d, err := (dbUninstallOptions{}).decide(true, read(testUninstallPlan()), a); err != nil || d.Action != "" || a.questions != nil {
			t.Errorf("cancel (%d): %+v %v", pick, d, err)
		}
	}

	// An empty server: replace is the first choice, and asks nothing more.
	empty := testUninstallPlan()
	empty.Databases, empty.AppsLocal, empty.Remove.NeedsForce, empty.Switch.Possible = nil, nil, false, true
	pg := "pgsql"
	empty.Remove.DefaultAfter = &pg
	a = &answers{pick: 1}
	d, _ = dbUninstallOptions{}.decide(true, read(empty), a)
	if d != (dbUninstallDecision{Action: "switch"}) || a.questions != nil {
		t.Errorf("replace chosen: %+v", d)
	}
	if want := []string{"Replace MariaDB with MySQL", "Remove MariaDB: pgsql is the default engine afterwards", "Cancel"}; !reflect.DeepEqual(a.options, want) {
		t.Errorf("options: %v", a.options)
	}
	a = &answers{pick: 2}
	if d, _ := (dbUninstallOptions{}).decide(true, read(empty), a); d != (dbUninstallDecision{Action: "remove"}) || a.questions != nil {
		t.Errorf("remove chosen on an empty server: %+v", d)
	}

	// --remove on a terminal: confirmed, then the apps; --force already given is not asked again.
	a = &answers{yes: []bool{true, true}}
	d, _ = dbUninstallOptions{Remove: true}.decide(true, read(testUninstallPlan()), a)
	if d != (dbUninstallDecision{Action: "remove", Force: true}) || len(a.questions) != 2 {
		t.Errorf("--remove: %+v %v", d, a.questions)
	}
	a = &answers{yes: []bool{true}}
	d, _ = dbUninstallOptions{Remove: true, Force: true}.decide(true, read(testUninstallPlan()), a)
	if d != (dbUninstallDecision{Action: "remove", Force: true}) || len(a.questions) != 1 {
		t.Errorf("--remove --force: %+v %v", d, a.questions)
	}
	a = &answers{}
	if d, _ := (dbUninstallOptions{Remove: true}).decide(true, read(testUninstallPlan()), a); d.Action != "" {
		t.Errorf("--remove, no: %+v", d)
	}

	// A server that does not answer: no dump can be made, and that is asked.
	dead := testUninstallPlan()
	dead.Answers, dead.AppsLocal, dead.Remove.NeedsForce = false, nil, false
	a = &answers{yes: []bool{true, true}}
	d, _ = dbUninstallOptions{Remove: true}.decide(true, read(dead), a)
	if d != (dbUninstallDecision{Action: "remove", NoDump: true}) || !strings.Contains(a.questions[1], "does not answer") {
		t.Errorf("no answer: %+v %v", d, a.questions)
	}

	// --switch where it cannot be done: refused here, with why.
	a = &answers{yes: []bool{true}}
	if _, err := (dbUninstallOptions{Switch: true}).decide(true, read(testUninstallPlan()), a); err == nil || !strings.Contains(err.Error(), "no databases and no apps on port 3306") {
		t.Errorf("--switch on a server with databases: %v", err)
	}
	if _, err := (dbUninstallOptions{Switch: true}).decide(true, read(empty), &answers{yes: []bool{true}}); err != nil {
		t.Errorf("--switch on an empty server: %v", err)
	}

	// The plan cannot be read: nothing is done.
	fail := func() (*api.DbUninstallPlan, error) { return nil, errors.New("HTTP 503") }
	if d, err := (dbUninstallOptions{}).decide(true, fail, &answers{pick: 1}); err == nil || d.Action != "" {
		t.Errorf("no plan: %+v %v", d, err)
	}
}

func TestDbUninstallPlanRows(t *testing.T) {
	rows := map[string]string{}
	for _, r := range dbUninstallPlanRows(*testUninstallPlan()) {
		rows[r[0]] = r[1]
	}
	for key, want := range map[string]string{
		"Server":         "MariaDB (engine mariadb, the default)",
		"Databases":      "2 — shop, wpdb",
		"Apps here":      "shop — their .env reads this server: they stop working if it is removed",
		"Apps elsewhere": "ext (prod.abc.rds.amazonaws.com), rds (rds), lite (sqlite)",
		"Replace":        "not possible — only on a server with no databases and no apps on port 3306 (data is not converted)",
		"Then":           "no database server on this machine afterwards",
	} {
		if rows[key] != want {
			t.Errorf("%s: %q", key, rows[key])
		}
	}
	if !strings.Contains(rows["Remove"], "needs --force") {
		t.Errorf("Remove: %q", rows["Remove"])
	}

	pg := api.DbUninstallPlan{Engine: "pgsql", Server: "pgsql", Label: "PostgreSQL", Answers: false}
	my := "mariadb"
	pg.Remove.DefaultAfter = &my
	rows = map[string]string{}
	for _, r := range dbUninstallPlanRows(pg) {
		rows[r[0]] = r[1]
	}
	if !strings.Contains(rows["Databases"], "does not answer") || !strings.Contains(rows["Replace"], "only MariaDB and MySQL") ||
		rows["Then"] != "mariadb is the default engine afterwards" || strings.Contains(rows["Remove"], "--force") || rows["Apps here"] == "" {
		t.Errorf("pgsql that does not answer: %v", rows)
	}
}

func TestDbUninstallResult(t *testing.T) {
	removed := api.DbUninstallResult{
		Engine: "mariadb", Action: "removed", Server: "mariadb", Databases: []string{"shop"},
		Dumps: ptr("/var/backups/cipi-db-uninstall/mariadb-20261217120000"), DataKept: ptr("/var/lib/mysql.mariadb-removed-20261217120000"),
		AppsLocal: []string{"shop"},
	}
	lines := dbUninstallResultLines(removed)
	if len(lines) != 2 || lines[0] != (reportLine{"ok", "MariaDB removed from the server"}) || lines[1].level != "warn" || !strings.Contains(lines[1].text, "shop") {
		t.Errorf("removed: %v", lines)
	}
	want := [][2]string{
		{"Databases", "shop"},
		{"Dumps", "/var/backups/cipi-db-uninstall/mariadb-20261217120000"},
		{"Data kept", "/var/lib/mysql.mariadb-removed-20261217120000"},
		{"Default engine", "none — no database server on this machine"},
	}
	if got := dbUninstallResultRows(removed); !reflect.DeepEqual(got, want) {
		t.Errorf("rows: %v", got)
	}

	noDump := api.DbUninstallResult{Engine: "pgsql", Action: "removed", Server: "pgsql", Default: ptr("mariadb")}
	if got := dbUninstallResultRows(noDump); !reflect.DeepEqual(got, [][2]string{{"Dumps", "none"}, {"Default engine", "mariadb"}}) {
		t.Errorf("--no-dump: %v", got)
	}

	switched := api.DbUninstallResult{Engine: "mariadb", Action: "switched", From: "mariadb", Server: "mysql", Installed: true}
	if lines := dbUninstallResultLines(switched); len(lines) != 1 || lines[0].text != "MariaDB replaced with MySQL" {
		t.Errorf("switched: %v", lines)
	}
	if got := dbUninstallResultRows(switched); !reflect.DeepEqual(got, [][2]string{{"Engine", "mariadb"}, {"Server", "MySQL"}}) {
		t.Errorf("switched rows: %v", got)
	}
}

func TestDbUninstallRuns(t *testing.T) {
	calls := testServer(t, func(w http.ResponseWriter, r *http.Request, body string) {
		switch {
		case r.URL.Path == "/api/jobs/j1":
			_, _ = w.Write([]byte(`{"data":{"id":"j1","status":"completed","result":{"engine":"mariadb","action":"removed","server":"mariadb","installed":false,"dumps":null,"default":null,"engines":[]}}}`))
		case r.Method == "GET":
			_, _ = w.Write([]byte(`{"data":{"engine":"mariadb","server":"mariadb","label":"MariaDB","answers":true,"databases":[],"apps":[],"apps_local":[],"apps_elsewhere":[],"switch":{"to":"mysql","label":"MySQL","possible":true},"remove":{"needs_force":false,"default_after":null,"engines_after":[]}}}`))
		default:
			w.WriteHeader(202)
			_, _ = w.Write([]byte(`{"job_id":"j1","status":"pending"}`))
		}
	})
	noTerminal(t, false)
	defaults := map[string]string{"plan": "false", "switch": "false", "remove": "false", "force": "false", "no-dump": "false", "yes": "false"}
	run := func(engine string) error { return dbUninstallCmd.RunE(dbUninstallCmd, []string{engine}) }

	// Refused before any call: a name that is no server, nothing said, no --yes.
	if err := run("oracle"); err == nil || !strings.Contains(err.Error(), "mariadb, mysql or pgsql") {
		t.Errorf("oracle: %v", err)
	}
	if err := run("mariadb"); err == nil || !strings.Contains(err.Error(), "nobody is here to choose") {
		t.Errorf("nothing said: %v", err)
	}
	withFlags(t, dbUninstallCmd.Flags().Set, map[string]string{"remove": "true"}, defaults)
	if err := run("mariadb"); err == nil || !strings.Contains(err.Error(), "Add --yes") {
		t.Errorf("--remove without --yes: %v", err)
	}
	if len(*calls) != 0 {
		t.Fatalf("calls before a refusal: %+v", *calls)
	}

	withFlags(t, dbUninstallCmd.Flags().Set, map[string]string{"yes": "true", "force": "true", "no-dump": "true"}, defaults)
	if err := run("mariadb"); err != nil {
		t.Fatalf("--remove --force --no-dump --yes: %v", err)
	}
	_ = dbUninstallCmd.Flags().Set("remove", "false")
	_ = dbUninstallCmd.Flags().Set("force", "false")
	_ = dbUninstallCmd.Flags().Set("no-dump", "false")
	_ = dbUninstallCmd.Flags().Set("switch", "true")
	if err := run("mysql"); err != nil {
		t.Fatalf("--switch --yes: %v", err)
	}
	_ = dbUninstallCmd.Flags().Set("switch", "false")
	_ = dbUninstallCmd.Flags().Set("yes", "false")
	_ = dbUninstallCmd.Flags().Set("plan", "true")
	if err := run("pgsql"); err != nil {
		t.Fatalf("--plan: %v", err)
	}

	want := []apiCall{
		{"POST", "/api/dbs/engines/mariadb/uninstall", `{"action":"remove","force":true,"no_dump":true}`},
		{"GET", "/api/jobs/j1", ""},
		{"POST", "/api/dbs/engines/mysql/uninstall", `{"action":"switch"}`},
		{"GET", "/api/jobs/j1", ""},
		{"GET", "/api/dbs/engines/pgsql/uninstall", ""},
	}
	if !reflect.DeepEqual(*calls, want) {
		t.Errorf("calls: %+v", *calls)
	}
}

func TestDbEnginesSaysNoLocalServer(t *testing.T) {
	var with, without, older struct {
		Data dbEnginesData `json:"data"`
	}
	_ = json.Unmarshal([]byte(`{"data":{"default":"mariadb","local":true,"engines":[{"engine":"mariadb","status":"installed","port":3306,"default":true,"server":"mariadb","label":"MariaDB"}]}}`), &with)
	_ = json.Unmarshal([]byte(`{"data":{"default":null,"local":false,"engines":[]}}`), &without)
	_ = json.Unmarshal([]byte(`{"data":{"default":"mariadb","engines":[]}}`), &older)
	if dbEnginesNoLocal(with.Data) || !dbEnginesNoLocal(without.Data) {
		t.Error("local: false is a machine with no database server")
	}
	if dbEnginesNoLocal(older.Data) {
		t.Error("an API that does not say is not a machine without one")
	}
	if !strings.Contains(dbEnginesNoLocalNote, "No database server on this machine") {
		t.Error("the note")
	}
	// --json gives local back as the API sent it, and leaves it out when it did not.
	if b, _ := json.Marshal(without); !strings.Contains(string(b), `"local":false`) {
		t.Errorf("json: %s", b)
	}
	if b, _ := json.Marshal(older); strings.Contains(string(b), `"local"`) {
		t.Errorf("json of an older API: %s", b)
	}
}
