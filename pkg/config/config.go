package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

const (
	configDir  = ".cipi"
	configFile = "config.json"
)

var profileNamePattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_-]*$`)

type Profile struct {
	Endpoint string `json:"endpoint"`
	Token    string `json:"token,omitempty"`
	// TokenRef is "keychain" when the token is kept in the macOS Keychain
	// (service KeychainService, account = profile name) instead of Token.
	TokenRef string `json:"token_ref,omitempty"`
}

// reservedProfileNames are words cipi-cli reads as commands, never as a
// server: "local" is the namespace of the local environment (Cipi Desktop).
var reservedProfileNames = map[string]struct{}{
	"local": {},
}

type fileConfig struct {
	Profiles map[string]Profile `json:"profiles"`
	Default  string             `json:"default,omitempty"`

	// Legacy single-server format (migrated automatically).
	Endpoint string `json:"endpoint,omitempty"`
	Token    string `json:"token,omitempty"`
}

var activeProfile string

func Dir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, configDir)
}

func Path() string {
	return filepath.Join(Dir(), configFile)
}

func SetActiveProfile(name string) {
	activeProfile = name
}

func ActiveProfile() string {
	return activeProfile
}

func ValidateProfileName(name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return fmt.Errorf("profile name is required")
	}
	if !profileNamePattern.MatchString(name) {
		return fmt.Errorf("invalid profile name %q — use letters, numbers, hyphens, and underscores", name)
	}
	if _, reserved := reservedProfileNames[strings.ToLower(name)]; reserved {
		return fmt.Errorf("%q is reserved by cipi-cli — pick another profile name", name)
	}
	return nil
}

func Load() (*Profile, error) {
	profile, _, err := LoadWithName()
	return profile, err
}

// LoadWithName returns the active/default profile and its name.
func LoadWithName() (*Profile, string, error) {
	fc, err := readFile()
	if err != nil {
		return nil, "", err
	}

	name := activeProfile
	if name == "" {
		name = fc.Default
	}
	if name == "" && len(fc.Profiles) == 1 {
		for k := range fc.Profiles {
			name = k
			break
		}
	}
	if name == "" {
		return nil, "", fmt.Errorf("no server selected — use 'cipi-cli <profile> <command>', set a default with 'cipi-cli profiles use <name>', or add one with 'cipi-cli configure --profile <name>'")
	}

	return profileByName(fc, name)
}

// LoadNamed loads a specific server profile by name.
func LoadNamed(name string) (*Profile, error) {
	if err := ValidateProfileName(name); err != nil {
		return nil, err
	}
	fc, err := readFile()
	if err != nil {
		return nil, err
	}
	profile, _, err := profileByName(fc, name)
	return profile, err
}

func profileByName(fc *fileConfig, name string) (*Profile, string, error) {
	profile, ok := fc.Profiles[name]
	if !ok {
		return nil, "", fmt.Errorf("server profile %q not found — run 'cipi-cli profiles' to list servers", name)
	}
	if err := resolveToken(name, &profile); err != nil {
		return nil, "", err
	}
	if profile.Endpoint == "" || profile.Token == "" {
		return nil, "", fmt.Errorf("server profile %q is incomplete — run 'cipi-cli configure --profile %s' or 'cipi-cli profiles add %s'", name, name, name)
	}
	return &profile, name, nil
}

// resolveToken fills Token from the Keychain for a profile that keeps it there.
func resolveToken(name string, profile *Profile) error {
	if profile.TokenRef != TokenRefKeychain || profile.Token != "" {
		return nil
	}
	token, err := keychain.Get(name)
	if err != nil {
		return err
	}
	profile.Token = token
	return nil
}

func readFile() (*fileConfig, error) {
	data, err := os.ReadFile(Path())
	if err != nil {
		if os.IsNotExist(err) {
			return nil, fmt.Errorf("not configured — add a server with 'cipi-cli configure --profile <name>' (or 'cipi-cli profiles add <name>')")
		}
		return nil, fmt.Errorf("reading config: %w", err)
	}

	var fc fileConfig
	if err := json.Unmarshal(data, &fc); err != nil {
		return nil, fmt.Errorf("parsing config: %w", err)
	}

	if fc.Profiles == nil {
		fc.Profiles = make(map[string]Profile)
	}

	if fc.Endpoint != "" && fc.Token != "" && len(fc.Profiles) == 0 {
		fc.Profiles["default"] = Profile{
			Endpoint: fc.Endpoint,
			Token:    fc.Token,
		}
		if fc.Default == "" {
			fc.Default = "default"
		}
		fc.Endpoint = ""
		fc.Token = ""
		if err := writeFile(&fc); err != nil {
			return nil, fmt.Errorf("migrating config: %w", err)
		}
	}

	if len(fc.Profiles) == 0 {
		return nil, fmt.Errorf("not configured — add a server with 'cipi-cli configure --profile <name>' (or 'cipi-cli profiles add <name>')")
	}

	return &fc, nil
}

func writeFile(fc *fileConfig) error {
	dir := Dir()
	if err := os.MkdirAll(dir, 0700); err != nil {
		return fmt.Errorf("creating config directory: %w", err)
	}

	data, err := json.MarshalIndent(fc, "", "  ")
	if err != nil {
		return fmt.Errorf("encoding config: %w", err)
	}

	if err := os.WriteFile(Path(), data, 0600); err != nil {
		return fmt.Errorf("writing config: %w", err)
	}

	return nil
}

func ProfileExists(name string) bool {
	fc, err := readFile()
	if err != nil {
		return false
	}
	_, ok := fc.Profiles[name]
	return ok
}

func SaveProfile(name string, profile *Profile) error {
	if err := ValidateProfileName(name); err != nil {
		return err
	}
	if profile.Endpoint == "" || profile.Token == "" {
		return fmt.Errorf("endpoint and token are required")
	}

	fc, err := readFile()
	if err != nil {
		if !strings.Contains(err.Error(), "not configured") {
			return err
		}
		fc = &fileConfig{Profiles: make(map[string]Profile)}
	}

	stored := Profile{Endpoint: profile.Endpoint, Token: profile.Token}
	if KeychainEnabled() {
		if err := keychain.Set(name, profile.Token); err != nil {
			return err
		}
		stored = Profile{Endpoint: profile.Endpoint, TokenRef: TokenRefKeychain}
	}

	fc.Profiles[name] = stored
	if fc.Default == "" && len(fc.Profiles) == 1 {
		fc.Default = name
	}

	return writeFile(fc)
}

// MoveTokensToKeychain moves every token still written in config.json into
// the Keychain, and returns the profiles it moved. On a system without a
// Keychain it returns ErrKeychainUnavailable.
func MoveTokensToKeychain() ([]string, error) {
	if !KeychainEnabled() {
		return nil, ErrKeychainUnavailable
	}
	fc, err := readFile()
	if err != nil {
		return nil, err
	}

	var moved []string
	for name, p := range fc.Profiles {
		if p.Token == "" {
			continue
		}
		if err := keychain.Set(name, p.Token); err != nil {
			return moved, err
		}
		fc.Profiles[name] = Profile{Endpoint: p.Endpoint, TokenRef: TokenRefKeychain}
		moved = append(moved, name)
	}
	sort.Strings(moved)
	if len(moved) == 0 {
		return nil, nil
	}
	return moved, writeFile(fc)
}

// TokenLocation says where a profile keeps its token: "keychain" or "config".
func TokenLocation(name string) string {
	fc, err := readFile()
	if err != nil {
		return ""
	}
	if fc.Profiles[name].TokenRef == TokenRefKeychain {
		return TokenRefKeychain
	}
	return "config"
}

func ListProfiles() ([]string, string, error) {
	fc, err := readFile()
	if err != nil {
		return nil, "", err
	}

	names := make([]string, 0, len(fc.Profiles))
	for name := range fc.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	return names, fc.Default, nil
}

func GetProfile(name string) (*Profile, error) {
	if err := ValidateProfileName(name); err != nil {
		return nil, err
	}

	fc, err := readFile()
	if err != nil {
		return nil, err
	}

	profile, ok := fc.Profiles[name]
	if !ok {
		return nil, fmt.Errorf("server profile %q not found — run 'cipi-cli profiles'", name)
	}
	if err := resolveToken(name, &profile); err != nil {
		return nil, err
	}
	return &profile, nil
}

func DeleteProfile(name string) error {
	if err := ValidateProfileName(name); err != nil {
		return err
	}

	fc, err := readFile()
	if err != nil {
		return err
	}

	if _, ok := fc.Profiles[name]; !ok {
		return fmt.Errorf("server profile %q not found — run 'cipi-cli profiles'", name)
	}

	if fc.Profiles[name].TokenRef == TokenRefKeychain {
		if err := keychain.Delete(name); err != nil {
			return err
		}
	}
	delete(fc.Profiles, name)
	if fc.Default == name {
		fc.Default = ""
		if len(fc.Profiles) == 1 {
			for k := range fc.Profiles {
				fc.Default = k
				break
			}
		}
	}

	if len(fc.Profiles) == 0 {
		return os.Remove(Path())
	}

	return writeFile(fc)
}

func SetDefaultProfile(name string) error {
	if err := ValidateProfileName(name); err != nil {
		return err
	}

	fc, err := readFile()
	if err != nil {
		return err
	}

	if _, ok := fc.Profiles[name]; !ok {
		return fmt.Errorf("server profile %q not found — run 'cipi-cli profiles'", name)
	}

	fc.Default = name
	return writeFile(fc)
}
