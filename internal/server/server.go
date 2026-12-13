// Package server exposes the tracker over a small JSON API plus a landing page.
package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/BHNLY/ceng413-sqs-group13/internal/tracker"
)

type API struct{ st tracker.Repository }

// New builds the HTTP handler. Health probes are registered first (no auth).
func New(st tracker.Repository) http.Handler {
	a := &API{st: st}
	m := http.NewServeMux()
	m.HandleFunc("GET /healthz", ok)
	m.HandleFunc("GET /readyz", ok)
	m.HandleFunc("GET /{$}", a.index)

	m.HandleFunc("GET /api/projects", a.list(func(*http.Request) (any, error) { return st.ListProjects() }))
	m.HandleFunc("POST /api/projects", a.createProject)
	m.HandleFunc("POST /api/projects/{id}/archive", a.byID(func(w http.ResponseWriter, r *http.Request, id int) error { return st.ArchiveProject(id) }))
	m.HandleFunc("GET /api/projects/{id}/epics", a.listByID(func(id int) (any, error) { return st.ListEpics(id) }))
	m.HandleFunc("POST /api/projects/{id}/epics", a.createEpic)
	m.HandleFunc("GET /api/projects/{id}/requirements", a.listRequirements)
	m.HandleFunc("POST /api/epics/{id}/requirements", a.createRequirement)
	m.HandleFunc("PUT /api/requirements/{id}", a.updateRequirement)
	m.HandleFunc("GET /api/requirements/{id}", a.getRequirement)
	m.HandleFunc("POST /api/requirements/{id}/tests", a.createTest)
	m.HandleFunc("POST /api/tests/{id}/copy", a.copyTest)
	m.HandleFunc("PUT /api/tests/{id}/steps/{n}", a.setResult)
	m.HandleFunc("GET /api/tests/{id}/history", a.history)
	m.HandleFunc("GET /api/projects/{id}/sprints", a.listByID(func(id int) (any, error) { return st.ListSprints(id) }))
	m.HandleFunc("POST /api/projects/{id}/sprints", a.createSprint)
	m.HandleFunc("PUT /api/sprints/{id}/state", a.sprintState)
	m.HandleFunc("PUT /api/sprints/{id}/requirements/{rid}", a.sprintAdd)
	m.HandleFunc("DELETE /api/sprints/{id}/requirements/{rid}", a.sprintRemove)
	m.HandleFunc("GET /api/sprints/{id}/board", a.board)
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
	_, _ = w.Write([]byte(`<!doctype html><html lang="en"><meta charset="utf-8"><title>CENG413 SQS Group 13</title>
<body style="font-family:system-ui;max-width:42rem;margin:3rem auto">
<h1>Requirements, sprints and tests tracker</h1>
<p>CENG413 term project, Group 13. The JSON API lives under <code>/api</code>.</p>
<p><a href="/api/projects">Projects</a> · <a href="/healthz">Health</a></p>
</body></html>`))
}
