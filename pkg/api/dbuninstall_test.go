package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
)

const dbUninstallPlanJSON = `{"engine":"mariadb","server":"mariadb","label":"MariaDB","default":true,"answers":true,
"databases":["shop","wpdb"],"registry":["shop"],
"apps":[{"app":"shop","database":"local"},{"app":"ext","database":"prod.abc.rds.amazonaws.com"},{"app":"rds","database":"rds"},{"app":"lite","database":"sqlite"}],
"apps_local":["shop"],"apps_elsewhere":["ext","rds","lite"],
"switch":{"to":"mysql","label":"MySQL","possible":false},
"remove":{"needs_force":true,"default_after":null,"engines_after":[]}}`

func TestDbUninstallPath(t *testing.T) {
	for _, e := range []string{"mariadb", "mysql", "pgsql"} {
		if p, err := DbUninstallPath(e); err != nil || p != "/api/dbs/engines/"+e+"/uninstall" {
			t.Errorf("%s: %s %v", e, p, err)
		}
	}
	for _, bad := range []string{"", "postgres", "mariadb/../x", "--remove", "MariaDB"} {
		if _, err := DbUninstallPath(bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestDbUninstallBody(t *testing.T) {
	for _, c := range []struct {
		action        string
		force, noDump bool
		want          map[string]interface{}
	}{
		{"remove", false, false, map[string]interface{}{"action": "remove"}},
		{"remove", true, false, map[string]interface{}{"action": "remove", "force": true}},
		{"remove", true, true, map[string]interface{}{"action": "remove", "force": true, "no_dump": true}},
		{"switch", false, false, map[string]interface{}{"action": "switch"}},
	} {
		b, err := DbUninstallBody(c.action, c.force, c.noDump)
		if err != nil || !reflect.DeepEqual(b, c.want) {
			t.Errorf("%+v: %v %v", c, b, err)
		}
	}
	for _, c := range []struct {
		action        string
		force, noDump bool
	}{{"switch", true, false}, {"switch", false, true}, {"", false, false}, {"purge", false, false}} {
		if _, err := DbUninstallBody(c.action, c.force, c.noDump); err == nil {
			t.Errorf("accepted: %+v", c)
		}
	}
}

func TestDbUninstallPlanAndJob(t *testing.T) {
	type call struct{ method, path, body string }
	var calls []call
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		calls = append(calls, call{r.Method, r.URL.Path, strings.TrimSpace(string(b))})
		switch {
		case r.URL.Path == "/api/jobs/j1":
			_, _ = w.Write([]byte(`{"data":{"id":"j1","status":"completed","result":{"engine":"mariadb","action":"removed","server":"mariadb","installed":false,
"databases":["shop"],"dumps":"/var/backups/cipi-db-uninstall/mariadb-20261217120000","data_kept":"/var/lib/mysql.mariadb-removed-20261217120000",
"apps_local":[],"apps_elsewhere":["ext"],"default":null,"engines":[]}}}`))
		case r.Method == "GET":
			_, _ = w.Write([]byte(`{"data":` + dbUninstallPlanJSON + `}`))
		default:
			w.WriteHeader(202)
			_, _ = w.Write([]byte(`{"job_id":"j1","status":"pending"}`))
		}
	}))
	defer srv.Close()
	c := &Client{BaseURL: srv.URL, Token: "t", HTTPClient: srv.Client()}

	plan, err := c.DbUninstallPlan("mariadb")
	if err != nil {
		t.Fatal(err)
	}
	if plan.Label != "MariaDB" || !plan.Default || !plan.Answers || len(plan.Databases) != 2 || len(plan.Apps) != 4 {
		t.Errorf("plan: %+v", plan)
	}
	if plan.CanSwitch() || plan.Switch == nil || plan.Switch.To != "mysql" || !plan.Remove.NeedsForce || plan.Remove.DefaultAfter != nil {
		t.Errorf("switch and remove: %+v %+v", plan.Switch, plan.Remove)
	}
	if !reflect.DeepEqual(plan.AppsLocal, []string{"shop"}) || !reflect.DeepEqual(plan.AppsElsewhere, []string{"ext", "rds", "lite"}) {
		t.Errorf("apps: %v %v", plan.AppsLocal, plan.AppsElsewhere)
	}
	if _, err := c.DbUninstallPlan("oracle"); err == nil {
		t.Error("oracle asked of the API")
	}

	path, _ := DbUninstallPath("mariadb")
	body, _ := DbUninstallBody(DbUninstallRemove, true, false)
	job, err := c.DoAsyncAndWaitResult("POST", path, body)
	if err != nil {
		t.Fatal(err)
	}
	res, ok := DbUninstallResultOf(job)
	if !ok || res.Action != "removed" || res.Installed || res.Default != nil || len(res.Engines) != 0 {
		t.Fatalf("result: %+v %v", res, ok)
	}
	if *res.Dumps != "/var/backups/cipi-db-uninstall/mariadb-20261217120000" || *res.DataKept != "/var/lib/mysql.mariadb-removed-20261217120000" {
		t.Errorf("dumps, data: %v %v", *res.Dumps, *res.DataKept)
	}

	want := []call{
		{"GET", "/api/dbs/engines/mariadb/uninstall", ""},
		{"POST", "/api/dbs/engines/mariadb/uninstall", `{"action":"remove","force":true}`},
		{"GET", "/api/jobs/j1", ""},
	}
	if !reflect.DeepEqual(calls, want) {
		t.Errorf("calls: %+v", calls)
	}
}

func TestDbUninstallResultOf(t *testing.T) {
	sw, ok := DbUninstallResultOf(&JobStatus{Result: map[string]interface{}{"engine": "mariadb", "action": "switched", "from": "mariadb", "server": "mysql", "installed": true}})
	if !ok || sw.From != "mariadb" || sw.Server != "mysql" || !sw.Installed {
		t.Errorf("switched: %+v %v", sw, ok)
	}
	// Under "data", as some jobs give their result.
	if r, ok := DbUninstallResultOf(&JobStatus{Result: map[string]interface{}{"data": map[string]interface{}{"action": "removed", "default": "pgsql"}}}); !ok || *r.Default != "pgsql" {
		t.Errorf("under data: %+v %v", r, ok)
	}
	for _, job := range []*JobStatus{nil, {}, {Result: "done"}, {Result: map[string]interface{}{"success": true}}} {
		if _, ok := DbUninstallResultOf(job); ok {
			t.Errorf("a result read out of %+v", job)
		}
	}
}

func TestDbUninstallPlanSwitch(t *testing.T) {
	if (DbUninstallPlan{}).CanSwitch() {
		t.Error("pgsql has no other server")
	}
	if !(DbUninstallPlan{Switch: &DbUninstallSwitchPlan{To: "mysql", Possible: true}}).CanSwitch() {
		t.Error("an empty MariaDB can be replaced")
	}
}
