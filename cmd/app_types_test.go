package cmd

import (
	"reflect"
	"strings"
	"testing"
)

func TestResolveAppType(t *testing.T) {
	ok := []struct {
		name string
		in   appTypeFlags
		want string
	}{
		{"laravel", appTypeFlags{}, ""},
		{"custom", appTypeFlags{Custom: true}, ""},
		{"a node preset stays a preset", appTypeFlags{Framework: "next", Node: "ssr", Start: "npm run start"}, "next"},
		{"--wordpress", appTypeFlags{WordPress: true}, "wordpress"},
		{"--framework wordpress", appTypeFlags{Framework: "wordpress"}, "wordpress"},
		{"--wordpress --framework wordpress", appTypeFlags{WordPress: true, Framework: "wordpress"}, "wordpress"},
		{"--symfony with a database", appTypeFlags{Symfony: true, DB: "api"}, "symfony"},
		{"--rust", appTypeFlags{Rust: true}, "laravel-rust"},
		{"--rust --node ssr", appTypeFlags{Rust: true, Node: "ssr"}, "laravel-rust"},
		{"--rust without worker, scheduler or database", appTypeFlags{Rust: true, NoQueue: true, NoScheduler: true, NoDB: true}, "laravel-rust"},
		{"--no-db on a custom app", appTypeFlags{Custom: true, NoDB: true}, ""},
		{"--rust --ssr", appTypeFlags{Rust: true, SSR: true}, "laravel-rust"},
		{"--symfony with workers and the scheduler", appTypeFlags{Symfony: true, Worker: "high,async", Scheduler: true}, "symfony"},
	}
	for _, tc := range ok {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveAppType(tc.in)
			if err != nil || got != tc.want {
				t.Fatalf("resolveAppType = %q, %v; want %q", got, err, tc.want)
			}
		})
	}

	refused := []struct {
		name string
		in   appTypeFlags
		says string
	}{
		{"two types", appTypeFlags{WordPress: true, Symfony: true}, "exclude each other"},
		{"a type and another framework", appTypeFlags{Rust: true, Framework: "next"}, "--rust cannot be combined with --framework next"},
		{"wordpress and custom", appTypeFlags{WordPress: true, Custom: true}, "--custom or --octane"},
		{"symfony and octane", appTypeFlags{Symfony: true, Octane: "frankenphp"}, "--custom or --octane"},
		{"wordpress and node", appTypeFlags{WordPress: true, Node: "ssr"}, "served by PHP-FPM"},
		{"rust as a spa", appTypeFlags{Rust: true, Node: "spa"}, "is a server"},
		{"rust with a start command", appTypeFlags{Rust: true, Start: "node x"}, "starts the binary Cipi builds"},
		{"rust with an output folder", appTypeFlags{Framework: "laravel-rust", Output: "dist"}, "starts the binary Cipi builds"},
		{"db and no-db", appTypeFlags{WordPress: true, DB: "blog", NoDB: true}, "--db and --no-db"},
		{"no-queue on WordPress", appTypeFlags{WordPress: true, NoQueue: true}, "for Laravel Rust and Laravel Go apps"},
		{"no-scheduler on a Laravel app", appTypeFlags{NoScheduler: true}, "for Laravel Rust and Laravel Go apps"},
		{"ssr on Symfony", appTypeFlags{Symfony: true, SSR: true}, "for Laravel Rust and Laravel Go apps"},
		{"ssr on a Laravel app", appTypeFlags{SSR: true}, "for Laravel Rust and Laravel Go apps"},
		{"worker on a Laravel app", appTypeFlags{Worker: "async"}, "for Symfony apps"},
		{"worker on WordPress", appTypeFlags{WordPress: true, Worker: "async"}, "WordPress's cron already runs"},
		{"scheduler on WordPress", appTypeFlags{WordPress: true, Scheduler: true}, "WordPress's cron already runs"},
		{"worker on Laravel Rust", appTypeFlags{Rust: true, Worker: "async"}, "has its queue worker and scheduler on"},
		{"a worker that is not a transport name", appTypeFlags{Symfony: true, Worker: "a b;c"}, "transport names separated by commas"},
	}
	for _, tc := range refused {
		t.Run(tc.name, func(t *testing.T) {
			got, err := resolveAppType(tc.in)
			if err == nil || !strings.Contains(err.Error(), tc.says) {
				t.Fatalf("resolveAppType = %q, %v; want an error with %q", got, err, tc.says)
			}
		})
	}
}

