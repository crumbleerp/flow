package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"testing"

	"github.com/crumbleerp/flow"
	"github.com/crumbleerp/flow/internal/testdb"
)

func TestCredentials(t *testing.T) {
	c := testdb.New(t)()
	defer c.Close(t.Context())
	t.Setenv("FLOW_DATABASE_URL", testdb.URL(c))
	run := func(want error, args ...string) []byte {
		t.Helper()
		var out bytes.Buffer
		cmd := New()
		cmd.SetOut(&out)
		cmd.SetArgs(args)
		if err := cmd.ExecuteContext(t.Context()); !errors.Is(err, want) {
			t.Fatal(args, err)
		}
		return out.Bytes()
	}
	run(nil, "migrate", "apply", "-c", "../../examples/sales/access.yaml")
	var issuer, session flow.Credential
	if err := json.Unmarshal(run(nil, "keys", "create", "--name", "app", "--service", "website", "--delegate", "reader"), &issuer); err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(run(nil, "keys", "get", string(issuer.Key.ID)), []byte(issuer.Secret)) {
		t.Fatal("secret leaked")
	}
	t.Setenv("FLOW_API_KEY", issuer.Secret)
	if err := json.Unmarshal(run(nil, "identities", "login", "user", "--scope", "reader"), &session); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FLOW_API_KEY", session.Secret)
	run(nil, "records", "list", "sales")
	run(flow.ErrDenied, "records", "create", "sales", "--set", "name=test")
	run(flow.ErrDenied, "migrate", "apply", "-c", "../../examples/sales/access.yaml")
	run(flow.ErrDenied, "identities", "grant", string(session.Key.Subject), "--roles", "admin")
	t.Setenv("FLOW_API_KEY", "")
	run(flow.ErrKey, "records", "list", "sales")
}
