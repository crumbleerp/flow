package config_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/crumbleerp/flow/config"
)

func TestSales(t *testing.T) {
	d, err := config.Load("../examples/sales/flow.yaml")
	if err != nil {
		t.Fatal(err)
	}
	f := d.Schemas["lead"].Fields
	stages := d.Boards["sales"].Stages
	if d.Version != 1 || f["verified"].Default != false || f["amount"].Default != 0 || len(stages) != 4 || stages[0].To[0] != "processing" || stages[0].From == nil || stages[1].From[0] != "queue" || stages[2].When.Enter.Set["status"] != "won" {
		t.Fatal(d)
	}
}
func file(t *testing.T, dir, name, data string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.WriteFile(p, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	return p
}

const base = "schemas: {lead: {fields: {name: {type: string}}}}\n"

func TestInvalid(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{"version: 2\n" + base, "version:"},
		{"version: '1'", "integer"},
		{"schemes: {}", "unknown key"},
		{base + base, "duplicate"},
		{base + "---\n{}", "single YAML"},
		{"include: [missing.yaml]", "unmatched"},
		{"include: [flow.yaml]", "cyclic"},
		{"include: [extra.yaml]\n" + base, "duplicate schemas.lead"},
		{"schemas: {x: {fields: {id: {type: string}}}}", "reserved"},
		{"schemas: {x: {fields: {a: {type: number, default: false}}}}", "a.default"},
		{"schemas: {x: {fields: {a: {type: string, required: yes}}}}", "boolean"},
		{"schemas: {x: {fields: {a: {type: reference, target: y}}}}", "target"},
		{"schemas: {x: {fields: {a: {type: enum, values: [x,x]}}}}", "values"},
		{"schemas: {x: {fields: {a: {type: number, min: 1, default: 0}}}}", "default"},
		{"schemas: {x: {fields: {a: {type: array, items: number, default: [true]}}}}", "default"},
		{"schemas: {x: {fields: {a: {type: string}}, indexes: [{fields: [b]}]}}", "indexes[0]"},
		{base + "boards: {a: {schema: unknown}}", "boards.a.schema"},
		{base + "boards: {a: {schema: lead, stages: [{id: x, to: next}]}}", "missing neighbor"},
		{base + "boards: {a: {schema: lead, stages: [{id: x, to: [y]}]}}", "transition"},
		{base + "boards: {a: {schema: lead, stages: [{id: x, initial: true}]}}", "entry.create"},
		{base + "boards: {a: {schema: lead, stages: [{id: x, when: {enter: {set: {name: 1}}}}]}}", "set.name"},
	} {
		t.Run(tc.want, func(t *testing.T) {
			dir := t.TempDir()
			file(t, dir, "extra.yaml", base)
			_, err := config.Load(file(t, dir, "flow.yaml", tc.body))
			if err == nil || !strings.Contains(err.Error(), tc.want) || !strings.Contains(err.Error(), "flow.yaml:") {
				t.Fatalf("want %q with source, got %v", tc.want, err)
			}
		})
	}
}

func TestRoutes(t *testing.T) {
	d, err := config.Load(file(t, t.TempDir(), "flow.yaml", base+"boards: {a: {schema: lead, stages: [{id: x, to: free},{id: y, to: previous}]}}"))
	if err != nil {
		t.Fatal(err)
	}
	stages := d.Boards["a"].Stages
	if stages[0].To[0] != "y" || stages[1].To[0] != "x" {
		t.Fatal(stages)
	}
}

func TestAccess(t *testing.T) {
	if _, err := config.Load("../examples/sales/access.yaml"); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		"roles: {admin: {}}", "roles: {r: {extends: [admin]}}", "roles: {a: {extends: [b]}, b: {extends: [a]}}",
		"roles: {r: {boards: {missing: '*'}}}", "roles: {r: {records: {lead: {view: [missing]}}}}",
		"services: {bot: {roles: [admin]}}", "services: {bot: {roles: [], ttl: -1h}}",
	} {
		if _, err := config.Load(file(t, t.TempDir(), "flow.yaml", base+body)); err == nil || !strings.Contains(err.Error(), "flow.yaml:") {
			t.Fatal(body, err)
		}
	}
}

func TestRelations(t *testing.T) {
	for _, body := range []string{
		"parent: {}", "children: {}", "x: {cardinality: some}", "x: {inverse: blocks}",
		"x: {inverse: y, symmetric: true}", "x: {inverse: y}, z: {inverse: y}", "x: {inverse: x}",
	} {
		if _, err := config.Load(file(t, t.TempDir(), "flow.yaml", base+"relations: {"+body+"}")); err == nil || !strings.Contains(err.Error(), "flow.yaml:") {
			t.Fatal(body, err)
		}
	}
	d, err := config.Load("../examples/sales/relations.yaml")
	if err != nil || d.Links()["duplicate"].Inverse != "duplicates" || d.Links()["parent"].Cardinality != "one" {
		t.Fatal(d, err)
	}
}

func TestStorage(t *testing.T) {
	d, err := config.Load("../examples/sales/files.yaml")
	if err != nil || d.Storage == nil || d.Storage.S3.Bucket != "flow" {
		t.Fatal(d.Storage, err)
	}
	for _, s := range []string{"{}", "{s3: {bucket: flow}}", "{s3: {bucket: flow, region: us, prefix: ../}}", "{s3: {bucket: flow, region: us, endpoint: 'https://u:p@example.com'}}", "{s3: {secret: x}}"} {
		if _, err := config.Load(file(t, t.TempDir(), "flow.yaml", base+"storage: "+s)); err == nil {
			t.Fatal(s)
		}
	}
}
