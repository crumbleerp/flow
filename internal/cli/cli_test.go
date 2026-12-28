package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestCommands(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
		fail bool
	}{
		{[]string{"validate"}, "schemas: 1, boards: 1", false},
		{[]string{"migrate", "plan"}, "FLOW_DATABASE_URL", true},
		{[]string{"migrate", "apply"}, "FLOW_DATABASE_URL", true},
		{[]string{"validate", "extra"}, "extra", true},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			t.Setenv("FLOW_DATABASE_URL", "")
			cmd := New()
			var out bytes.Buffer
			cmd.SetOut(&out)
			cmd.SetArgs(append([]string{"-c", "../../examples/sales/flow.yaml"}, tc.args...))
			err := cmd.Execute()
			if (err != nil) != tc.fail {
				t.Fatalf("unexpected status: %v", err)
			}
			got := out.String()
			if err != nil {
				got = err.Error()
			}
			if !strings.Contains(got, tc.want) {
				t.Fatalf("got %q", got)
			}
		})
	}
}
