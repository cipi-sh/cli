package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type memKeychain map[string]string

func (m memKeychain) Get(a string) (string, error) {
	v, ok := m[a]
	if !ok {
		return "", fmt.Errorf("not found")
	}
	return v, nil
}
func (m memKeychain) Set(a, s string) error { m[a] = s; return nil }
func (m memKeychain) Delete(a string) error { delete(m, a); return nil }

func withHome(t *testing.T, keychainOn bool) memKeychain {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("CIPI_NO_KEYCHAIN", "")
	mem := memKeychain{}
	prevKC, prevAvail := keychain, keychainAvailable
	keychain, keychainAvailable = mem, keychainOn
	t.Cleanup(func() { keychain, keychainAvailable = prevKC, prevAvail })
	return mem
}

func rawFile(t *testing.T) fileConfig {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), ".cipi", "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	var fc fileConfig
	if err := json.Unmarshal(data, &fc); err != nil {
		t.Fatal(err)
	}
	return fc
}

func TestSaveProfileKeepsTokenInKeychain(t *testing.T) {
	mem := withHome(t, true)
	if err := SaveProfile("prod", &Profile{Endpoint: "https://vps.example.com", Token: "secret-1"}); err != nil {
		t.Fatal(err)
	}
	fc := rawFile(t)
	if got := fc.Profiles["prod"]; got.Token != "" || got.TokenRef != TokenRefKeychain {
		t.Fatalf("config.json must not hold the token, got %+v", got)
	}
	if mem["prod"] != "secret-1" {
		t.Fatalf("token not in keychain: %v", mem)
	}
	p, err := LoadNamed("prod")
	if err != nil || p.Token != "secret-1" {
		t.Fatalf("LoadNamed = %+v, %v", p, err)
	}
	if TokenLocation("prod") != TokenRefKeychain {
		t.Fatal("expected keychain location")
	}
	if err := DeleteProfile("prod"); err != nil {
		t.Fatal(err)
	}
	if _, ok := mem["prod"]; ok {
		t.Fatal("keychain item not removed with the profile")
	}
}

func TestSaveProfileWithoutKeychain(t *testing.T) {
	withHome(t, false)
	if err := SaveProfile("prod", &Profile{Endpoint: "https://vps.example.com", Token: "secret-1"}); err != nil {
		t.Fatal(err)
	}
	if got := rawFile(t).Profiles["prod"]; got.Token != "secret-1" || got.TokenRef != "" {
		t.Fatalf("expected plain token, got %+v", got)
	}
}

func TestNoKeychainEnv(t *testing.T) {
	withHome(t, true)
	t.Setenv("CIPI_NO_KEYCHAIN", "1")
	if KeychainEnabled() {
		t.Fatal("CIPI_NO_KEYCHAIN=1 must turn the keychain off")
	}
}

func TestMoveTokensToKeychain(t *testing.T) {
	withHome(t, false)
	_ = SaveProfile("prod", &Profile{Endpoint: "https://a.example.com", Token: "t-a"})
	_ = SaveProfile("staging", &Profile{Endpoint: "https://b.example.com", Token: "t-b"})

	mem := memKeychain{}
	keychain, keychainAvailable = mem, true

	moved, err := MoveTokensToKeychain()
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(moved, ",") != "prod,staging" {
		t.Fatalf("moved = %v", moved)
	}
	for _, p := range rawFile(t).Profiles {
		if p.Token != "" {
			t.Fatalf("token left in config.json: %+v", p)
		}
	}
	p, err := LoadNamed("staging")
	if err != nil || p.Token != "t-b" {
		t.Fatalf("LoadNamed = %+v, %v", p, err)
	}
	again, err := MoveTokensToKeychain()
	if err != nil || len(again) != 0 {
		t.Fatalf("second run moved %v, %v", again, err)
	}
}

func TestReservedProfileName(t *testing.T) {
	if err := ValidateProfileName("local"); err == nil {
		t.Fatal(`"local" must be reserved`)
	}
	if err := ValidateProfileName("prod"); err != nil {
		t.Fatal(err)
	}
}

func TestTokenFunctions(t *testing.T) {
	mem := withHome(t, true)
	if err := StoreToken("desk", "t-1"); err != nil {
		t.Fatal(err)
	}
	if got, err := ReadToken("desk"); err != nil || got != "t-1" {
		t.Fatalf("ReadToken = %q, %v", got, err)
	}
	if err := ForgetToken("desk"); err != nil || len(mem) != 0 {
		t.Fatalf("ForgetToken left %v, %v", mem, err)
	}
	keychainAvailable = false
	if err := StoreToken("desk", "t"); err != ErrKeychainUnavailable {
		t.Fatalf("want ErrKeychainUnavailable, got %v", err)
	}
}
