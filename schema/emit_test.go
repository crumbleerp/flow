package schema

import "testing"

func TestSystemNames(t *testing.T) {
	for _, name := range []string{"record.deleted", "thread.resolved", "key.created", "portal.completed"} {
		if err := (Effects{Emit: []string{name}}).validate("enter", Schema{}, false); err == nil {
			t.Fatal(name)
		}
	}
}
