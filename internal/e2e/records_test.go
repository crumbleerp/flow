package e2e

import (
	"fmt"
	"reflect"
	"strings"
	"sync"
	"testing"
)

func TestFields(t *testing.T) {
	s := start(t, sales)
	for _, tc := range []struct {
		name   string
		fields object
		code   string
	}{
		{"missing", object{}, "INVALID_INPUT"},
		{"nameNull", object{"name": nil}, "INVALID_INPUT"},
		{"negative", object{"name": "x", "amount": -1}, "INVALID_INPUT"},
		{"email", object{"name": "x", "email": "oops"}, "INVALID_INPUT"},
		{"unicode", object{"name": "Договор 📎 你好\nA&B <test>"}, ""},
		{"zero", object{"name": "", "verified": false, "amount": 0}, ""},
		{"literal", object{"name": "a_'%\\b", "amount": 0.125, "verified": true}, ""},
		{"large", object{"name": strings.Repeat("Я", 2048)}, ""},
		{"unique", object{"name": "First", "email": "a@flow.test"}, ""},
		{"duplicate", object{"name": "Second", "email": "a@flow.test"}, "CONFLICT"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.code != "" {
				s.fail(t, tc.code, create, object{"fields": tc.fields})
				return
			}
			card := s.create(t, tc.fields)
			if card["fields"].(object)["name"] != tc.fields["name"] || card["stage"] != "queue" {
				t.Fatal("wrong defaults or text")
			}
			if !reflect.DeepEqual(card, s.query(t, s.admin, get, card)["card"]) {
				t.Fatal("read after create")
			}
		})
	}
	card := s.create(t, object{"name": "A", "email": "old@flow.test", "verified": true, "amount": 2})
	card["fields"] = object{"verified": false, "amount": 0}
	result := s.query(t, s.admin, edit, card)["card"].(object)
	fields := result["fields"].(object)
	if fields["email"] != "old@flow.test" || fields["amount"] != float64(0) || fields["verified"] != false {
		t.Fatal(fields)
	}
	result["fields"] = object{"email": nil}
	if s.query(t, s.admin, edit, result)["card"].(object)["fields"].(object)["email"] != nil {
		t.Fatal("not cleared")
	}
	s.fail(t, "CONFLICT", edit, card)
	s.fail(t, "INVALID_INPUT", get, object{"id": "invalid"})
}

func TestQueries(t *testing.T) {
	s := start(t, sales)
	for i, n := range []string{"Alpha", "alpha", "50%_off", "雪", "five"} {
		f := object{"name": n, "amount": i, "verified": i%2 == 0}
		if i == 0 {
			f["email"] = "a@flow.test"
		}
		s.create(t, f)
	}
	for _, tc := range []struct{ args, want string }{
		{"limit:1", "Alpha"},
		{"limit:1000", "Alpha,alpha,50%_off,雪,five"},
		{"stage:accepted", ""},
		{"orderBy:[amount_desc],limit:2", "five,雪"},
		{"where:{amount:{gte:1,lt:4}}", "alpha,50%_off,雪"},
		{"where:{amount:{eq:0},verified:{eq:true}}", "Alpha"},
		{"where:{amount:{in:[0,4]}}", "Alpha,five"},
		{"where:{verified:{eq:false}}", "alpha,雪"},
		{"where:{verified:{exists:true}}", "Alpha,alpha,50%_off,雪,five"},
		{"where:{email:{exists:false}}", "alpha,50%_off,雪,five"},
		{"where:{email:{exists:true}}", "Alpha"},
		{`where:{name:{contains:"%_"}}`, "50%_off"},
		{`where:{name:{startsWith:"A"}}`, "Alpha"},
		{`where:{name:{contains:"雪"}}`, "雪"},
		{"where:{status:{in:[pending,won]}}", "Alpha,alpha,50%_off,雪,five"},
	} {
		t.Run(tc.args, func(t *testing.T) {
			rows := s.query(t, s.admin, "{list_sales("+tc.args+"){fields{name}}}", nil)["list_sales"].([]any)
			var names []string
			for _, r := range rows {
				names = append(names, r.(object)["fields"].(object)["name"].(string))
			}
			if strings.Join(names, ",") != tc.want {
				t.Fatal(names)
			}
		})
	}
	for _, limit := range []int{-1, 0, 1001} {
		s.fail(t, "INVALID_INPUT", fmt.Sprintf("{list_sales(limit:%d){id}}", limit), nil)
	}
}

