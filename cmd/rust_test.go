package cmd

import (
	"reflect"
	"testing"
)

func strPtr(s string) *string { return &s }

func TestRustSummary(t *testing.T) {
	got := rustSummary(rustStatus{})
	if len(got) != 1 || got[0][0] != "Rust" || got[0][1] == "" {
		t.Fatalf("not installed: %v", got)
	}
	got = rustSummary(rustStatus{Installed: true, Version: strPtr("1.99.0"), Cargo: strPtr("1.99.0"), Channel: "stable", MinVersion: strPtr("1.99"), MeetsMinimum: true})
	want := [][2]string{{"Rust", "1.99.0 (stable)"}, {"cargo", "1.99.0"}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("installed: %v, want %v", got, want)
	}
	got = rustSummary(rustStatus{Installed: true, Version: strPtr("1.98.0"), MinVersion: strPtr("1.99")})
	if len(got) != 2 || got[1][0] != "Needs" {
		t.Fatalf("an older Rust than Laravel Rust asks for is said: %v", got)
	}
}

func TestRustAppOptions(t *testing.T) {
	if got := rustAppOptions(rustApp{}); got != "-" {
		t.Fatalf("nothing on: %q", got)
	}
	if got := rustAppOptions(rustApp{Queue: true, Scheduler: true, SSR: true, Reverb: true}); got != "queue, scheduler, ssr, reverb" {
		t.Fatalf("everything on: %q", got)
	}
}

func TestHeldWhereAndFix(t *testing.T) {
	cases := []struct {
		name  string
		in    heldName
		where string
		fix   string
	}{
		{"no certificate", heldName{App: strPtr("crm"), HTTPS: true, Sockets: []string{"tcp4", "tcp6"}}, "HTTPS", "cipi-cli ssl install crm"},
		{"no certificate, HTTP/3 on", heldName{App: strPtr("crm"), HTTPS: true, HTTP3: true, Sockets: []string{"tcp4", "tcp6", "quic4", "quic6"}}, "HTTPS and HTTP/3", "cipi-cli ssl install crm"},
		{"a vhost without QUIC", heldName{App: strPtr("panel"), HTTP3: true, Sockets: []string{"quic4", "quic6"}}, "HTTP/3", ""},
		{"one address family", heldName{App: strPtr("crm"), HTTPS: true, Sockets: []string{"tcp6"}}, "tcp6", "cipi-cli ssl install crm"},
		{"a vhost that is not an app's", heldName{HTTPS: true, Sockets: []string{"tcp4", "tcp6"}}, "HTTPS", ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := heldWhere(tc.in); got != tc.where {
				t.Fatalf("heldWhere = %q, want %q", got, tc.where)
			}
			if got := heldFix(tc.in); got != tc.fix {
				t.Fatalf("heldFix = %q, want %q", got, tc.fix)
			}
		})
	}
}
