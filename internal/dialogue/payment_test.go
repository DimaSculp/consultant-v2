package dialogue

import "testing"

func TestToolStageLabel(t *testing.T) {
	if got := toolStageLabel("search_catalog"); got != "Ищу товары…" {
		t.Fatalf("got %q", got)
	}
	if got := toolStageLabel("create_checkout"); got != "Формирую счёт…" {
		t.Fatalf("got %q", got)
	}
}
