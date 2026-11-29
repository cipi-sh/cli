package cmd

import (
	"encoding/json"
	"testing"
)

// Cipi 5.20.0 / cipi/api 1.50: the page cache on disk or in memory, and the
// WordPress object cache of an app.

func TestCacheStorageIsMemoryOrDisk(t *testing.T) {
	for in, want := range map[string]string{"memory": "memory", "RAM": "memory", " tmpfs ": "memory", "disk": "disk"} {
		if got, err := cacheStorageWord(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "ssd", "memory;id", "nvme"} {
		if _, err := cacheStorageWord(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestCacheOnSendsTheStorageOnlyWhenGiven(t *testing.T) {
	body, err := cacheOnBody("", "", nil, nil)
	if err != nil || len(body) != 1 {
		t.Fatalf("plain on: %v %v", body, err)
	}
	body, err = cacheOnBody("", "512m", nil, nil, "memory")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := json.Marshal(body)
	if string(raw) != `{"enabled":true,"size":"512m","storage":"memory"}` {
		t.Errorf("body: %s", raw)
	}
	if _, err := cacheOnBody("", "", nil, nil, "ssd"); err == nil {
		t.Error("a storage that is neither memory nor disk was sent")
	}
}

func TestWhereThePagesAre(t *testing.T) {
	for _, c := range []struct {
		c    pageCache
		want string
	}{
		{pageCache{}, "on disk"},
		{pageCache{Storage: "disk"}, "on disk"},
		{pageCache{Storage: "memory", InMemory: true}, "in memory"},
		{pageCache{Storage: "memory"}, "on disk (memory asked, not mounted)"},
	} {
		if got := c.c.where(); got != c.want {
			t.Errorf("%+v: %q", c.c, got)
		}
	}
	var c pageCache
	if err := json.Unmarshal([]byte(`{"storage":"memory","in_memory":true,"memory":{"tmpfs_mb":320,"ram_mb":4096,"share_percent":25,"limit_mb":1024,"others_mb":64}}`), &c); err != nil || c.Memory == nil || c.Memory.TmpfsMB != 320 || c.Memory.LimitMB != 1024 {
		t.Errorf("memory: %+v %v", c.Memory, err)
	}
}

func TestObjectCacheMemoryIsWhatValkeyTakes(t *testing.T) {
	for in, want := range map[string]string{"64m": "64mb", "64MB": "64mb", "1g": "1gb", "1GB": "1gb", "16mb": "16mb", "8gb": "8gb", " 256mb ": "256mb"} {
		if got, err := objectCacheMemory(in); err != nil || got != want {
			t.Errorf("%q: %q %v", in, got, err)
		}
	}
	for _, bad := range []string{"", "15mb", "9gb", "8193mb", "64", "64 mb", "64kb", "64mb;id", "-64mb"} {
		if _, err := objectCacheMemory(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestObjectCacheState(t *testing.T) {
	running := "running"
	stopped := "stopped"
	base := func() objectCache {
		o := objectCache{Supported: true, WordPress: true, Enabled: true, Dropin: "redis-cache", Instance: &running}
		o.Config.State = "on"
		return o
	}
	o := base()
	if o.state() != "on — WordPress uses it" {
		t.Errorf("ready: %q", o.state())
	}
	o = base()
	o.Dropin = "none"
	if o.state() != "on — one step left in WordPress" {
		t.Errorf("plugin: %q", o.state())
	}
	o = base()
	o.Instance = &stopped
	if o.state() != "on — its Valkey is not running" {
		t.Errorf("stopped: %q", o.state())
	}
	o = base()
	o.Enabled = false
	o.Config.State = "disabled"
	if o.state() != "off (WP_REDIS_DISABLED while the drop-in is there)" {
		t.Errorf("disabled: %q", o.state())
	}
	if (objectCache{Supported: true}).state() != "n/a (no WordPress)" || (objectCache{}).state() != "n/a (not a custom PHP app)" {
		t.Error("not WordPress, not a custom app")
	}
	var parsed objectCacheResponse
	if err := json.Unmarshal([]byte(`{"data":{"app":"blog","supported":true,"wordpress":true,"enabled":true,"memory":"64mb","port":6402,"keys":812,"hit_ratio":94.7,"config":{"path":"/home/blog/htdocs/wp-config.php","state":"on","conflict":null},"dropin":"none","instance":"running"}}`), &parsed); err != nil || parsed.Data.Port == nil || *parsed.Data.Port != 6402 || *parsed.Data.HitRatio != 94.7 {
		t.Errorf("parse: %+v %v", parsed.Data, err)
	}
}

func TestTheCacheCommandHasStorageAndObject(t *testing.T) {
	names := map[string]bool{}
	for _, c := range cacheCmd.Commands() {
		names[c.Name()] = true
	}
	if !names["storage"] || !names["object"] {
		t.Errorf("cache subcommands: %v", names)
	}
	sub := map[string]bool{}
	for _, c := range cacheObjectCmd.Commands() {
		sub[c.Name()] = true
	}
	for _, n := range []string{"show", "on", "off", "flush"} {
		if !sub[n] {
			t.Errorf("cache object %s is missing", n)
		}
	}
	if cacheOnCmd.Flags().Lookup("storage") == nil || cacheObjectOnCmd.Flags().Lookup("memory") == nil {
		t.Error("flags: --storage on cache on, --memory on cache object on")
	}
	if objectCachePath("blog", "/flush") != "/api/apps/blog/cache/object/flush" || objectCachePath("a b", "") != "/api/apps/a%20b/cache/object" {
		t.Errorf("paths: %s", objectCachePath("blog", "/flush"))
	}
}
