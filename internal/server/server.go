// Package server exposes the tracker over a small JSON API plus a landing page.
package server

import (
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"net/http"
	"strconv"

	"github.com/BHNLY/ceng413-sqs-group13/internal/ai"
	"github.com/BHNLY/ceng413-sqs-group13/internal/tracker"
)

//go:embed web/index.html
var indexHTML []byte

type API struct {
	st tracker.Repository
	ai ai.Assistant // nil when AI is not enabled for the service
}

// New builds the HTTP handler in open mode (no login). Use NewWithAuth in production.
func New(st tracker.Repository) http.Handler { return NewWithAuth(st, nil, nil) }

var (
	anyRole  = []Role{Manager, Analyst, QA}
	designer = []Role{Manager, Analyst} // writes requirements and test cases
	executor = []Role{Manager, QA}      // records test results
	managers = []Role{Manager}          // projects, sprints
)

// NewWithAuth builds the HTTP handler. Health probes and the static page need
// no login; every /api route requires a token and a role that is allowed.
func NewWithAuth(st tracker.Repository, au *Auth, assistant ai.Assistant) http.Handler {
	a := &API{st: st, ai: assistant}
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", ok)
	m.HandleFunc("GET /readyz", ok)
	m.HandleFunc("GET /{$}", a.index)

	route := func(pattern string, roles []Role, h http.HandlerFunc) { m.HandleFunc(pattern, au.guard(roles, h)) }
	route("GET /api/me", anyRole, func(w http.ResponseWriter, r *http.Request) {
		name, role, _ := au.identify(r)
		write(w, 200, map[string]any{"name": name, "role": role, "auth": au != nil})
	})

	route("GET /api/projects", anyRole, a.list(func(*http.Request) (any, error) { return st.ListProjects() }))
	route("POST /api/projects", managers, a.createProject)
	route("PUT /api/projects/{id}", managers, a.renameProject)
	route("POST /api/projects/{id}/archive", managers, a.byID(func(w http.ResponseWriter, r *http.Request, id int) error { return st.ArchiveProject(id) }))
	route("GET /api/projects/{id}/epics", anyRole, a.listByID(func(id int) (any, error) { return st.ListEpics(id) }))
	route("POST /api/projects/{id}/epics", designer, a.createEpic)
	route("PUT /api/epics/{id}", designer, a.updateEpic)
	route("GET /api/projects/{id}/requirements", anyRole, a.listRequirements)
	route("POST /api/epics/{id}/requirements", designer, a.createRequirement)
	route("PUT /api/requirements/{id}", designer, a.updateRequirement)
	route("GET /api/requirements/{id}", anyRole, a.getRequirement)
	route("DELETE /api/requirements/{id}", designer, a.byID(func(w http.ResponseWriter, r *http.Request, id int) error { return st.DeleteRequirement(id) }))
	route("POST /api/requirements/{id}/tests", designer, a.createTest)
	route("PUT /api/tests/{id}", designer, a.updateTest)
	route("POST /api/tests/{id}/copy", designer, a.copyTest)
	route("PUT /api/tests/{id}/steps/{n}", executor, a.setResult)
	route("GET /api/tests/{id}/history", anyRole, a.history)
	route("POST /api/tests/{id}/steps/{n}/evidence", executor, a.uploadEvidence)
	route("GET /api/tests/{id}/evidence", anyRole, a.listEvidence)
	route("GET /api/evidence/{id}", anyRole, a.downloadEvidence)
	route("DELETE /api/evidence/{id}", executor, a.byID(func(w http.ResponseWriter, r *http.Request, id int) error { return st.DeleteEvidence(id) }))
	route("GET /api/projects/{id}/sprints", anyRole, a.listByID(func(id int) (any, error) { return st.ListSprints(id) }))
	route("POST /api/projects/{id}/sprints", managers, a.createSprint)
	route("PUT /api/sprints/{id}/state", managers, a.sprintState)
	route("PUT /api/sprints/{id}/requirements/{rid}", managers, a.sprintAdd)
	route("DELETE /api/sprints/{id}/requirements/{rid}", managers, a.sprintRemove)
	route("GET /api/sprints/{id}/board", anyRole, a.board)
	a.aiRoutes(m, au)
	return m
}

func ok(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte("ok"))
}

