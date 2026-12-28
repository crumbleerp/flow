package expression_test

import (
	"encoding/json"
	"testing"

	"github.com/crumbleerp/flow/expression"
)

var fields = expression.Fields{"amount": "number", "name": "string", "verified": "boolean", "tags": "[]string", "email": "string"}

func TestMatch(t *testing.T) {
	data := map[string]any{"amount": json.Number("9007199254740993"), "name": "Илья", "verified": false, "tags": []any{"go", "vue"}}
	for source, want := range map[string]bool{
		"record.amount > 9007199254740992":                          true,
		"false || true && !record.verified":                         true,
		"(false || true) && record.verified":                        false,
		"exists(record.verified) && !exists(record.email)":          true,
		"length(record.name) == 4":                                  true,
		"length(record.email) != 0":                                 false,
		"empty(record.email)":                                       false,
		"record.email not in []":                                    false,
		"record.amount not in [-1.5,0]":                             true,
		`record.name in ["Илья","Alex"]`:                            true,
		`"go" in record.tags && contains(record.tags,"vue")`:        true,
		`startsWith(record.name,"И") && contains(record.name,"ль")`: true,
	} {
		p, err := expression.Compile(source, fields)
		if err != nil {
			t.Fatal(source, err)
		}
		got, err := p.Match(data)
		if err != nil || got != want {
			t.Fatalf("%s got %t %v", source, got, err)
		}
	}
}

func TestReject(t *testing.T) {
	for _, s := range []string{"", "!", "record", "true || record.missing", "record.amount", "record.amount == false", "unknown()", "exists(true)", "length()", "empty(record.amount)", "false && (", "true; --", "true true", "1 < 2 < 3", "record.amount in [1,true]", "record.amount in [1,]", "record.name not false", "record.name == 'x'", "!record.name", "[[]]", "record.verified > true"} {
		if _, err := expression.Compile(s, fields); err == nil {
			t.Error(s)
		}
	}
}
