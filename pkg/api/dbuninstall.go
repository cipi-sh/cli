package api

import (
	"encoding/json"
	"fmt"
	"net/url"
)

// A database server uninstalled from the API (Cipi 5.34.0, cipi/api 1.62):
// replaced by the other server of port 3306 — MariaDB by MySQL, MySQL by
// MariaDB — or removed, for a machine whose apps read their database
// elsewhere (RDS).
const DbUninstallMinAPI = DeployKeyMinAPI

// The two things an uninstall does.
const (
	DbUninstallRemove = "remove"
	DbUninstallSwitch = "switch"
)

// DbUninstallApp is an app and where its .env reads its database: "local",
// a host name, "rds", "sqlite".
type DbUninstallApp struct {
	App      string `json:"app"`
	Database string `json:"database"`
}

// DbUninstallSwitchPlan: the other server of port 3306. Possible only on a
// server with no databases and no apps there — data is not converted.
type DbUninstallSwitchPlan struct {
	To       string `json:"to"`
	Label    string `json:"label"`
	Possible bool   `json:"possible"`
}

// DbUninstallRemovePlan: what a removal needs and leaves. DefaultAfter is the
// default engine afterwards, nil when no database server is left.
type DbUninstallRemovePlan struct {
	NeedsForce   bool     `json:"needs_force"`
	DefaultAfter *string  `json:"default_after"`
	EnginesAfter []string `json:"engines_after"`
}

// DbUninstallPlan is GET /api/dbs/engines/{engine}/uninstall: read-only.
type DbUninstallPlan struct {
	Engine  string `json:"engine"`
	Server  string `json:"server"`
	Label   string `json:"label"`
	Default bool   `json:"default"`
	// Answers is false when the server does not answer: its databases are not
	// known, and a removal then goes without the last dump.
	Answers   bool             `json:"answers"`
	Databases []string         `json:"databases"`
	Registry  []string         `json:"registry"`
	Apps      []DbUninstallApp `json:"apps"`
	// AppsLocal are the apps whose .env still points at this server: they
	// stop working when it is removed.
	AppsLocal     []string               `json:"apps_local"`
	AppsElsewhere []string               `json:"apps_elsewhere"`
	Switch        *DbUninstallSwitchPlan `json:"switch"`
	Remove        DbUninstallRemovePlan  `json:"remove"`
}

// CanSwitch: the server can be replaced by the other one of port 3306.
func (p DbUninstallPlan) CanSwitch() bool {
	return p.Switch != nil && p.Switch.Possible
}

// DbUninstallResult is the result of the job of an uninstall.
type DbUninstallResult struct {
	Engine string `json:"engine"`
	// Action: removed or switched.
	Action    string   `json:"action"`
	From      string   `json:"from,omitempty"`
	Server    string   `json:"server"`
	Installed bool     `json:"installed"`
	Databases []string `json:"databases,omitempty"`
	// Dumps is the directory of the last dump of every database; DataKept
	// where the data directory was moved (it is not deleted).
	Dumps         *string  `json:"dumps,omitempty"`
	DataKept      *string  `json:"data_kept,omitempty"`
	AppsLocal     []string `json:"apps_local,omitempty"`
	AppsElsewhere []string `json:"apps_elsewhere,omitempty"`
	// Default is the default engine afterwards: nil when no database server
	// is left on the machine.
	Default *string  `json:"default,omitempty"`
	Engines []string `json:"engines,omitempty"`
}

// DbUninstallPath is /api/dbs/engines/{engine}/uninstall. The name is the
// server that runs: mariadb or mysql for port 3306, pgsql.
func DbUninstallPath(engine string) (string, error) {
	switch engine {
	case "mariadb", "mysql", "pgsql":
		return "/api/dbs/engines/" + url.PathEscape(engine) + "/uninstall", nil
	}
	return "", fmt.Errorf("mariadb, mysql or pgsql, not %q", engine)
}

// DbUninstallBody is the body of POST …/uninstall. force — apps still read
// this server — and noDump — no last dump — are of a removal only.
func DbUninstallBody(action string, force, noDump bool) (map[string]interface{}, error) {
	switch action {
	case DbUninstallRemove:
		body := map[string]interface{}{"action": action}
		if force {
			body["force"] = true
		}
		if noDump {
			body["no_dump"] = true
		}
		return body, nil
	case DbUninstallSwitch:
		if force || noDump {
			return nil, fmt.Errorf("--force and --no-dump are of a removal: a server is replaced only when it has no databases")
		}
		return map[string]interface{}{"action": action}, nil
	}
	return nil, fmt.Errorf("remove or switch, not %q", action)
}

// DbUninstallPlan reads what uninstalling a database server would do.
func (c *Client) DbUninstallPlan(engine string) (*DbUninstallPlan, error) {
	path, err := DbUninstallPath(engine)
	if err != nil {
		return nil, err
	}
	var raw json.RawMessage
	if err := c.Get(path, &raw); err != nil {
		return nil, err
	}
	var plan DbUninstallPlan
	if err := json.Unmarshal(dataOf(raw), &plan); err != nil {
		return nil, fmt.Errorf("parsing response: %w", err)
	}
	return &plan, nil
}

// DbUninstallResultOf reads the result of the job of an uninstall.
func DbUninstallResultOf(job *JobStatus) (*DbUninstallResult, bool) {
	if job == nil || job.Result == nil {
		return nil, false
	}
	raw, err := json.Marshal(job.Result)
	if err != nil {
		return nil, false
	}
	var res DbUninstallResult
	if json.Unmarshal(dataOf(raw), &res) != nil || res.Action == "" {
		return nil, false
	}
	return &res, true
}
