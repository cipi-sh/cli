package api

import (
	"fmt"
	"regexp"
	"strings"
)

// RDS, ElastiCache and SQS for an app (cipi/api 1.60.0, Cipi 5.32.0): its
// database on RDS, its cache (and sessions) on ElastiCache for Valkey, its
// jobs on SQS — the server's shared instance or one of the app's own.

// AwsDataMinAPI is the cipi/api version that has the routes.
const AwsDataMinAPI = "1.60.0"

var (
	awsDBClassRE    = regexp.MustCompile(`^db\.[a-z0-9]+\.[a-z0-9]+$`)
	awsCacheClassRE = regexp.MustCompile(`^cache\.[a-z0-9]+\.[a-z0-9]+$`)
	awsQueueRE      = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,35}$`)
)

// AwsDatabaseBody is the request of POST /apps/{name}/aws/database. copy
// false switches without copying; replace copies over what RDS holds.
func AwsDatabaseBody(dedicated bool, class string, storage int, copy, replace, force bool) (map[string]interface{}, error) {
	if !copy && replace {
		return nil, fmt.Errorf("--replace copies over what RDS holds: not with --no-copy")
	}
	if class != "" && (len(class) > 40 || !awsDBClassRE.MatchString(class)) {
		return nil, fmt.Errorf("invalid instance class %q: like db.t4g.micro, db.t4g.small, db.m7g.large", class)
	}
	if storage != 0 && (storage < 20 || storage > 6000) {
		return nil, fmt.Errorf("--storage is in GB, 20 to 6000")
	}
	body := map[string]interface{}{}
	if dedicated {
		body["dedicated"] = true
	}
	if class != "" {
		body["class"] = class
	}
	if storage != 0 {
		body["storage"] = storage
	}
	if !copy {
		body["copy"] = false
	}
	if replace {
		body["replace"] = true
	}
	if force {
		body["force"] = true
	}
	return body, nil
}

// AwsDatabaseOffBody: going back leaves what the app wrote on RDS since it
// moved there; the API asks for yes.
func AwsDatabaseOffBody() map[string]interface{} {
	return map[string]interface{}{"yes": true}
}

// AwsCacheBody is the request of POST /apps/{name}/aws/cache. sessions nil:
// as they are.
func AwsCacheBody(dedicated bool, class string, sessions *bool) (map[string]interface{}, error) {
	if class != "" && (len(class) > 40 || !awsCacheClassRE.MatchString(class)) {
		return nil, fmt.Errorf("invalid node type %q: like cache.t4g.micro, cache.t4g.small", class)
	}
	body := map[string]interface{}{}
	if dedicated {
		body["dedicated"] = true
	}
	if class != "" {
		body["class"] = class
	}
	if sessions != nil {
		body["sessions"] = *sessions
	}
	return body, nil
}

// AwsQueueNames splits --names: one to ten queues, once each, in their order
// (the first is the default queue).
func AwsQueueNames(csv string) ([]string, error) {
	var out []string
	seen := map[string]bool{}
	for _, q := range strings.Split(csv, ",") {
		q = strings.TrimSpace(q)
		if q == "" {
			continue
		}
		if !awsQueueRE.MatchString(q) {
			return nil, fmt.Errorf("invalid queue %q: lowercase letters, digits, - and _ (36 at most)", q)
		}
		if !seen[q] {
			seen[q] = true
			out = append(out, q)
		}
	}
	if len(out) == 0 || len(out) > 10 {
		return nil, fmt.Errorf("--names: one to ten queues, comma-separated (default,pdf)")
	}
	return out, nil
}

// AwsDatabase is the database of an app in GET /apps/{name}/aws (never a password).
type AwsDatabase struct {
	Instance string `json:"instance"`
	Engine   string `json:"engine"`
	Name     string `json:"name"`
	User     string `json:"user"`
	Attached bool   `json:"attached"`
	Pending  bool   `json:"pending"`
	Since    string `json:"since"`
	Copied   *bool  `json:"copied"`
	Shared   *bool  `json:"shared"`
	Class    string `json:"class"`
	Version  string `json:"version"`
	Status   string `json:"status"`
	Endpoint string `json:"endpoint"`
	Port     int    `json:"port"`
}

// AwsCache is the cache of an app in GET /apps/{name}/aws (never a password).
type AwsCache struct {
	Instance string `json:"instance"`
	User     string `json:"user"`
	Prefix   string `json:"prefix"`
	Sessions bool   `json:"sessions"`
	Attached bool   `json:"attached"`
	Pending  bool   `json:"pending"`
	Since    string `json:"since"`
	Shared   *bool  `json:"shared"`
	Class    string `json:"class"`
	Version  string `json:"version"`
	Status   string `json:"status"`
	Endpoint string `json:"endpoint"`
	Port     int    `json:"port"`
}

// AwsQueue is one queue of an app: its SQS name, its dead-letter queue, the
// jobs waiting and those being worked on.
type AwsQueue struct {
	Queue    string `json:"queue"`
	Name     string `json:"name"`
	DLQ      string `json:"dlq"`
	Waiting  *int   `json:"waiting"`
	InFlight *int   `json:"in_flight"`
}

// AwsQueues is the queues of an app in GET /apps/{name}/aws.
type AwsQueues struct {
	Names    []string   `json:"names"`
	Attached bool       `json:"attached"`
	Since    string     `json:"since"`
	Queues   []AwsQueue `json:"queues"`
}

// AwsInstance is an RDS or ElastiCache instance of the server.
type AwsInstance struct {
	ID        string   `json:"id"`
	Kind      string   `json:"kind"`
	Engine    string   `json:"engine"`
	Version   string   `json:"version"`
	Class     string   `json:"class"`
	Shared    bool     `json:"shared"`
	App       string   `json:"app"`
	Endpoint  string   `json:"endpoint"`
	Port      int      `json:"port"`
	Status    string   `json:"status"`
	CreatedAt string   `json:"created_at"`
	Apps      []string `json:"apps"`
}

// AwsInstances is GET /aws/instances.
type AwsInstances struct {
	Network *struct {
		VPC     string            `json:"vpc"`
		Subnets map[string]string `json:"subnets"`
		CIDRs   map[string]string `json:"cidrs"`
		SG      string            `json:"sg"`
	} `json:"network"`
	Instances []AwsInstance `json:"instances"`
}

// Label of an instance: "RDS mariadb 11.4.5" or "ElastiCache Valkey 8.0.1".
func (i AwsInstance) Label() string {
	if i.Kind == "cache" {
		return strings.TrimSpace("ElastiCache Valkey " + i.Version)
	}
	return strings.TrimSpace("RDS " + i.Engine + " " + i.Version)
}

// SharedLabel says shared or dedicated (and whose).
func (i AwsInstance) SharedLabel() string {
	if i.Shared {
		return "shared"
	}
	if i.App != "" {
		return "dedicated (" + i.App + ")"
	}
	return "dedicated"
}
