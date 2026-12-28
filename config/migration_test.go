package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMigration(t *testing.T) {
	file := filepath.Join(t.TempDir(), "steps.yaml")
	read := func(body string) (Migration, error) {
		if err := os.WriteFile(file, []byte("from: 1\nmigrations:\n  - "+body+"\n"), 0600); err != nil {
			t.Fatal(err)
		}
		return LoadMigration(file)
	}
	for _, bad := range []string{"{}", "fill: {field: lead.x, value: null}", "rename: {field: x, to: y}", "move: {board: sales, from: x, to: x}", "move: {board: sales, from: x, to: y, typo: 1}", "{rename: {}, fill: {}}", "fill: {field: lead.x, value: 0, value: 1}", "rename: {field: x.y, to: true}", "rename: {field: x.y, to: z}\n---\n{}"} {
		if _, err := read(bad); err == nil || !strings.Contains(err.Error(), file) {
			t.Errorf("%s: %v", bad, err)
		}
	}
	m, err := read("fill: {field: lead.verified, value: false}")
	if err != nil || m.Migrations[0].Fill.Value != false {
		t.Fatal(m, err)
	}
}
