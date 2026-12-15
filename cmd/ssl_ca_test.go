package cmd

import (
	"strings"
	"testing"
)

func TestSSLTrustCheck(t *testing.T) {
	ca := "-----BEGIN CERTIFICATE-----\nCA\n-----END CERTIFICATE-----\n"
	if err := sslTrustCheck(ca); err != nil {
		t.Errorf("one CA certificate: %v", err)
	}
	cases := map[string]string{
		ca + ca: "2 certificates: one CA per name",
		ca + "-----BEGIN PRIVATE KEY-----\nk\n-----END PRIVATE KEY-----\n": "private key",
		"hello": "not a PEM certificate",
	}
	for text, want := range cases {
		if err := sslTrustCheck(text); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("sslTrustCheck: %v, want %q", err, want)
		}
	}
}

func TestSSLAcmeCheckAndBody(t *testing.T) {
	if err := sslAcmeCheck("https://ca.internal:9000/acme/acme/directory", "", ""); err != nil {
		t.Errorf("a directory URL: %v", err)
	}
	for _, bad := range [][3]string{
		{"http://ca.internal/directory", "", ""},
		{"https://ca.internal/d; rm -rf /", "", ""},
		{"https://ca.internal/directory", "kid", ""},
		{"https://ca.internal/directory", "", "hmac"},
	} {
		if err := sslAcmeCheck(bad[0], bad[1], bad[2]); err == nil {
			t.Errorf("sslAcmeCheck(%q, %q, %q) accepted", bad[0], bad[1], bad[2])
		}
	}
	if b := sslAcmeBody("https://ca/d", "", ""); len(b) != 1 || b["server"] != "https://ca/d" {
		t.Errorf("no EAB: %v", b)
	}
	if b := sslAcmeBody("https://ca/d", "kid-1", "key"); b["eab_kid"] != "kid-1" || b["eab_hmac"] != "key" {
		t.Errorf("EAB: %v", b)
	}
}
