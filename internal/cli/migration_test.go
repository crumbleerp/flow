package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/crumbleerp/flow/internal/testdb"
)

func TestMigrate(t *testing.T) {
	c := testdb.New(t)()
	defer c.Close(t.Context())
	t.Setenv("FLOW_DATABASE_URL", testdb.URL(c))
	run := func(want string, args ...string) {
		t.Helper()
		cmd := New()
		var buf bytes.Buffer
		cmd.SetOut(&buf)
		cmd.SetArgs(append([]string{"migrate"}, args...))
		if err := cmd.ExecuteContext(t.Context()); err != nil || !strings.Contains(buf.String(), want) {
			t.Fatal(args, err, buf.String())
		}
	}
	run(`"revision":0`, "status")
	run("Migration applied", "apply", "-c", "../../examples/sales/flow.yaml")
	run(`"revision":1`, "status")
	const target = "../../examples/migrations/target.yaml"
	const steps = "../../examples/migrations/steps.yaml"
	run("Move sales from processing to reviewing", "plan", "-c", target, "--migration", steps)
	run(`"revision":1`, "status")
	run("Migration applied", "apply", "-c", target, "--migration", steps)
	run("No changes", "apply", "-c", target, "--migration", steps)
	run(`"revision":2`, "status")
	t.Setenv("FLOW_API_KEY", "not-trusted")
	cmd := New()
	cmd.SetArgs([]string{"migrate", "status"})
	if err := cmd.ExecuteContext(t.Context()); err == nil {
		t.Fatal("status exposed to key session")
	}
}