func write(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func fail(w http.ResponseWriter, err error) {
	code := http.StatusInternalServerError
	switch {
	case errors.Is(err, tracker.ErrNotFound):
		code = http.StatusNotFound
	case errors.Is(err, tracker.ErrInvalid):
		code = http.StatusBadRequest
	}
	write(w, code, map[string]string{"error": err.Error()})
}

func pathInt(r *http.Request, name string) (int, error) {
	n, err := strconv.Atoi(r.PathValue(name))
	if err != nil {
		return 0, tracker.ErrInvalid
	}
	return n, nil
}

func decode(r *http.Request, v any) error {
	r.Body = http.MaxBytesReader(nil, r.Body, 1<<20)
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		return tracker.ErrInvalid
	}
	return nil
}

func (a *API) list(f func(*http.Request) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out, err := f(r)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, out)
	}
}

func (a *API) listByID(f func(int) (any, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathInt(r, "id")
		if err != nil {
			fail(w, err)
			return
		}
		out, err := f(id)
		if err != nil {
			fail(w, err)
			return
		}
		write(w, 200, out)
	}
}

// byID wraps handlers that only need the {id} path value and return no body (204) unless they write one.
func (a *API) byID(f func(http.ResponseWriter, *http.Request, int) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := pathInt(r, "id")
		if err != nil {
			fail(w, err)
			return
		}
		rec := &statusRecorder{ResponseWriter: w}
		if err := f(rec, r, id); err != nil {
			fail(w, err)
			return
		}
		if !rec.wrote {
			w.WriteHeader(http.StatusNoContent)
		}
	}
}

type statusRecorder struct {
	http.ResponseWriter
	wrote bool
}

func (s *statusRecorder) WriteHeader(c int) { s.wrote = true; s.ResponseWriter.WriteHeader(c) }
func (s *statusRecorder) Write(b []byte) (int, error) {
	s.wrote = true
	return s.ResponseWriter.Write(b)
}

func (a *API) createProject(w http.ResponseWriter, r *http.Request) {
	var in struct{ Name string }
	if err := decode(r, &in); err != nil {
		fail(w, err)
		return
	}
	if tooLong(maxName, in.Name) {
		fail(w, errTooLong)
		return
	}
	p, err := a.st.CreateProject(in.Name)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, p)
}

func (a *API) createEpic(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	var in struct {
		Title    string
		Priority int
	}
	if err == nil {
		err = decode(r, &in)
	}
	if err != nil {
		fail(w, err)
		return
	}
	if tooLong(maxName, in.Title) {
		fail(w, errTooLong)
		return
	}
	e, err := a.st.CreateEpic(id, in.Title, in.Priority)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, e)
}

func (a *API) listRequirements(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	epic, _ := strconv.Atoi(r.URL.Query().Get("epic"))
	out, err := a.st.ListRequirements(id, epic, tracker.ReqStatus(r.URL.Query().Get("status")))
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, out)
}

func (a *API) createRequirement(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	var in tracker.Requirement
	if err == nil {
		err = decode(r, &in)
	}
	if err != nil {
		fail(w, err)
		return
	}
	in.EpicID = id
	if err := checkRequirement(in); err != nil {
		fail(w, err)
		return
	}
	req, err := a.st.CreateRequirement(in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, req)
}

func (a *API) updateRequirement(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	var in tracker.Requirement
	if err == nil {
		err = decode(r, &in)
	}
	if err != nil {
		fail(w, err)
		return
	}
	if err := checkRequirement(in); err != nil {
		fail(w, err)
		return
	}
	req, err := a.st.UpdateRequirement(id, in)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, req)
}

func (a *API) getRequirement(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	v, err := a.st.GetRequirement(id)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, v)
}

func (a *API) createTest(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	var in struct {
		Title string
		Steps []tracker.Step
	}
	if err == nil {
		err = decode(r, &in)
	}
	if err != nil {
		fail(w, err)
		return
	}
	if err := checkTest(in.Title, in.Steps); err != nil {
		fail(w, err)
		return
	}
	t, err := a.st.CreateTest(id, in.Title, in.Steps)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, t)
}

func (a *API) copyTest(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	t, err := a.st.CopyTest(id)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, t)
}

func (a *API) setResult(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	var n int
	var in struct{ Result tracker.Result }
	if err == nil {
		n, err = pathInt(r, "n")
	}
	if err == nil {
		err = decode(r, &in)
	}
	if err != nil {
		fail(w, err)
		return
	}
	t, err := a.st.SetStepResult(id, n, in.Result)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, t)
}

func (a *API) history(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	h, err := a.st.History(id)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, h)
}

