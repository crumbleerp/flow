package schema_test

import (
	"strings"
	"testing"

	"github.com/crumbleerp/flow/config"
	"github.com/crumbleerp/flow/schema"
)

func TestPortalValidation(t *testing.T) {
	for msg, modify := range map[string]func(schema.Definition){
		"cycle": func(d schema.Definition) {
			d.Boards["security"].Stages[0].Portals = &schema.Portals{Open: map[string]schema.Portal{"contracts": {Stage: "review"}}}
		},
		"entry": func(d schema.Definition) { d.Boards["legal"].Stages[0].Entry.Portal = false },
		"incompatible": func(d schema.Definition) {
			d.Schemas["other"] = d.Schemas["contract"]
			b := d.Boards["finance"]
			b.Schema = "other"
			d.Boards["finance"] = b
		},
		"reachable": func(d schema.Definition) { d.Boards["security"].Stages[1].From = []string{} },
		"watch": func(d schema.Definition) {
			d.Boards["contracts"].Stages[1].Portals.Open["finance"].Watch[0] = "record.typo"
		},
	} {
		t.Run(msg, func(t *testing.T) {
			d, err := config.Load("../examples/workflow/contracts.yaml")
			if err != nil {
				t.Fatal(err)
			}
			modify(d)
			if err = d.Validate(); err == nil || !strings.Contains(err.Error(), msg) {
				t.Fatalf("expected %s: %v", msg, err)
			}
		})
	}
}
