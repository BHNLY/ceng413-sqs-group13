package server

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"testing"

	"github.com/BHNLY/ceng413-sqs-group13/internal/tracker"
)

// Runs the demo flow against a real Postgres. Skipped unless TEST_DATABASE_URL is set.
func TestDemoFlowPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	pg, err := tracker.OpenPG(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()
	h := New(pg)

	id := func(body []byte) int {
		var v struct{ ID int }
		if err := json.Unmarshal(body, &v); err != nil || v.ID == 0 {
			t.Fatalf("no id in %s", body)
		}
		return v.ID
	}
	_, b := call(t, h, "POST", "/api/projects", `{"Name":"Demo"}`)
	proj := id(b)
	_, b = call(t, h, "POST", fmt.Sprintf("/api/projects/%d/epics", proj), `{"Title":"Login","Priority":1}`)
	epic := id(b)
	_, b = call(t, h, "POST", fmt.Sprintf("/api/epics/%d/requirements", epic), `{"title":"User can log in"}`)
	req := id(b)
	_, b = call(t, h, "POST", fmt.Sprintf("/api/requirements/%d/tests", req), `{"Title":"Happy path","Steps":[{"action":"open"},{"action":"submit"}]}`)
	test := id(b)
	_, b = call(t, h, "POST", fmt.Sprintf("/api/projects/%d/sprints", proj), `{"Name":"S1"}`)
	sprint := id(b)
	if c, _ := call(t, h, "PUT", fmt.Sprintf("/api/sprints/%d/requirements/%d", sprint, req), ""); c != 204 {
		t.Fatalf("add to sprint = %d", c)
	}

	status := func() string {
		_, b := call(t, h, "GET", fmt.Sprintf("/api/sprints/%d/board", sprint), "")
		var bd tracker.Board
		if err := json.Unmarshal(b, &bd); err != nil || len(bd.Requirements) != 1 {
			t.Fatalf("board: %s", b)
		}
		return string(bd.Requirements[0].Status)
	}
	step := func(n int, res string) {
		if c, body := call(t, h, "PUT", fmt.Sprintf("/api/tests/%d/steps/%d", test, n), `{"Result":"`+res+`"}`); c != 200 {
			t.Fatalf("set result = %d %s", c, body)
		}
	}
	if got := status(); got != "waiting_for_tests" {
		t.Fatalf("initial = %s", got)
	}
	step(0, "passed")
	step(1, "passed")
	if got := status(); got != "verified" {
		t.Fatalf("after pass = %s", got)
	}
	step(1, "failed")
	if got := status(); got != "failed" {
		t.Fatalf("after fail = %s", got)
	}
	if c, _ := call(t, h, "PUT", fmt.Sprintf("/api/tests/%d/steps/9", test), `{"Result":"passed"}`); c != 400 {
		t.Errorf("bad step = %d", c)
	}
	if c, _ := call(t, h, "GET", "/api/requirements/999999", ""); c != 404 {
		t.Errorf("missing = %d", c)
	}
	if c, b := call(t, h, "POST", fmt.Sprintf("/api/tests/%d/copy", test), ""); c != 201 {
		t.Errorf("copy = %d %s", c, b)
	}
	_, b = call(t, h, "GET", fmt.Sprintf("/api/tests/%d/history", test), "")
	var hist []tracker.HistoryEntry
	if err := json.Unmarshal(b, &hist); err != nil || len(hist) != 3 {
		t.Errorf("history = %s", b)
	}
}
