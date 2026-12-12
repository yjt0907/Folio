package theme

import "testing"

func TestThemeLookupAndCycle(t *testing.T) {
	all := All()
	if len(all) < 5 {
		t.Fatalf("expected at least 5 themes, got %d", len(all))
	}

	if got := ByID("NORD"); got.ID != "nord" {
		t.Fatalf("expected nord, got %s", got.ID)
	}
	if got := ByID("unknown-theme"); got.ID != "catppuccin" {
		t.Fatalf("expected fallback catppuccin, got %s", got.ID)
	}
	if next := Next("gruvbox"); next.ID != "catppuccin" {
		t.Fatalf("expected cycle back to catppuccin, got %s", next.ID)
	}
}
