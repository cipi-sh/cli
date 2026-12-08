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

// StoreToken keeps a profile's token in the Keychain, for programs that
// keep the rest of a server's record themselves (Cipi Desktop). Use
// SaveProfile to add a profile cipi-cli can use as well.
func StoreToken(profile, token string) error {
	if !KeychainEnabled() {
		return ErrKeychainUnavailable
	}
	return keychain.Set(profile, token)
}

// ReadToken returns the token a profile keeps in the Keychain.
func ReadToken(profile string) (string, error) {
	if !keychainAvailable {
		return "", ErrKeychainUnavailable
	}
	return keychain.Get(profile)
}

// ForgetToken removes a profile's token from the Keychain; a missing item is
// no error.
func ForgetToken(profile string) error {
	return keychain.Delete(profile)
}
