package graphql

import (
	"encoding/json"
	"errors"
	"maps"
	"slices"
	"strconv"

	g "github.com/ccbrown/api-fu/graphql"
	"github.com/crumbleerp/flow/internal/engine"
)

func text(v any) string { s, _ := v.(string); return s }
func integer(v any) int { n, _ := v.(int); return n }
func array(v any) []any { a, _ := v.([]any); return a }

func (b board) queries(q fields, linked *g.InputObjectType) {
	q["get_"+b.id] = &g.FieldDefinition{Type: b.record, Description: "Get a visible record on " + b.id + ".", Arguments: args{"id": input(required(g.IDType), "Shared record UUID.")},
		Resolve: func(c g.FieldContext) (any, error) {
			rec, err := b.records.Get(c.Context, engine.ID(text(c.Arguments["id"])))
			if err != nil {
				return nil, public(err)
			}
			return row(rec), nil
		}}
	params := args{"stage": input(b.stage, "Only placements in this stage."), "limit": input(g.IntType, "Maximum rows, 1 to 1000. Default 100.")}
	params["linked"] = input(linked, "Only direct neighbors on this board.")
	where := args{}
	order := &g.EnumType{Name: "Order_" + b.id, Values: map[string]*g.EnumValueDefinition{}}
	for k, f := range b.spec.View {
		t := b.types[k]
		ops := args{"exists": input(g.BooleanType, "Test presence, including false and zero.")}
		switch f.Type {
		case "string", "email", "enum", "number", "boolean":
			ops["eq"] = input(t, "Equal to this value.")
			ops["ne"] = input(t, "Different from this value.")
			ops["in"] = input(list(t), "Member of this list.")
			if f.Type != "boolean" {
				for key, op := range comparisons {
					ops[key] = input(t, "Compare using "+op+".")
				}
			}
		}
		if f.Type == "string" || f.Type == "email" {
			ops["contains"] = input(t, "Contains this substring.")
			ops["startsWith"] = input(t, "Starts with this prefix.")
		}
		if f.Type != "object" && f.Type != "array" {
			order.Values[k+"_asc"] = &g.EnumValueDefinition{Value: k, Description: "Ascending " + k + "."}
			order.Values[k+"_desc"] = &g.EnumValueDefinition{Value: "-" + k, Description: "Descending " + k + "."}
		}
		name := "Match_" + strconv.Itoa(len(b.id)) + "_" + b.id + "_" + k
		where[k] = input(&g.InputObjectType{Name: name, Fields: ops}, "Match "+k+".")
	}
	if len(where) > 0 {
		params["where"] = input(&g.InputObjectType{Name: "Where_" + b.id, Fields: where}, "Combine all predicates with AND.")
	}
	if len(order.Values) > 0 {
		params["orderBy"] = input(list(order), "Sort keys before stage and position.")
	}
	q["list_"+b.id] = &g.FieldDefinition{Description: "List visible " + b.spec.Schema + " records on " + b.id + ".", Type: list(b.record), Arguments: params, Cost: pageCost,
		Resolve: func(c g.FieldContext) (any, error) {
			a := c.Arguments
			in := engine.List{Stage: text(a["stage"]), Limit: integer(a["limit"])}
			if filter, ok := a["linked"].(object); ok {
				in.Linked = &engine.Linked{Record: engine.ID(text(filter["record"])), Kind: text(filter["kind"])}
			}
			if a["limit"] != nil && (in.Limit < 1 || in.Limit > 1000) {
				return nil, invalidLimit
			}
			for _, v := range array(a["orderBy"]) {
				in.Order = append(in.Order, text(v))
			}
			var err error
			in.Where, err = predicates(a["where"])
			if err != nil {
				return nil, err
			}
			records, err := b.records.List(c.Context, in)
			if err != nil {
				return nil, public(err)
			}
			rows := make([]object, 0, len(records))
			batch := &linkBatch{pages: make(map[engine.Links]map[engine.ID][]engine.Relation)}
			for _, r := range records {
				batch.ids = append(batch.ids, string(r.ID))
				item := row(r)
				item["batch"] = batch
				rows = append(rows, item)
			}
			return rows, nil
		}}
}

func pageCost(c g.FieldCostContext) g.FieldCost {
	n := integer(c.Arguments["limit"])
	if n <= 0 {
		n = 100
	}
	return g.FieldCost{Resolver: 10, Multiplier: n}
}

var comparisons = map[string]string{"gt": ">", "gte": ">=", "lt": "<", "lte": "<="}

func predicates(raw any) ([]string, error) {
	where, _ := raw.(object)
	var out []string
	for _, key := range slices.Sorted(maps.Keys(where)) {
		field := "record." + key
		ops, _ := where[key].(object)
		if len(ops) == 0 {
			return nil, errors.New("expected filter operators")
		}
		for _, op := range slices.Sorted(maps.Keys(ops)) {
			value := ops[op]
			if value == nil {
				return nil, errors.New("expected a filter value")
			}
			encoded, err := json.Marshal(value)
			if err != nil {
				return nil, errors.New("invalid filter value")
			}
			literal := string(encoded)
			var expr string
			switch op {
			case "exists":
				expr = "exists(" + field + ")"
				if value == false {
					expr = "!" + expr
				}
			case "contains", "startsWith":
				expr = op + "(" + field + "," + literal + ")"
			default:
				operator := comparisons[op]
				switch op {
				case "eq":
					operator = "=="
				case "ne":
					operator = "!="
				case "in":
					operator = "in"
				}
				expr = field + " " + operator + " " + literal
			}
			out = append(out, expr)
		}
	}
	return out, nil
}
