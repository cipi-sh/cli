package config

import (
	"errors"
	"os"
)

// KeychainService is the service name of every token kept in the macOS
// Keychain, one item per profile (account = profile name). cipi-cli and Cipi
// Desktop use the same items, so a server added in one is there in the other.
const KeychainService = "sh.cipi.cli"

// TokenRefKeychain marks a profile whose token is in the Keychain, not in
// config.json.
const TokenRefKeychain = "keychain"

// ErrKeychainUnavailable is returned where there is no Keychain (Linux), or
// where it was turned off with CIPI_NO_KEYCHAIN=1.
var ErrKeychainUnavailable = errors.New("the macOS Keychain is not available here")

// KeychainEnabled says whether new tokens go to the Keychain: on macOS,
// unless CIPI_NO_KEYCHAIN=1 is set.
func KeychainEnabled() bool {
	return keychainAvailable && os.Getenv("CIPI_NO_KEYCHAIN") != "1"
}

// keychainAvailable is keychainSupported, swapped in tests.
var keychainAvailable = keychainSupported

// keychainBackend is swapped in tests.
type keychainBackend interface {
	Get(account string) (string, error)
	Set(account, secret string) error
	Delete(account string) error
}

var keychain keychainBackend = systemKeychain{}
