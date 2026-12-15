package server

import (
	"fmt"
	"strings"
	"testing"

	"github.com/BHNLY/ceng413-sqs-group13/internal/tracker"
)

func TestTextLimits(t *testing.T) {
	h := New(tracker.NewStore())
	call(t, h, "POST", "/api/projects", `{"Name":"p"}`)                                       // 1
	call(t, h, "POST", "/api/projects/1/epics", `{"Title":"e","Priority":1}`)                 // 2
	call(t, h, "POST", "/api/epics/2/requirements", `{"title":"r"}`)                          // 3
	call(t, h, "POST", "/api/requirements/3/tests", `{"Title":"t","Steps":[{"action":"a"}]}`) // 4

	long := func(n int) string { return strings.Repeat("a", n) }
	cases := []struct {
		name, method, path, body string
		want                     int
	}{
		{"project ok at limit", "POST", "/api/projects", fmt.Sprintf(`{"Name":%q}`, long(maxName)), 201},
		{"project too long", "POST", "/api/projects", fmt.Sprintf(`{"Name":%q}`, long(maxName+1)), 400},
		{"rename too long", "PUT", "/api/projects/1", fmt.Sprintf(`{"Name":%q}`, long(maxName+1)), 400},
		{"epic too long", "POST", "/api/projects/1/epics", fmt.Sprintf(`{"Title":%q,"Priority":1}`, long(maxName+1)), 400},
		{"epic edit too long", "PUT", "/api/epics/2", fmt.Sprintf(`{"Title":%q,"Priority":1}`, long(maxName+1)), 400},
		{"sprint too long", "POST", "/api/projects/1/sprints", fmt.Sprintf(`{"Name":%q}`, long(maxName+1)), 400},
		{"req title too long", "POST", "/api/epics/2/requirements", fmt.Sprintf(`{"title":%q}`, long(maxTitle+1)), 400},
		{"req description ok at limit", "POST", "/api/epics/2/requirements", fmt.Sprintf(`{"title":"x","description":%q}`, long(maxLongText)), 201},
		{"req description too long", "POST", "/api/epics/2/requirements", fmt.Sprintf(`{"title":"x","description":%q}`, long(maxLongText+1)), 400},
		{"req criteria too long", "POST", "/api/epics/2/requirements", fmt.Sprintf(`{"title":"x","acceptance_criteria":%q}`, long(maxLongText+1)), 400},
		{"req edit too long", "PUT", "/api/requirements/3", fmt.Sprintf(`{"title":"x","description":%q}`, long(maxLongText+1)), 400},
		{"test title too long", "POST", "/api/requirements/3/tests", fmt.Sprintf(`{"Title":%q,"Steps":[{"action":"a"}]}`, long(maxTitle+1)), 400},
		{"step action too long", "POST", "/api/requirements/3/tests", fmt.Sprintf(`{"Title":"t","Steps":[{"action":%q}]}`, long(maxStepText+1)), 400},
		{"step expected too long", "PUT", "/api/tests/4", fmt.Sprintf(`{"Title":"t","Steps":[{"action":"a","expected":%q}]}`, long(maxStepText+1)), 400},
		{"too many steps", "POST", "/api/requirements/3/tests", fmt.Sprintf(`{"Title":"t","Steps":[%s]}`, strings.TrimSuffix(strings.Repeat(`{"action":"a"},`, maxStepsInTest+1), ",")), 400},
	}
	for _, c := range cases {
		if code, body := call(t, h, c.method, c.path, c.body); code != c.want {
			t.Errorf("%s: got %d want %d (%s)", c.name, code, c.want, body)
		}
	}
	// Characters are counted, not bytes: 120 Turkish letters (2 bytes each) must be accepted.
	if code, _ := call(t, h, "POST", "/api/projects", fmt.Sprintf(`{"Name":%q}`, strings.Repeat("ş", maxName))); code != 201 {
		t.Errorf("multibyte name at limit: got %d want 201", code)
	}
	// A refused edit must not change the stored requirement.
	if _, body := call(t, h, "GET", "/api/requirements/3", ""); !strings.Contains(string(body), `"title":"r"`) {
		t.Errorf("requirement changed after refused edit: %s", body)
	}
}
