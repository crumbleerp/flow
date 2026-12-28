package e2e

import (
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestOrderModel(t *testing.T) {
	s := start(t, sales)
	var cards []object
	for i := range 10 {
		cards = append(cards, s.create(t, object{"name": fmt.Sprint(i)}))
	}
	// Compare every write with a separate in-memory ordering model, including
	// adjacent no-ops, first/last and repeated fractional insertions.
	rng := rand.New(rand.NewPCG(17, 29))
	for i := range 100 {
		from := rng.IntN(len(cards))
		c := cards[from]
		rest := slices.Delete(slices.Clone(cards), from, from+1)
		to := rng.IntN(len(rest) + 1)
		if i < 32 {
			from = len(cards) - 1
			c = cards[from]
			rest = cards[:from]
			to = 1
		}
		var arg string
		switch {
		case to == 0:
			arg = "edge:first"
		case to == len(rest):
			arg = "edge:last"
		case i%2 == 0:
			arg = fmt.Sprintf("before:%q", rest[to]["placement"])
		default:
			arg = fmt.Sprintf("after:%q", rest[to-1]["placement"])
		}
		q := `mutation($id:ID!,$version:Int!){move_sales(id:$id,version:$version,` + arg + `){id version placement}}`
		next := s.query(t, s.admin, q, c)["move_sales"].(object)
		version := c["version"].(float64)
		if from != to {
			version++
		}
		if next["version"] != version || next["placement"] != c["placement"] {
			t.Fatal(i, next)
		}
		cards = slices.Insert(rest, to, next)
		rows := s.query(t, s.admin, "{list_sales{id placement version}}", nil)["list_sales"].([]any)
		if len(rows) != len(cards) {
			t.Fatal(i, len(rows))
		}
		for j, r := range rows {
			if r.(object)["id"] != cards[j]["id"] {
				t.Fatalf("step %d moving %d to %d: wrong card at %d", i, from, to, j)
			}
		}
	}
	c := cards[0]
	for _, arg := range []string{fmt.Sprintf("before:%q", c["placement"]), fmt.Sprintf("before:%q,edge:last", cards[1]["placement"]), fmt.Sprintf("after:%q", cards[1]["id"])} {
		s.fail(t, "INVALID_POSITION", `mutation($id:ID!,$version:Int!){move_sales(id:$id,version:$version,`+arg+`){version}}`, c)
	}
}

func TestNestedReviews(t *testing.T) {
	s := start(t, "examples/workflow/contracts.yaml")
	card := s.query(t, s.admin, `mutation{create_contracts(fields:{title:"Review",amount:5}){id version}}`, nil)["create_contracts"].(object)
	move := func(board, stage, code string) {
		t.Helper()
		q := `mutation($id:ID!,$version:Int!){card:move_` + board + `(id:$id,version:$version,stage:` + stage + `){id version stage}}`
		if code != "" {
			s.fail(t, code, q, card)
			return
		}
		next := s.query(t, s.admin, q, card)["card"].(object)
		if next["id"] != card["id"] || next["version"] != card["version"].(float64)+1 || next["stage"] != stage {
			t.Fatal(next)
		}
		card = next
	}
	for pass := range 2 {
		move("contracts", "review", "")
		move("contracts", "decision", "WAITING")
		move("legal", "signed", "WAITING")
		move("security", "cleared", "")
		move("legal", "signed", "")
		if pass == 0 {
			move("contracts", "decision", "WAITING")
			move("finance", "verified", "")
		}
		data := s.query(t, s.admin, `{list_contracts{review{completed waiting branches{board reused}} fields{reviews}} list_finance{id} list_legal{id} list_security{id}}`, nil)
		for _, b := range []string{"finance", "legal", "security"} {
			if len(data["list_"+b].([]any)) != 0 {
				t.Fatal(data)
			}
		}
		parent := data["list_contracts"].([]any)[0].(object)
		review := parent["review"].(object)
		if review["completed"] != true || review["waiting"] != false || parent["fields"].(object)["reviews"] != float64(pass+1) {
			t.Fatal(data)
		}
		branches := review["branches"].([]any)
		if len(branches) != 2 {
			t.Fatal(branches)
		}
		for _, branch := range branches {
			b := branch.(object)
			if b["reused"] != (pass == 1 && b["board"] == "finance") {
				t.Fatal(b)
			}
		}
		move("contracts", "decision", "")
		move("contracts", "draft", "")
	}
}

func TestEffects(t *testing.T) {
	s := start(t, "examples/workflow/actions.yaml")
	c := s.query(t, s.admin, `mutation{create_tasks{id version fields{tags owner}}}`, nil)["create_tasks"].(object)
	before := c["fields"].(object)
	if before["owner"] == nil || !reflect.DeepEqual(before["tags"], []any{"waiting"}) {
		t.Fatal(before)
	}
	move := `mutation($id:ID!,$version:Int!){move_tasks(id:$id,version:$version,stage:processing){id version fields{tags attempts source owner started}}}`
	for range 2 {
		c = s.query(t, s.admin, move, c)["move_tasks"].(object)
		f := c["fields"].(object)
		if c["version"] != float64(2) || f["owner"] != nil || f["attempts"] != float64(1) || f["source"] != "queue" || f["started"] == nil || !reflect.DeepEqual(f["tags"], []any{"reviewed"}) {
			t.Fatal(c)
		}
	}
	if len(s.query(t, s.admin, `{events(name:"task.started"){id}}`, nil)["events"].([]any)) != 1 {
		t.Fatal("replayed effects")
	}
}

func TestLiveMigration(t *testing.T) {
	s := start(t, "examples/sales/flow.yaml")
	c := s.create(t, object{"name": "Alex", "email": "alex@flow.test"})
	s.cli(t, "records", "move", c["id"].(string), "--version", "1", "--board", "sales", "--to", "processing")
	args := []string{"migrate", "plan", "-c", "examples/migrations/target.yaml", "--migration", "examples/migrations/steps.yaml"}
	s.cli(t, args...)
	if s.query(t, s.admin, get, c)["card"].(object)["stage"] != "processing" {
		t.Fatal("plan mutated data")
	}
	args[1] = "apply"
	s.cli(t, args...)
	if s.cli(t, args...) != "No changes" {
		t.Fatal("not idempotent")
	}
	check := func() {
		data := s.query(t, s.admin, `query($id:ID!){revision get_sales(id:$id){placement version stage fields{contact source status}} events(name:"record.migrated",record:$id){version}}`, c)
		r := data["get_sales"].(object)
		fields := r["fields"].(object)
		if data["revision"] != "2" || r["placement"] != c["placement"] || r["version"] != float64(3) || r["stage"] != "reviewing" || fields["contact"] != "alex@flow.test" || fields["source"] != "website" || fields["status"] != "processing" || len(data["events"].([]any)) != 1 {
			t.Fatal(data)
		}
	}
	check()
	s.stop()
	s.serve(t)
	check()
}

func TestRelations(t *testing.T) {
	s := start(t, sales)
	a := s.create(t, object{"name": "parent"})
	b := s.query(t, s.admin, `mutation($id:ID!){create_sales(parent:$id,fields:{name:"child"}){id relations(kind:parent){id target}}}`, a)["create_sales"].(object)
	edge := b["relations"].([]any)[0].(object)
	if edge["target"] != a["id"] {
		t.Fatal(b)
	}
	c := s.create(t, object{"name": "another"})
	link := `mutation($a:ID!,$b:ID!){link(source:$a,target:$b,kind:parent){id}}`
	s.fail(t, "CYCLE", link, object{"a": a["id"], "b": b["id"]})
	s.fail(t, "RELATION", link, object{"a": c["id"], "b": c["id"]})
	s.fail(t, "CARDINALITY", link, object{"a": b["id"], "b": c["id"]})
	children := `query($id:ID!){list_sales(linked:{record:$id,kind:children}){id}}`
	if rows := s.query(t, s.admin, children, a)["list_sales"].([]any); len(rows) != 1 || rows[0].(object)["id"] != b["id"] {
		t.Fatal(rows)
	}
	s.query(t, s.admin, `mutation($id:ID!){unlink(id:$id){id}}`, edge)
	if rows := s.query(t, s.admin, children, a)["list_sales"].([]any); len(rows) != 0 {
		t.Fatal(rows)
	}
}

func TestDiscussion(t *testing.T) {
	s := start(t, sales)
	author := s.login(t, "reviewer")
	root := s.query(t, author.Secret, `mutation{post(scope:{type:instance},content:[{type:text,text:"Review"}]){id version}}`, nil)["post"].(object)
	reply := `mutation($id:ID!){post(parent:$id,content:[{type:text,text:"Reply"}]){id parent root}}`
	first := s.query(t, author.Secret, reply, root)["post"].(object)
	nested := s.query(t, author.Secret, reply, first)["post"].(object)
	if nested["root"] != root["id"] || nested["parent"] != first["id"] {
		t.Fatal(nested)
	}
	for _, flag := range []bool{true, true, false} {
		r := s.query(t, author.Secret, `mutation($id:ID!,$symbol:String!,$flag:Boolean!){react(id:$id,symbol:$symbol,value:$flag){reactions{symbol count mine}}}`, object{"id": first["id"], "symbol": "👍", "flag": flag})["react"].(object)["reactions"].([]any)
		if flag && (len(r) != 1 || r[0].(object)["count"] != float64(1) || r[0].(object)["mine"] != true) || !flag && len(r) != 0 {
			t.Fatal(r)
		}
	}
	for _, flag := range []bool{true, false} {
		s.query(t, s.admin, fmt.Sprintf(`mutation($id:ID!){resolve(id:$id,value:%t){id}}`, flag), root)
		if flag {
			s.fail(t, "RESOLVED", reply, nested)
		} else {
			s.query(t, s.admin, reply, nested)
		}
	}
	raw := s.cli(t, "comments", "list", "replies:"+first["id"].(string))
	if !json.Valid([]byte(raw)) || !strings.Contains(raw, nested["id"].(string)) {
		t.Fatal(raw)
	}
}

func TestStagePage(t *testing.T) {
	s := start(t, sales)
	manager := s.login(t, "manager")
	for i, amount := range []int{5, 7, 1000, 10, 15} {
		c := s.create(t, object{"name": fmt.Sprint(i), "amount": amount})
		if i < 2 {
			s.query(t, s.admin, `mutation($id:ID!){move_sales(id:$id,version:1,stage:processing){id}}`, c)
		}
	}
	for _, tc := range []struct {
		args string
		want []string
	}{
		{"limit:2", []string{"2", "3"}},
		{"limit:4", []string{"2", "3", "4", "0"}},
		{"limit:3,where:{amount:{gt:0}}", []string{"3", "4", "0"}},
		{"limit:3,orderBy:[amount_asc]", []string{"0", "1", "3"}},
	} {
		rows := s.query(t, manager.Secret, `{list_sales(`+tc.args+`){fields{name}}}`, nil)["list_sales"].([]any)
		var got []string
		for _, r := range rows {
			got = append(got, r.(object)["fields"].(object)["name"].(string))
		}
		if !slices.Equal(got, tc.want) {
			t.Fatal(tc.args, got)
		}
	}
}
