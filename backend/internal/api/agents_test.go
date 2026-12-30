package api

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseBacklogMilestones(t *testing.T) {
	p := filepath.Join(t.TempDir(), "backlog.md")
	content := `# Backlog
## Iteración 1
- [x] Completar /game-plan
- [ ] Congelar contratos en /freeze
## Iteración 2
* [X] Subir trailer a YouTube
`
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	items := parseBacklogMilestones(p)
	if len(items) != 3 {
		t.Fatalf("expected 3 milestones, got %d: %+v", len(items), items)
	}
	if !items[0].Done || items[0].Section != "Iteración 1" {
		t.Fatalf("unexpected item[0]: %+v", items[0])
	}
	if items[1].Done || items[1].Text != "Congelar contratos en /freeze" {
		t.Fatalf("unexpected item[1]: %+v", items[1])
	}
	if !items[2].Done || items[2].Section != "Iteración 2" {
		t.Fatalf("unexpected item[2]: %+v", items[2])
	}
}
