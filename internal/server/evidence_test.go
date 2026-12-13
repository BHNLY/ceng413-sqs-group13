package server

import (
	"bytes"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/BHNLY/ceng413-sqs-group13/internal/tracker"
)

// A valid 1x1 PNG.
var tinyPNG = []byte{
	0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a, 0, 0, 0, 0x0d, 'I', 'H', 'D', 'R', 0, 0, 0, 1, 0, 0, 0, 1, 8, 6, 0, 0, 0,
	0x1f, 0x15, 0xc4, 0x89, 0, 0, 0, 0x0d, 'I', 'D', 'A', 'T', 0x78, 0x9c, 0x63, 0xf8, 0xff, 0xff, 0x3f, 0, 5, 0xfe, 2, 0xfe,
	0xa7, 0x35, 0x81, 0x84, 0, 0, 0, 0, 'I', 'E', 'N', 'D', 0xae, 0x42, 0x60, 0x82,
}

func upload(t *testing.T, h http.Handler, path, filename string, data []byte) (int, []byte) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile("file", filename)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(data)
	_ = mw.Close()
	req := httptest.NewRequest("POST", path, &buf)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code, rec.Body.Bytes()
}

func evidenceFixture(t *testing.T) http.Handler {
	t.Helper()
	h := New(tracker.NewStore())
	call(t, h, "POST", "/api/projects", `{"Name":"p"}`)                                                      // 1
	call(t, h, "POST", "/api/projects/1/epics", `{"Title":"e","Priority":1}`)                                // 2
	call(t, h, "POST", "/api/epics/2/requirements", `{"Title":"r","Priority":1}`)                            // 3
	call(t, h, "POST", "/api/requirements/3/tests", `{"Title":"t","Steps":[{"action":"a"},{"action":"b"}]}`) // 4
	return h
}

func TestEvidenceUploadListDownloadDelete(t *testing.T) {
	h := evidenceFixture(t)

	code, body := upload(t, h, "/api/tests/4/steps/1/evidence", "../../evil name.png", tinyPNG)
	if code != 201 {
		t.Fatalf("upload: %d %s", code, body)
	}
	if !strings.Contains(string(body), `"name":"evil name.png"`) {
		t.Fatalf("file name was not cleaned: %s", body)
	}

	_, list := call(t, h, "GET", "/api/tests/4/evidence", "")
	if !strings.Contains(string(list), `"step":1`) || !strings.Contains(string(list), `"image/png"`) {
		t.Fatalf("list: %s", list)
	}

	req := httptest.NewRequest("GET", "/api/evidence/5", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), tinyPNG) {
		t.Fatalf("download: %d", rec.Code)
	}
	if !strings.HasPrefix(rec.Header().Get("Content-Disposition"), "attachment") ||
		rec.Header().Get("X-Content-Type-Options") != "nosniff" ||
		!strings.Contains(rec.Header().Get("Content-Security-Policy"), "sandbox") {
		t.Fatalf("download headers are not locked down: %v", rec.Header())
	}

	if c, _ := call(t, h, "DELETE", "/api/evidence/5", ""); c != 204 {
		t.Fatalf("delete: %d", c)
	}
	if c, _ := call(t, h, "GET", "/api/evidence/5", ""); c != 404 {
		t.Fatalf("after delete: %d", c)
	}
}

func TestEvidenceRejectsBadFiles(t *testing.T) {
	h := evidenceFixture(t)

	exe := append([]byte("MZ\x90\x00"), bytes.Repeat([]byte{0}, 100)...)
	if c, _ := upload(t, h, "/api/tests/4/steps/0/evidence", "tool.png", exe); c != 400 {
		t.Fatalf("executable renamed to .png: got %d want 400", c)
	}
	if c, _ := upload(t, h, "/api/tests/4/steps/0/evidence", "page.html", []byte("<html><script>alert(1)</script></html>")); c != 400 {
		t.Fatalf("html: got %d want 400", c)
	}
	if c, _ := upload(t, h, "/api/tests/4/steps/0/evidence", "empty.txt", nil); c != 400 {
		t.Fatalf("empty file: got %d want 400", c)
	}
	if c, _ := upload(t, h, "/api/tests/4/steps/9/evidence", "a.png", tinyPNG); c != 400 {
		t.Fatalf("step out of range: got %d want 400", c)
	}
	if c, _ := upload(t, h, "/api/tests/99/steps/0/evidence", "a.png", tinyPNG); c != 404 {
		t.Fatalf("unknown test: got %d want 404", c)
	}
	big := bytes.Repeat([]byte("a"), tracker.MaxEvidenceBytes+10)
	if c, _ := upload(t, h, "/api/tests/4/steps/0/evidence", "big.txt", big); c != 413 {
		t.Fatalf("too large: got %d want 413", c)
	}
	if c, _ := upload(t, h, "/api/tests/4/steps/0/evidence", "notes.txt", []byte("steps were fine")); c != 201 {
		t.Fatalf("plain text should be allowed, got %d", c)
	}
}

func TestEvidenceRemovedWhenStepsChange(t *testing.T) {
	h := evidenceFixture(t)
	upload(t, h, "/api/tests/4/steps/0/evidence", "a.png", tinyPNG)
	call(t, h, "PUT", "/api/tests/4", `{"Title":"t","Steps":[{"action":"new"}]}`)
	_, list := call(t, h, "GET", "/api/tests/4/evidence", "")
	if strings.TrimSpace(string(list)) != "[]" {
		t.Fatalf("old evidence should be gone after editing steps: %s", list)
	}
}

func TestEvidenceRoles(t *testing.T) {
	h := authedHandler(t)
	// An analyst may not attach evidence; QA is allowed past the role check (404: no such test).
	if c := as(t, h, tokBA, "POST", "/api/tests/1/steps/0/evidence", ""); c != 403 {
		t.Fatalf("analyst upload: got %d want 403", c)
	}
	if c := as(t, h, tokBA, "DELETE", "/api/evidence/1", ""); c != 403 {
		t.Fatalf("analyst delete: got %d want 403", c)
	}
	if c := as(t, h, tokQA, "DELETE", "/api/evidence/1", ""); c != 404 {
		t.Fatalf("qa delete: got %d want 404", c)
	}
	if c := as(t, h, "", "GET", "/api/evidence/1", ""); c != 401 {
		t.Fatalf("no login download: got %d want 401", c)
	}
}