func (a *API) createSprint(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	var in struct{ Name string }
	if err == nil {
		err = decode(r, &in)
	}
	if err != nil {
		fail(w, err)
		return
	}
	if tooLong(maxName, in.Name) {
		fail(w, errTooLong)
		return
	}
	sp, err := a.st.CreateSprint(id, in.Name)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, sp)
}

func (a *API) sprintState(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	var in struct{ State string }
	if err == nil {
		err = decode(r, &in)
	}
	if err == nil {
		err = a.st.SetSprintState(id, in.State)
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) sprintAdd(w http.ResponseWriter, r *http.Request) {
	a.sprintMember(w, r, a.st.AddToSprint)
}
func (a *API) sprintRemove(w http.ResponseWriter, r *http.Request) {
	a.sprintMember(w, r, a.st.RemoveFromSprint)
}

func (a *API) sprintMember(w http.ResponseWriter, r *http.Request, f func(int, int) error) {
	id, err := pathInt(r, "id")
	var rid int
	if err == nil {
		rid, err = pathInt(r, "rid")
	}
	if err == nil {
		err = f(id, rid)
	}
	if err != nil {
		fail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (a *API) board(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	b, err := a.st.SprintBoard(id)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, b)
}

func (a *API) index(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; script-src 'self' 'unsafe-inline'; frame-ancestors 'none'")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	_, _ = w.Write(indexHTML)
}

func (a *API) renameProject(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	var in struct{ Name string }
	if err == nil {
		err = decode(r, &in)
	}
	if err != nil {
		fail(w, err)
		return
	}
	if tooLong(maxName, in.Name) {
		fail(w, errTooLong)
		return
	}
	p, err := a.st.RenameProject(id, in.Name)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, p)
}

func (a *API) updateEpic(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	var in struct {
		Title    string
		Priority int
	}
	if err == nil {
		err = decode(r, &in)
	}
	if err != nil {
		fail(w, err)
		return
	}
	if tooLong(maxName, in.Title) {
		fail(w, errTooLong)
		return
	}
	e, err := a.st.UpdateEpic(id, in.Title, in.Priority)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, e)
}

func (a *API) updateTest(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	var in struct {
		Title string
		Steps []tracker.Step
	}
	if err == nil {
		err = decode(r, &in)
	}
	if err != nil {
		fail(w, err)
		return
	}
	if err := checkTest(in.Title, in.Steps); err != nil {
		fail(w, err)
		return
	}
	t, err := a.st.UpdateTest(id, in.Title, in.Steps)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, t)
}

// uploadEvidence accepts one multipart file field named "file". The size cap is
// enforced while reading, and the type is checked from the file bytes.
func (a *API) uploadEvidence(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	var n int
	if err == nil {
		n, err = pathInt(r, "n")
	}
	if err != nil {
		fail(w, err)
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, tracker.MaxEvidenceBytes+(64<<10))
	if err := r.ParseMultipartForm(tracker.MaxEvidenceBytes + (64 << 10)); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			write(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "file is larger than the 2 MiB limit"})
			return
		}
		fail(w, tracker.ErrInvalid)
		return
	}
	f, hdr, err := r.FormFile("file")
	if err != nil {
		fail(w, tracker.ErrInvalid)
		return
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, tracker.MaxEvidenceBytes+1))
	if err != nil {
		fail(w, tracker.ErrInvalid)
		return
	}
	if len(data) > tracker.MaxEvidenceBytes {
		write(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "file is larger than the 2 MiB limit"})
		return
	}
	ev, err := a.st.AddEvidence(id, n, hdr.Filename, data)
	if errors.Is(err, tracker.ErrInvalid) {
		write(w, http.StatusBadRequest, map[string]string{"error": "file rejected: use png, jpg, gif, pdf or txt up to 2 MiB, a valid step, and at most 20 files per test"})
		return
	}
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 201, ev)
}

func (a *API) listEvidence(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	out, err := a.st.ListEvidence(id)
	if err != nil {
		fail(w, err)
		return
	}
	write(w, 200, out)
}

// downloadEvidence always sends the file as an attachment with a locked-down
// policy, so an uploaded file can never run as a page in our origin.
func (a *API) downloadEvidence(w http.ResponseWriter, r *http.Request) {
	id, err := pathInt(r, "id")
	if err != nil {
		fail(w, err)
		return
	}
	ev, data, err := a.st.GetEvidence(id)
	if err != nil {
		fail(w, err)
		return
	}
	w.Header().Set("Content-Type", ev.ContentType)
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": ev.Name}))
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; sandbox")
	w.Header().Set("Content-Length", strconv.Itoa(len(data)))
	_, _ = w.Write(data)
}
