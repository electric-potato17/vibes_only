package carddb

import (
	"path/filepath"
	"testing"
)

// TestLoadRealFile loads the repo's real v2/card_data.json and checks the
// starter roster has non-empty names.
func TestLoadRealFile(t *testing.T) {
	path := filepath.Join("..", "..", "card_data.json")
	if err := Load(path); err != nil {
		t.Fatalf("Load(%s): %v", path, err)
	}
	for _, k := range []string{"farmer", "knight"} {
		if Name(k) == k {
			t.Errorf("%s: Name fell back to the key — def missing or nameless", k)
		}
		if Describe(k).Description == "" {
			t.Errorf("%s: empty description in card_data.json", k)
		}
	}
}

// TestUnknownKeyDefaults: every accessor tolerates a key the db never heard of.
func TestUnknownKeyDefaults(t *testing.T) {
	const k = "nonexistent_key"
	if got := Name(k); got != k {
		t.Errorf("Name = %q, want the key itself", got)
	}
	if got := Icon(k); got != "❓" {
		t.Errorf("Icon = %q, want ❓", got)
	}
	if got := ScoreOf(k); got != 0 {
		t.Errorf("ScoreOf = %d, want 0", got)
	}
	if got := ColorOf(k); got != "" {
		t.Errorf("ColorOf = %q, want \"\"", got)
	}
	d := Describe(k)
	if d != (Def{Name: k}) {
		t.Errorf("Describe = %+v, want zero Def with Name=k", d)
	}
}

// TestIconTable spot-checks icons against the legacy table.
func TestIconTable(t *testing.T) {
	for k, want := range map[string]string{"farmer": "🌾", "knight": "⚔️", "wizard": "🧙"} {
		if got := Icon(k); got != want {
			t.Errorf("Icon(%s) = %q, want %q", k, got, want)
		}
	}
}

// TestLoadMissingFile: Load surfaces read/parse errors instead of dying.
func TestLoadMissingFile(t *testing.T) {
	if err := Load("/nonexistent/card_data.json"); err == nil {
		t.Error("Load of missing file should return an error")
	}
}

// TestScoreAndColorFromRealFile: static score/color lookups come straight
// from the file (farmer scores 2 per the starter roster).
func TestScoreAndColorFromRealFile(t *testing.T) {
	if err := Load(filepath.Join("..", "..", "card_data.json")); err != nil {
		t.Skipf("no card_data.json: %v", err)
	}
	if got := ScoreOf("farmer"); got != 2 {
		t.Errorf("ScoreOf(farmer) = %d, want 2", got)
	}
}