func TestLifecycle(t *testing.T) {
	s := start(t, sales)
	c := s.create(t, object{"name": "Life"})
	for _, step := range []struct{ op, want string }{
		{"restore", "INVALID_STATE"}, {"archive", "archived"}, {"archive", "INVALID_STATE"}, {"restore", "active"}, {"delete", "deleted"}, {"restore", "NOT_FOUND"}, {"delete", "NOT_FOUND"},
	} {
		q := `mutation($id:ID!,$version:Int!){state:` + step.op + `(id:$id,version:$version){id version status}}`
		if strings.ToUpper(step.want) == step.want {
			s.fail(t, step.want, q, c)
			continue
		}
		c = s.query(t, s.admin, q, c)["state"].(object)
		if c["status"] != step.want {
			t.Fatal(c)
		}
		if step.want == "active" {
			s.query(t, s.admin, get, c)
		} else {
			s.fail(t, "NOT_FOUND", get, c)
		}
	}
}

func TestRoutes(t *testing.T) {
	s := start(t, sales)
	for _, dest := range []string{"processing", "accepted", "rejected"} {
		s.fail(t, "INVALID_STAGE", `mutation{create_sales(stage:`+dest+`,fields:{name:"A"}){id}}`, nil)
	}
	for _, end := range []string{"accepted", "rejected"} {
		c := s.create(t, object{"name": end})
		for _, step := range []struct{ stage, status string }{
			{"accepted", ""}, {"rejected", ""}, {"processing", "processing"}, {"queue", ""}, {end, map[string]string{"accepted": "won", "rejected": "lost"}[end]}, {"processing", ""}, {"queue", ""},
		} {
			q := `mutation($id:ID!,$version:Int!){card:move_sales(id:$id,version:$version,stage:` + step.stage + `){id version stage fields{status}}}`
			if step.status == "" {
				s.fail(t, "INVALID_TRANSITION", q, c)
				continue
			}
			c = s.query(t, s.admin, q, c)["card"].(object)
			if c["stage"] != step.stage || c["fields"].(object)["status"] != step.status {
				t.Fatal(c)
			}
		}
	}
}

func TestConcurrentWrites(t *testing.T) {
	s := start(t, sales)
	c := s.create(t, object{"name": "one"})
	const writers = 16
	var wg sync.WaitGroup
	var wins, conflicts int
	var mu sync.Mutex
	for i := range writers {
		wg.Go(func() {
			res, err := s.call(t.Context(), s.admin, edit, object{"id": c["id"], "version": 1, "fields": object{"amount": i + 1}})
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				t.Error(err)
			} else if len(res.Errors) == 0 {
				wins++
			} else if res.Errors[0].Extensions.Code == "CONFLICT" {
				conflicts++
			} else {
				t.Error(res)
			}
		})
	}
	wg.Wait()
	if wins != 1 || conflicts != writers-1 {
		t.Fatal(wins, conflicts)
	}
	s.stop()
	s.serve(t)
	if s.query(t, s.admin, get, c)["card"].(object)["version"] != float64(2) {
		t.Fatal("lost commit after restart")
	}
	events := s.query(t, s.admin, `query($id:ID!){events(record:$id,name:"field.changed"){cursor payload}}`, c)["events"].([]any)
	if len(events) != 1 {
		t.Fatal(events)
	}
}
