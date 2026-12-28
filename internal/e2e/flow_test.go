// Package e2e exercises the shipped CLI and HTTP API against isolated databases.
package e2e

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/crumbleerp/flow/internal/testdb"
)

var binary string

func TestMain(m *testing.M) {
	if os.Getenv("FLOW_TEST_DATABASE_URL") == "" {
		os.Exit(m.Run())
	}
	dir, err := os.MkdirTemp("", "flow-e2e-*")
	if err != nil {
		panic(err)
	}
	binary = filepath.Join(dir, "flow")
	args := []string{"build", "-o", binary, "../../cmd/flow"}
	if race {
		args = append([]string{"build", "-race"}, args[1:]...)
	}
	cmd := exec.Command("go", args...)
	cmd.Stderr = os.Stderr
	if err := cmd.Run(); err != nil {
		os.RemoveAll(dir)
		panic(err)
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}

type object = map[string]any
type instance struct {
	dsn, url, admin string
	client          *http.Client
	stop            func()
}

func (s *instance) command(ctx context.Context, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, binary, args...)
	cmd.Dir = "../.."
	cmd.Env = []string{"FLOW_DATABASE_URL=" + s.dsn, "GORACE=atexit_sleep_ms=0"}
	if os.Getenv("FLOW_TEST_S3") != "" {
		cmd.Env = append(cmd.Env, "FLOW_S3_ACCESS_KEY="+os.Getenv("FLOW_S3_ACCESS_KEY"), "FLOW_S3_SECRET_KEY="+os.Getenv("FLOW_S3_SECRET_KEY"))
	}
	return cmd
}
func (s *instance) cli(t testing.TB, args ...string) string {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 20*time.Second)
	defer cancel()
	cmd := s.command(ctx, args...)
	cmd.Stderr = os.Stderr
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("%s: %v", args[0], err)
	}
	return strings.TrimSpace(string(out))
}

type session struct {
	Secret string
	Key    struct{ ID string }
}

func (s *instance) login(t testing.TB, role string) session {
	t.Helper()
	var key session
	if err := json.Unmarshal([]byte(s.cli(t, "identities", "login", role, "--assign", role)), &key); err != nil || key.Secret == "" || key.Key.ID == "" {
		t.Fatal("invalid login response", err)
	}
	return key
}
func start(t testing.TB, file string) *instance {
	t.Helper()
	c := testdb.New(t)()
	s := &instance{dsn: testdb.URL(c), client: &http.Client{Timeout: 15 * time.Second, Transport: &http.Transport{MaxIdleConnsPerHost: 16}}}
	c.Close(t.Context())
	s.cli(t, "migrate", "apply", "-c", file)
	s.admin = s.login(t, "admin").Secret
	s.serve(t)
	t.Cleanup(func() { s.stop(); s.client.CloseIdleConnections() })
	return s
}
func (s *instance) serve(t testing.TB) {
	t.Helper()
	cmd := s.command(context.Background(), "serve", "--listen", "127.0.0.1:0")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	timer := time.AfterFunc(15*time.Second, func() { cmd.Process.Kill() })
	r := bufio.NewReader(stderr)
	line, err := r.ReadString('\n')
	timer.Stop()
	if err != nil || !strings.HasPrefix(line, "Flow listening at ") {
		cmd.Process.Kill()
		cmd.Wait()
		t.Fatal("server startup", line, err)
	}
	s.url = strings.TrimSpace(strings.TrimPrefix(line, "Flow listening at "))
	done := make(chan struct{})
	go func() { io.Copy(os.Stderr, r); close(done) }()
	s.stop = func() {
		cmd.Process.Signal(os.Interrupt)
		timer := time.AfterFunc(10*time.Second, func() { cmd.Process.Kill() })
		defer timer.Stop()
		<-done
		if err := cmd.Wait(); err != nil {
			t.Error("serve", err)
		}
	}
}

type response struct {
	Data   object
	Errors []struct {
		Message    string
		Extensions struct{ Code string }
	}
}

func (s *instance) post(ctx context.Context, key, query string, vars object, accept string) (*http.Response, error) {
	raw, err := json.Marshal(object{"query": query, "variables": vars})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, "POST", s.url, bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	req.Header.Set("Accept", accept)
	return s.client.Do(req)
}
func (s *instance) call(ctx context.Context, key, q string, v object) (response, error) {
	var out response
	res, err := s.post(ctx, key, q, v, "application/json")
	if err != nil {
		return out, err
	}
	defer res.Body.Close()
	if err = json.NewDecoder(res.Body).Decode(&out); err != nil {
		return out, err
	}
	if res.StatusCode != 200 {
		return out, fmt.Errorf("HTTP %d %v", res.StatusCode, out.Errors)
	}
	return out, nil
}
func (s *instance) query(t testing.TB, key, q string, v object) object {
	t.Helper()
	out, err := s.call(t.Context(), key, q, v)
	if err != nil || len(out.Errors) != 0 || out.Data == nil {
		t.Fatalf("%s: %v %v", q, err, out.Errors)
	}
	return out.Data
}
func (s *instance) fail(t testing.TB, code, q string, v object) {
	t.Helper()
	out, err := s.call(t.Context(), s.admin, q, v)
	if err != nil || len(out.Errors) != 1 || out.Errors[0].Extensions.Code != code {
		t.Fatalf("%s: expected %s got %v %v", q, code, err, out)
	}
}

const sales = "examples/sales/discussion.yaml"
const create = `mutation($fields:Create_sales!){card:create_sales(fields:$fields){id placement position version stage fields{name amount email status verified}}}`
const edit = `mutation($id:ID!,$version:Int!,$fields:Edit_sales!){card:edit_sales(id:$id,version:$version,fields:$fields){id version fields{name amount verified email}}}`
const get = `query($id:ID!){card:get_sales(id:$id){id placement position version stage fields{name amount email status verified}}}`

func (s *instance) create(t testing.TB, fields object) object {
	t.Helper()
	return s.query(t, s.admin, create, object{"fields": fields})["card"].(object)
}
