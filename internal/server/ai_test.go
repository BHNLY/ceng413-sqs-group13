package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BHNLY/ceng413-sqs-group13/internal/ai"
	"github.com/BHNLY/ceng413-sqs-group13/internal/tracker"
)

// fakeAI returns a canned reply and remembers the last prompt it was given.
type fakeAI struct {
	reply  string
	err    error
	prompt string
}

func (f *fakeAI) Complete(_ context.Context, _, user string) (string, error) {
	f.prompt = user
	return f.reply, f.err
}
func (f *fakeAI) Model() string    { return "fake-model" }
func (f *fakeAI) Models() []string { return []string{"fake-model"} }

// project 1, epic 2, requirements 3 (priority 2) and 4 (priority 1), test 5 on requirement 3, sprint 6
func aiFixture(t *testing.T, f *fakeAI) http.Handler {
	t.Helper()
	var assistant ai.Assistant
	if f != nil {
		assistant = f
	}
	h := NewWithAuth(tracker.NewStore(), nil, assistant)
	call(t, h, "POST", "/api/projects", `{"Name":"p"}`)
	call(t, h, "POST", "/api/projects/1/epics", `{"Title":"e","Priority":1}`)
	call(t, h, "POST", "/api/epics/2/requirements", `{"Title":"Login","Priority":2}`)
	call(t, h, "POST", "/api/epics/2/requirements", `{"Title":"Export","Priority":1}`)
	call(t, h, "POST", "/api/requirements/3/tests", `{"Title":"Happy","Steps":[{"action":"a"}]}`)
	call(t, h, "POST", "/api/projects/1/sprints", `{"Name":"S1"}`)
	call(t, h, "PUT", "/api/sprints/6/requirements/3", "")
	return h
}

func TestAIDisabledByDefault(t *testing.T) {
	h := aiFixture(t, nil)
	if _, b := call(t, h, "GET", "/api/ai/status", ""); !strings.Contains(string(b), `"enabled":false`) {
		t.Fatalf("status: %s", b)
	}
	for _, p := range []string{"/api/projects/1/ai/priorities", "/api/requirements/3/ai/test-drafts", "/api/sprints/6/ai/summary"} {
		if c, _ := call(t, h, "POST", p, ""); c != 503 {
			t.Errorf("%s without AI: got %d want 503", p, c)
		}
	}
}

func TestAIPrioritiesAreValidatedAndNeverApplied(t *testing.T) {
	f := &fakeAI{reply: "```json\n" + `{"suggestions":[
		{"id":3,"priority":1,"reason":"core login"},
		{"id":4,"priority":1,"reason":"unchanged, must be dropped"},
		{"id":99,"priority":1,"reason":"unknown id"},
		{"id":3,"priority":2,"reason":"duplicate"},
		{"id":4,"priority":9,"reason":"out of range"}]}` + "\n```"}
	h := aiFixture(t, f)
	code, body := call(t, h, "POST", "/api/projects/1/ai/priorities", "")
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	s := string(body)
	if !strings.Contains(s, `"id":3`) || !strings.Contains(s, `"current":2`) || !strings.Contains(s, `"priority":1`) {
		t.Fatalf("valid suggestion missing: %s", s)
	}
	if strings.Contains(s, "unchanged") || strings.Contains(s, "unknown id") || strings.Contains(s, "out of range") || strings.Contains(s, "duplicate") {
		t.Fatalf("invalid suggestions leaked through: %s", s)
	}
	// The proposal must not have changed the requirement.
	if _, b := call(t, h, "GET", "/api/requirements/3", ""); !strings.Contains(string(b), `"priority":2`) {
		t.Fatalf("AI changed data on its own: %s", b)
	}
	if !strings.Contains(f.prompt, "Login") {
		t.Fatalf("requirement data not sent to the model: %s", f.prompt)
	}
}

