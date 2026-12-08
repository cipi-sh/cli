//go:build darwin

package config

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"os/exec"
	"strings"
)

const keychainSupported = true

const securityBin = "/usr/bin/security"

// systemKeychain talks to the login Keychain through /usr/bin/security, so
// the binary needs no cgo and cross-compiles. Secrets never go on a command
// line: writes are sent on standard input in interactive mode (-i), hex
// encoded (-X), and reads come back on standard output.
type systemKeychain struct{}

func (systemKeychain) Get(account string) (string, error) {
	cmd := exec.Command(securityBin, "find-generic-password", "-s", KeychainService, "-a", account, "-w")
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if strings.Contains(stderr.String(), "could not be found") {
			return "", fmt.Errorf("no token in the Keychain for profile %q — add it again with 'cipi-cli configure --profile %s'", account, account)
		}
		return "", fmt.Errorf("reading the Keychain: %s", strings.TrimSpace(stderr.String()))
	}
	return strings.TrimRight(string(out), "\n"), nil
}

func (systemKeychain) Set(account, secret string) error {
	if err := validAccount(account); err != nil {
		return err
	}
	line := fmt.Sprintf("add-generic-password -U -s %s -a %s -X %s\n",
		KeychainService, account, hex.EncodeToString([]byte(secret)))
	return runInteractive(line)
}

func (systemKeychain) Delete(account string) error {
	if err := validAccount(account); err != nil {
		return err
	}
	cmd := exec.Command(securityBin, "delete-generic-password", "-s", KeychainService, "-a", account)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil && !strings.Contains(stderr.String(), "could not be found") {
		return fmt.Errorf("removing from the Keychain: %s", strings.TrimSpace(stderr.String()))
	}
	return nil
}

func runInteractive(line string) error {
	cmd := exec.Command(securityBin, "-i")
	cmd.Stdin = strings.NewReader(line)
	var out bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &out
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("writing to the Keychain: %s", strings.TrimSpace(out.String()))
	}
	if msg := strings.TrimSpace(out.String()); msg != "" && strings.Contains(strings.ToLower(msg), "error") {
		return fmt.Errorf("writing to the Keychain: %s", msg)
	}
	return nil
}

// validAccount keeps the interactive line safe: profile names are already
// letters, digits, - and _ (ValidateProfileName), checked again here because
// the line is parsed by security(1).
func validAccount(account string) error {
	if !profileNamePattern.MatchString(account) {
		return fmt.Errorf("invalid profile name %q", account)
	}
	return nil
}
