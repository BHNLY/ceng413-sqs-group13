package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BHNLY/ceng413-sqs-group13/internal/tracker"
)

func call(t *testing.T, h http.Handler, method, path, body string) (int, []byte) {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func TestHealth(t *testing.T) {
	h := New(tracker.NewStore())
	for _, p := range []string{"/healthz", "/readyz"} {
		if c, _ := call(t, h, "GET", p, ""); c != 200 {
			t.Errorf("%s = %d", p, c)
		}
	}
}

// The demo flow from the brief: project -> epic -> requirement -> test -> sprint -> run -> fail a step -> board changes.
func TestDemoFlow(t *testing.T) {
	h := New(tracker.NewStore())
	call(t, h, "POST", "/api/projects", `{"Name":"Demo"}`)
	call(t, h, "POST", "/api/projects/1/epics", `{"Title":"Login","Priority":1}`)
	call(t, h, "POST", "/api/epics/2/requirements", `{"title":"User can log in"}`)
	call(t, h, "POST", "/api/requirements/3/tests", `{"Title":"Happy path","Steps":[{"action":"open"},{"action":"submit"}]}`)
	call(t, h, "POST", "/api/projects/1/sprints", `{"Name":"S1"}`)
	if c, _ := call(t, h, "PUT", "/api/sprints/5/requirements/3", ""); c != 204 {
		t.Fatalf("add to sprint = %d", c)
	}

	status := func() string {
		_, b := call(t, h, "GET", "/api/sprints/5/board", "")
		var bd tracker.Board
		if err := json.Unmarshal(b, &bd); err != nil {
			t.Fatal(err)
		}
		return string(bd.Requirements[0].Status)
	}
	if got := status(); got != "waiting_for_tests" {
		t.Fatalf("initial = %s", got)
	}
	call(t, h, "PUT", "/api/tests/4/steps/0", `{"Result":"passed"}`)
	call(t, h, "PUT", "/api/tests/4/steps/1", `{"Result":"passed"}`)
	if got := status(); got != "verified" {
		t.Fatalf("after pass = %s", got)
	}
	call(t, h, "PUT", "/api/tests/4/steps/1", `{"Result":"failed"}`)
	if got := status(); got != "failed" {
		t.Fatalf("after fail = %s", got)
	}
	if c, _ := call(t, h, "PUT", "/api/tests/4/steps/9", `{"Result":"passed"}`); c != 400 {
		t.Errorf("bad step = %d", c)
	}
	if c, _ := call(t, h, "GET", "/api/requirements/999", ""); c != 404 {
		t.Errorf("missing = %d", c)
	}
}

func TestIndexServesUI(t *testing.T) {
	code, body := call(t, New(tracker.NewStore()), "GET", "/", "")
	if code != 200 || !strings.Contains(string(body), "Requirements, sprints") {
		t.Fatalf("unexpected index: %d", code)
	}
}

func TestEditProjectEpicAndTest(t *testing.T) {
	h := New(tracker.NewStore())
	call(t, h, "POST", "/api/projects", `{"Name":"old"}`)                                     // id 1
	call(t, h, "POST", "/api/projects/1/epics", `{"Title":"e","Priority":2}`)                 // id 2
	call(t, h, "POST", "/api/epics/2/requirements", `{"Title":"r","Priority":1}`)             // id 3
	call(t, h, "POST", "/api/requirements/3/tests", `{"Title":"t","Steps":[{"action":"a"}]}`) // id 4
	call(t, h, "PUT", "/api/tests/4/steps/0", `{"Result":"failed"}`)

	if c, b := call(t, h, "PUT", "/api/projects/1", `{"Name":"new"}`); c != 200 || !strings.Contains(string(b), `"new"`) {
		t.Fatalf("rename: %d %s", c, b)
	}
	if c, _ := call(t, h, "PUT", "/api/projects/1", `{"Name":""}`); c != 400 {
		t.Fatalf("empty name: got %d want 400", c)
	}
	if c, _ := call(t, h, "PUT", "/api/projects/99", `{"Name":"x"}`); c != 404 {
		t.Fatalf("missing project: got %d want 404", c)
	}
	if c, b := call(t, h, "PUT", "/api/epics/2", `{"Title":"e2","Priority":1}`); c != 200 || !strings.Contains(string(b), "e2") {
		t.Fatalf("epic update: %d %s", c, b)
	}
	// Editing steps clears results, so the requirement goes back to waiting.
	c, b := call(t, h, "PUT", "/api/tests/4", `{"Title":"t2","Steps":[{"action":"x","expected":"y"},{"action":"z"}]}`)
	if c != 200 || !strings.Contains(string(b), `"not_run"`) || strings.Contains(string(b), `"failed"`) {
		t.Fatalf("test update: %d %s", c, b)
	}
	if c, _ := call(t, h, "PUT", "/api/tests/4", `{"Title":"t2","Steps":[]}`); c != 400 {
		t.Fatalf("no steps: got %d want 400", c)
	}
	_, rb := call(t, h, "GET", "/api/requirements/3", "")
	if !strings.Contains(string(rb), "waiting_for_tests") {
		t.Fatalf("requirement should wait for tests: %s", rb)
	}
}
