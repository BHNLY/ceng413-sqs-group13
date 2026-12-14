package server

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BHNLY/ceng413-sqs-group13/internal/tracker"
)

// Fake tokens that only exist in this test file.
const (
	tokPM = "pm-token-0123456789"
	tokBA = "ba-token-0123456789"
	tokQA = "qa-token-0123456789"
)

func authedHandler(t *testing.T) http.Handler {
	t.Helper()
	au, err := ParseUsers("pm:manager:" + tokPM + ";ba:analyst:" + tokBA + ";qa:qa:" + tokQA)
	if err != nil {
		t.Fatal(err)
	}
	return NewWithAuth(tracker.NewStore(), au, nil)
}

func as(t *testing.T, h http.Handler, token, method, path, body string) int {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func TestAuthRequiredAndRoles(t *testing.T) {
	h := authedHandler(t)

	if c := as(t, h, "", "GET", "/api/projects", ""); c != 401 {
		t.Fatalf("no token: got %d want 401", c)
	}
	if c := as(t, h, "wrong-token-0123456789", "GET", "/api/projects", ""); c != 401 {
		t.Fatalf("bad token: got %d want 401", c)
	}
	if c := as(t, h, "", "GET", "/healthz", ""); c != 200 {
		t.Fatalf("health must stay open, got %d", c)
	}
	if c := as(t, h, "", "GET", "/", ""); c != 200 {
		t.Fatalf("page must stay open, got %d", c)
	}

	// Only the manager creates projects and sprints.
	if c := as(t, h, tokBA, "POST", "/api/projects", `{"Name":"x"}`); c != 403 {
		t.Fatalf("analyst create project: got %d want 403", c)
	}
	if c := as(t, h, tokQA, "POST", "/api/projects", `{"Name":"x"}`); c != 403 {
		t.Fatalf("qa create project: got %d want 403", c)
	}
	if c := as(t, h, tokPM, "POST", "/api/projects", `{"Name":"x"}`); c != 201 {
		t.Fatalf("manager create project: got %d want 201", c)
	}
	if c := as(t, h, tokBA, "POST", "/api/projects/1/sprints", `{"Name":"s"}`); c != 403 {
		t.Fatalf("analyst create sprint: got %d want 403", c)
	}

	// Analyst designs requirements and tests; QA may not.
	if c := as(t, h, tokBA, "POST", "/api/projects/1/epics", `{"Title":"e","Priority":1}`); c != 201 {
		t.Fatalf("analyst create epic: got %d want 201", c)
	}
	if c := as(t, h, tokQA, "POST", "/api/epics/2/requirements", `{"Title":"r"}`); c != 403 {
		t.Fatalf("qa create requirement: got %d want 403", c)
	}
	if c := as(t, h, tokBA, "POST", "/api/epics/2/requirements", `{"Title":"r","Priority":1}`); c != 201 {
		t.Fatalf("analyst create requirement: got %d want 201", c)
	}
	if c := as(t, h, tokBA, "POST", "/api/requirements/3/tests", `{"Title":"t","Steps":[{"action":"a","expected":"b"}]}`); c != 201 {
		t.Fatalf("analyst create test: got %d want 201", c)
	}

	// QA records results; the analyst may not.
	if c := as(t, h, tokBA, "PUT", "/api/tests/4/steps/0", `{"Result":"passed"}`); c != 403 {
		t.Fatalf("analyst set result: got %d want 403", c)
	}
	if c := as(t, h, tokQA, "PUT", "/api/tests/4/steps/0", `{"Result":"passed"}`); c != 200 {
		t.Fatalf("qa set result: got %d want 200", c)
	}

	// Everyone signed in can read.
	for _, tok := range []string{tokPM, tokBA, tokQA} {
		if c := as(t, h, tok, "GET", "/api/projects", ""); c != 200 {
			t.Fatalf("read with %s: got %d want 200", tok, c)
		}
	}
}

func TestParseUsersRejectsBadConfig(t *testing.T) {
	for name, spec := range map[string]string{
		"empty":       "",
		"no token":    "a:manager",
		"bad role":    "a:admin:0123456789abcdef",
		"short token": "a:manager:short",
		"duplicate":   "a:manager:0123456789abcdef;a:qa:fedcba9876543210",
	} {
		if _, err := ParseUsers(spec); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestDeleteRequirementRoles(t *testing.T) {
	h := authedHandler(t)
	as(t, h, tokPM, "POST", "/api/projects", `{"Name":"x"}`)                                                      // 1
	as(t, h, tokBA, "POST", "/api/projects/1/epics", `{"Title":"e","Priority":1}`)                                // 2
	as(t, h, tokBA, "POST", "/api/epics/2/requirements", `{"Title":"r","Priority":1}`)                            // 3
	as(t, h, tokBA, "POST", "/api/requirements/3/tests", `{"Title":"t","Steps":[{"action":"a","expected":"b"}]}`) // 4

	if c := as(t, h, tokQA, "DELETE", "/api/requirements/3", ""); c != 403 {
		t.Fatalf("qa delete requirement: got %d want 403", c)
	}
	if c := as(t, h, "", "DELETE", "/api/requirements/3", ""); c != 401 {
		t.Fatalf("no token delete: got %d want 401", c)
	}
	if c := as(t, h, tokBA, "DELETE", "/api/requirements/3", ""); c != 204 {
		t.Fatalf("analyst delete requirement: got %d want 204", c)
	}
	if c := as(t, h, tokBA, "GET", "/api/requirements/3", ""); c != 404 {
		t.Fatalf("deleted requirement must be gone, got %d", c)
	}
	if c := as(t, h, tokBA, "DELETE", "/api/requirements/3", ""); c != 404 {
		t.Fatalf("second delete: got %d want 404", c)
	}
}

func TestEditRequirementRoles(t *testing.T) {
	h := authedHandler(t)
	as(t, h, tokPM, "POST", "/api/projects", `{"Name":"x"}`)                           // 1
	as(t, h, tokBA, "POST", "/api/projects/1/epics", `{"Title":"e","Priority":1}`)     // 2
	as(t, h, tokBA, "POST", "/api/epics/2/requirements", `{"Title":"r","Priority":2}`) // 3

	body := `{"Title":"r2","Description":"d","acceptance_criteria":"a","Priority":1}`
	if c := as(t, h, tokQA, "PUT", "/api/requirements/3", body); c != 403 {
		t.Fatalf("qa edit requirement: got %d want 403", c)
	}
	if c := as(t, h, tokBA, "PUT", "/api/requirements/3", body); c != 200 {
		t.Fatalf("analyst edit requirement: got %d want 200", c)
	}
	if c := as(t, h, tokBA, "PUT", "/api/requirements/3", `{"Title":"","Priority":1}`); c != 400 {
		t.Fatalf("empty title: got %d want 400", c)
	}
	req := httptest.NewRequest("GET", "/api/requirements/3", nil)
	req.Header.Set("Authorization", "Bearer "+tokQA)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if !strings.Contains(rec.Body.String(), `"title":"r2"`) || !strings.Contains(rec.Body.String(), `"acceptance_criteria":"a"`) {
		t.Fatalf("edit not saved: %s", rec.Body.String())
	}
}