func TestAppTypeBody(t *testing.T) {
	cases := []struct {
		name      string
		framework string
		docroot   string
		flags     appTypeFlags
		want      map[string]interface{}
	}{
		{"laravel: nothing", "", "", appTypeFlags{}, map[string]interface{}{}},
		{"a node preset is left to the caller", "next", "", appTypeFlags{}, map[string]interface{}{}},
		{"bedrock", "wordpress", "web", appTypeFlags{}, map[string]interface{}{"framework": "wordpress", "docroot": "web"}},
		{"symfony without a database", "symfony", "", appTypeFlags{NoDB: true}, map[string]interface{}{"framework": "symfony", "no_db": true}},
		{"rust: on by default, so nothing is sent", "laravel-rust", "", appTypeFlags{}, map[string]interface{}{"framework": "laravel-rust"}},
		{"rust: off is said", "laravel-rust", "ignored", appTypeFlags{NoQueue: true, NoScheduler: true}, map[string]interface{}{"framework": "laravel-rust", "queue": false, "scheduler": false}},
		{"custom with --no-db", "", "", appTypeFlags{Custom: true, NoDB: true}, map[string]interface{}{"no_db": true}},
		{"rust with Inertia SSR", "laravel-rust", "", appTypeFlags{SSR: true}, map[string]interface{}{"framework": "laravel-rust", "ssr": true}},
		{"symfony with workers", "symfony", "", appTypeFlags{Worker: "high,async", Scheduler: true}, map[string]interface{}{"framework": "symfony", "worker": "high,async", "scheduler": true}},
		{"wordpress: a worker is never sent", "wordpress", "", appTypeFlags{Worker: "async", SSR: true}, map[string]interface{}{"framework": "wordpress"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			body := map[string]interface{}{}
			appTypeBody(body, tc.framework, tc.docroot, tc.flags)
			if !reflect.DeepEqual(body, tc.want) {
				t.Fatalf("body = %v, want %v", body, tc.want)
			}
		})
	}
}

func TestOnOff(t *testing.T) {
	for in, want := range map[string]bool{"on": true, "ON": true, "true": true, "yes": true, "1": true, "off": false, " off ": false, "false": false, "no": false, "0": false} {
		got, err := onOff(in)
		if err != nil || got != want {
			t.Errorf("onOff(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	for _, in := range []string{"", "maybe", "2"} {
		if _, err := onOff(in); err == nil {
			t.Errorf("onOff(%q): expected an error", in)
		}
	}
}

func TestAppTypeName(t *testing.T) {
	cases := []struct {
		app  map[string]interface{}
		want string
	}{
		{map[string]interface{}{}, "Laravel"},
		{map[string]interface{}{"octane": "frankenphp"}, "Laravel (Octane)"},
		{map[string]interface{}{"custom": true}, "Custom"},
		{map[string]interface{}{"custom": true, "framework": "wordpress"}, "WordPress"},
		{map[string]interface{}{"custom": true, "framework": "symfony"}, "Symfony"},
		{map[string]interface{}{"custom": true, "node": true, "node_mode": "ssr", "framework": "laravel-rust"}, "Laravel Rust"},
		{map[string]interface{}{"custom": true, "node": true, "node_mode": "spa"}, "Node (spa)"},
		// An older panel does not say framework: what it does say still reads right.
		{map[string]interface{}{"custom": true, "node": true, "framework": nil}, "Node"},
	}
	for _, tc := range cases {
		if got := appTypeName(tc.app); got != tc.want {
			t.Errorf("appTypeName(%v) = %q, want %q", tc.app, got, tc.want)
		}
	}
}