func TestAITestDraftsAreClippedAndChecked(t *testing.T) {
	long := strings.Repeat("x", 900)
	f := &fakeAI{reply: `{"drafts":[
		{"title":"Wrong password","steps":[{"action":"open login","expected":"form"},{"action":"` + long + `","expected":"error"}]},
		{"title":"","steps":[{"action":"no title"}]},
		{"title":"No steps","steps":[]}]}`}
	h := aiFixture(t, f)
	code, body := call(t, h, "POST", "/api/requirements/3/ai/test-drafts", "")
	if code != 200 {
		t.Fatalf("%d %s", code, body)
	}
	s := string(body)
	if !strings.Contains(s, "Wrong password") || strings.Contains(s, "no title") || strings.Contains(s, "No steps") {
		t.Fatalf("draft filtering wrong: %s", s)
	}
	if strings.Contains(s, strings.Repeat("x", 301)) {
		t.Fatalf("long step was not clipped")
	}
	if _, b := call(t, h, "GET", "/api/requirements/3", ""); strings.Count(string(b), `"title":"`) != 2 { // requirement + its one test
		t.Fatalf("drafts were saved without the user's approval: %s", b)
	}
}

func TestAISummaryAndErrors(t *testing.T) {
	f := &fakeAI{reply: `{"summary":"One requirement is waiting for tests."}`}
	h := aiFixture(t, f)
	if c, b := call(t, h, "POST", "/api/sprints/6/ai/summary", ""); c != 200 || !strings.Contains(string(b), "waiting for tests") {
		t.Fatalf("summary: %d %s", c, b)
	}
	f.reply = "this is not json"
	if c, _ := call(t, h, "POST", "/api/sprints/6/ai/summary", ""); c != 502 {
		t.Fatalf("unreadable reply: got %d want 502", c)
	}
	f.err = ai.ErrBusy
	if c, _ := call(t, h, "POST", "/api/sprints/6/ai/summary", ""); c != 429 {
		t.Fatalf("busy: got %d want 429", c)
	}
	f.err = ai.ErrUnavailable
	if c, b := call(t, h, "POST", "/api/sprints/6/ai/summary", ""); c != 502 || strings.Contains(string(b), "budget") {
		t.Fatalf("unavailable: got %d %s", c, b)
	}
	if c, _ := call(t, h, "POST", "/api/sprints/999/ai/summary", ""); c != 404 {
		t.Fatalf("unknown sprint: got %d want 404", c)
	}
}

func TestAIRoles(t *testing.T) {
	au, _ := ParseUsers("pm:manager:" + tokPM + ";ba:analyst:" + tokBA + ";qa:qa:" + tokQA)
	h := NewWithAuth(tracker.NewStore(), au, &fakeAI{reply: `{"suggestions":[],"summary":"ok"}`})
	for _, tc := range []struct {
		tok, path string
		want      int
	}{
		{"", "/api/projects/1/ai/priorities", 401},
		{tokQA, "/api/projects/1/ai/priorities", 403},
		{tokQA, "/api/requirements/1/ai/test-drafts", 403},
		{tokBA, "/api/projects/1/ai/priorities", 200}, // allowed (empty project, nothing to suggest)
		{tokQA, "/api/sprints/1/ai/summary", 404},     // everyone may ask for a summary
	} {
		req := httptest.NewRequest("POST", tc.path, nil)
		if tc.tok != "" {
			req.Header.Set("Authorization", "Bearer "+tc.tok)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != tc.want {
			t.Errorf("%s as %q: got %d want %d", tc.path, tc.tok, rec.Code, tc.want)
		}
	}
}

func TestExtractJSON(t *testing.T) {
	var v struct{ A int }
	for _, in := range []string{`{"A":1}`, "```json\n{\"A\":1}\n```", `Sure! {"A":1} Hope it helps.`} {
		v.A = 0
		if err := ai.ExtractJSON(in, &v); err != nil || v.A != 1 {
			t.Errorf("ExtractJSON(%q) = %v, %+v", in, err, v)
		}
	}
	if err := ai.ExtractJSON("no json here", &v); err == nil {
		t.Error("expected an error for text without JSON")
	}
}
