package api

import (
	"reflect"
	"testing"
)

func TestAwsDatabaseBody(t *testing.T) {
	b, err := AwsDatabaseBody(false, "", 0, true, false, false)
	if err != nil || len(b) != 0 {
		t.Fatalf("defaults: %v %v", b, err)
	}
	b, err = AwsDatabaseBody(true, "db.m7g.large", 100, true, true, true)
	if err != nil || !reflect.DeepEqual(b, map[string]interface{}{"dedicated": true, "class": "db.m7g.large", "storage": 100, "replace": true, "force": true}) {
		t.Fatalf("everything: %v %v", b, err)
	}
	b, err = AwsDatabaseBody(false, "", 0, false, false, false)
	if err != nil || !reflect.DeepEqual(b, map[string]interface{}{"copy": false}) {
		t.Fatalf("no copy: %v %v", b, err)
	}
	for _, c := range []struct {
		class         string
		storage       int
		copy, replace bool
	}{
		{"cache.t4g.micro", 0, true, false}, {"db.t4g.micro';id", 0, true, false}, {"", 10, true, false}, {"", 7000, true, false}, {"", 0, false, true},
	} {
		if _, err := AwsDatabaseBody(false, c.class, c.storage, c.copy, c.replace, false); err == nil {
			t.Errorf("accepted %+v", c)
		}
	}
	if !reflect.DeepEqual(AwsDatabaseOffBody(), map[string]interface{}{"yes": true}) {
		t.Error("off: yes")
	}
}

func TestAwsCacheBody(t *testing.T) {
	on, off := true, false
	if b, err := AwsCacheBody(false, "", nil); err != nil || len(b) != 0 {
		t.Fatalf("defaults: %v %v", b, err)
	}
	if b, _ := AwsCacheBody(true, "cache.t4g.small", &on); !reflect.DeepEqual(b, map[string]interface{}{"dedicated": true, "class": "cache.t4g.small", "sessions": true}) {
		t.Errorf("sessions on: %v", b)
	}
	if b, _ := AwsCacheBody(false, "", &off); !reflect.DeepEqual(b, map[string]interface{}{"sessions": false}) {
		t.Errorf("sessions off: %v", b)
	}
	if _, err := AwsCacheBody(false, "db.t4g.micro", nil); err == nil {
		t.Error("a db class for a cache")
	}
}

func TestAwsQueueNames(t *testing.T) {
	n, err := AwsQueueNames(" default, pdf-high_1 ,default")
	if err != nil || !reflect.DeepEqual(n, []string{"default", "pdf-high_1"}) {
		t.Fatalf("names: %v %v", n, err)
	}
	for _, bad := range []string{"", ",", "Pdf", "a,b,c,d,e,f,g,h,i,j,k", "qqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqqq"} {
		if _, err := AwsQueueNames(bad); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}

func TestAwsInstanceLabels(t *testing.T) {
	db := AwsInstance{Kind: "database", Engine: "mariadb", Version: "11.4.5", Shared: true}
	c := AwsInstance{Kind: "cache", Version: "8.0.1", App: "shop"}
	if db.Label() != "RDS mariadb 11.4.5" || db.SharedLabel() != "shared" || c.Label() != "ElastiCache Valkey 8.0.1" || c.SharedLabel() != "dedicated (shop)" {
		t.Errorf("labels: %s %s %s %s", db.Label(), db.SharedLabel(), c.Label(), c.SharedLabel())
	}
}
