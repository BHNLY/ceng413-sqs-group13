package server

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http/httptest"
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

// Evidence is stored in Postgres, so it must survive an app restart
// (simulated by closing the store and opening a new one) and the edit paths
// of the other features must still work on the real database.
func TestEvidenceAndEditsPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	open := func() *tracker.PGStore {
		pg, err := tracker.OpenPG(context.Background(), dsn)
		if err != nil {
			t.Fatal(err)
		}
		return pg
	}
	pg := open()
	h := New(pg)
	id := func(body []byte) int {
		var v struct{ ID int }
		if err := json.Unmarshal(body, &v); err != nil || v.ID == 0 {
			t.Fatalf("no id in %s", body)
		}
		return v.ID
	}
	_, b := call(t, h, "POST", "/api/projects", `{"Name":"Ev"}`)
	proj := id(b)
	if c, body := call(t, h, "PUT", fmt.Sprintf("/api/projects/%d", proj), `{"Name":"Ev renamed"}`); c != 200 {
		t.Fatalf("rename = %d %s", c, body)
	}
	_, b = call(t, h, "POST", fmt.Sprintf("/api/projects/%d/epics", proj), `{"Title":"E","Priority":2}`)
	epic := id(b)
	if c, body := call(t, h, "PUT", fmt.Sprintf("/api/epics/%d", epic), `{"Title":"E2","Priority":1}`); c != 200 {
		t.Fatalf("epic update = %d %s", c, body)
	}
	_, b = call(t, h, "POST", fmt.Sprintf("/api/epics/%d/requirements", epic), `{"Title":"R"}`)
	req := id(b)
	_, b = call(t, h, "POST", fmt.Sprintf("/api/requirements/%d/tests", req), `{"Title":"T","Steps":[{"action":"a"},{"action":"b"}]}`)
	test := id(b)

	code, body := upload(t, h, fmt.Sprintf("/api/tests/%d/steps/1/evidence", test), "shot.png", tinyPNG)
	if code != 201 {
		t.Fatalf("upload = %d %s", code, body)
	}
	ev := id(body)

	// "Restart": a brand-new store on the same database.
	_ = pg.Close()
	pg = open()
	defer pg.Close()
	h = New(pg)

	req2 := httptest.NewRequest("GET", fmt.Sprintf("/api/evidence/%d", ev), nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req2)
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), tinyPNG) {
		t.Fatalf("evidence did not survive a restart: %d", rec.Code)
	}
	if c, _ := upload(t, h, fmt.Sprintf("/api/tests/%d/steps/5/evidence", test), "x.png", tinyPNG); c != 400 {
		t.Errorf("step out of range = %d", c)
	}
	// Editing the steps drops evidence that belonged to the old steps.
	if c, body := call(t, h, "PUT", fmt.Sprintf("/api/tests/%d", test), `{"Title":"T2","Steps":[{"action":"x"}]}`); c != 200 {
		t.Fatalf("test update = %d %s", c, body)
	}
	if c, _ := call(t, h, "GET", fmt.Sprintf("/api/evidence/%d", ev), ""); c != 404 {
		t.Errorf("evidence after step edit = %d, want 404", c)
	}
}

func TestDeleteRequirementPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	pg, err := tracker.OpenPG(context.Background(), dsn)
	if err != nil {
		t.Fatal(err)
	}
	h := New(pg)
	id := func(body []byte) int {
		var v struct{ ID int }
		if err := json.Unmarshal(body, &v); err != nil || v.ID == 0 {
			t.Fatalf("no id in %s", body)
		}
		return v.ID
	}
	_, b := call(t, h, "POST", "/api/projects", `{"Name":"Del"}`)
	proj := id(b)
	_, b = call(t, h, "POST", fmt.Sprintf("/api/projects/%d/epics", proj), `{"Title":"E","Priority":1}`)
	epic := id(b)
	_, b = call(t, h, "POST", fmt.Sprintf("/api/epics/%d/requirements", epic), `{"Title":"R"}`)
	req := id(b)
	_, b = call(t, h, "POST", fmt.Sprintf("/api/requirements/%d/tests", req), `{"Title":"T","Steps":[{"action":"a"}]}`)
	test := id(b)
	_, b = call(t, h, "POST", fmt.Sprintf("/api/projects/%d/sprints", proj), `{"Name":"S"}`)
	sp := id(b)
	call(t, h, "PUT", fmt.Sprintf("/api/sprints/%d/requirements/%d", sp, req), "")
	call(t, h, "PUT", fmt.Sprintf("/api/tests/%d/steps/0", test), `{"Result":"passed"}`)
	if code, body := upload(t, h, fmt.Sprintf("/api/tests/%d/steps/0/evidence", test), "shot.png", tinyPNG); code != 201 {
		t.Fatalf("upload = %d %s", code, body)
	}
	if c, body := call(t, h, "DELETE", fmt.Sprintf("/api/requirements/%d", req), ""); c != 204 {
		t.Fatalf("delete = %d %s", c, body)
	}
	if c, _ := call(t, h, "GET", fmt.Sprintf("/api/requirements/%d", req), ""); c != 404 {
		t.Fatalf("requirement still there: %d", c)
	}
	if c, _ := call(t, h, "GET", fmt.Sprintf("/api/sprints/%d/board", sp), ""); c != 200 {
		t.Fatalf("board after delete = %d", c)
	}
}
