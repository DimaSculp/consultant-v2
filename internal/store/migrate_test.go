package store

import (
	"strings"
	"testing"
)

var bannedTableNames = []string{
	"accounts",
	"projects",
	"knowledge_sources",
	"knowledge_chunks",
	"widget_keys",
	"widget_configs",
	"leads",
	"conversations",
	"messages",
	"plans",
	"payments",
	"subscriptions",
	"usage_records",
	"promo_orders",
}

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

func TestMigrationsAvoidOldTableNames(t *testing.T) {
	versions, err := Versions()
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range versions {
		body, err := migrationFS.ReadFile("migrations/" + version)
		if err != nil {
			t.Fatal(err)
		}
		lower := strings.ToLower(string(body))
		for _, banned := range bannedTableNames {
			// Match CREATE TABLE / REFERENCES style whole names.
			if strings.Contains(lower, "create table "+banned) ||
				strings.Contains(lower, "create table if not exists "+banned) ||
				strings.Contains(lower, "references "+banned+"(") ||
				strings.Contains(lower, "references "+banned+" ") {
				t.Fatalf("%s mentions banned table %q", version, banned)
			}
		}
		if version != "0001_init.sql" {
			continue
		}
		required := []string{
			"workspaces", "members", "sites", "library_documents", "library_passages",
			"threads", "turns", "inquiries", "tiers", "entitlements", "charges",
			"install_keys", "install_configs", "allowance_events", "studio_settings",
			"notify_link_codes",
		}
		for _, want := range required {
			if !strings.Contains(lower, want) {
				t.Fatalf("%s missing required table %q", version, want)
			}
		}
	}
}
