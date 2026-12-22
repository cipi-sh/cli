package cmd

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReleaseAssetName(t *testing.T) {
	cases := map[[2]string]string{
		{"linux", "amd64"}:   "cipi-cli-linux-amd64",
		{"darwin", "arm64"}:  "cipi-cli-darwin-arm64",
		{"windows", "amd64"}: "cipi-cli-windows-amd64.exe",
		{"windows", "arm64"}: "cipi-cli-windows-arm64.exe",
	}
	for in, want := range cases {
		if got := releaseAssetName(in[0], in[1]); got != want {
			t.Errorf("releaseAssetName(%q, %q) = %q, want %q", in[0], in[1], got, want)
		}
	}
}

func TestReplaceBinaryOnUnix(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "cipi-cli")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replaceBinaryOn("linux", exe, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new" {
		t.Errorf("binary = %q, want new", b)
	}
	if _, err := os.Stat(exe + ".old"); !os.IsNotExist(err) {
		t.Errorf("a .old file was left: %v", err)
	}
}

func TestReplaceBinaryOnWindowsKeepsTheRunningOneAside(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "cipi-cli.exe")
	if err := os.WriteFile(exe, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	// A .old from an earlier update is replaced.
	if err := os.WriteFile(exe+".old", []byte("older"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := replaceBinaryOn("windows", exe, []byte("new")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new" {
		t.Errorf("binary = %q, want new", b)
	}
	if b, _ := os.ReadFile(exe + ".old"); string(b) != "old" {
		t.Errorf(".old = %q, want the binary that was running", b)
	}
	entries, _ := os.ReadDir(filepath.Dir(exe))
	if len(entries) != 2 {
		t.Errorf("%d files in the folder, want the binary and its .old", len(entries))
	}
}
