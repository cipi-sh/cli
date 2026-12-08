//go:build !darwin

package config

const keychainSupported = false

type systemKeychain struct{}

func (systemKeychain) Get(string) (string, error) { return "", ErrKeychainUnavailable }
func (systemKeychain) Set(string, string) error   { return ErrKeychainUnavailable }
func (systemKeychain) Delete(string) error        { return nil }
