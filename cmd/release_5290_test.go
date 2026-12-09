package cmd

import (
	"strings"
	"testing"
)

// Cipi 5.29.0 / cipi/api 1.57.0: the SBOM of an app and the audit trail of
// the API.

func TestSbomIsAnAppsCommandWithItsFlags(t *testing.T) {
	found := false
	for _, c := range appsCmd.Commands() {
		found = found || c == appsSbomCmd
	}
	if !found {
		t.Fatal("apps sbom is not under apps")
	}
	for _, f := range []string{"format", "dev", "release", "output"} {
		if appsSbomCmd.Flags().Lookup(f) == nil {
			t.Errorf("apps sbom has no --%s", f)
		}
	}
	if o := appsSbomCmd.Flags().Lookup("output"); o == nil || o.Shorthand != "o" {
		t.Error("apps sbom: -o is --output")
	}
}

func TestAuditLogIsReadOnly(t *testing.T) {
	found := false
	for _, c := range rootCmd.Commands() {
		found = found || c == auditLogCmd
	}
	if !found {
		t.Fatal("audit-log is not a command")
	}
	if len(auditLogCmd.Commands()) != 0 {
		t.Error("audit-log has subcommands: nothing changes or deletes a record")
	}
	if !strings.Contains(auditLogCmd.Long, "CIPI_ACTOR") || auditLogCmd.Flags().Lookup("verify") == nil {
		t.Error("audit-log: --verify, and says what it sends as the actor")
	}
}
