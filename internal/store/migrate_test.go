package store

import (
	"strings"
	"testing"
)

func TestVersionsOrdered(t *testing.T) {
	versions, err := Versions()
	if err != nil {
		t.Fatal(err)
	}
	if len(versions) == 0 {
		t.Fatal("expected at least one migration")
	}
	if versions[0] != "0001_init.sql" {
		t.Fatalf("first version = %q", versions[0])
	}
}

func TestInitMigrationHasCoreTables(t *testing.T) {
	body, err := migrationFS.ReadFile("migrations/0001_init.sql")
	if err != nil {
		t.Fatal(err)
	}
	lower := strings.ToLower(string(body))
	required := []string{
		"workspaces", "members", "sites", "library_documents", "library_passages",
		"threads", "turns", "inquiries", "tiers", "entitlements", "charges",
		"install_keys", "install_configs", "allowance_events", "studio_settings",
		"notify_link_codes",
	}
	for _, want := range required {
		if !strings.Contains(lower, want) {
			t.Fatalf("0001_init.sql missing required table %q", want)
		}
	}
}
