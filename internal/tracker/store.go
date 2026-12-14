package tracker

import (
	"errors"
	"sort"
	"sync"
	"time"
)

var (
	ErrNotFound = errors.New("not found")
	ErrInvalid  = errors.New("invalid input")
)

type Project struct {
	ID       int    `json:"id"`
	Name     string `json:"name"`
	Archived bool   `json:"archived"`
}

type Epic struct {
	ID        int    `json:"id"`
	ProjectID int    `json:"project_id"`
	Title     string `json:"title"`
	Priority  int    `json:"priority"` // 1 = highest
}

type Requirement struct {
	ID                 int    `json:"id"`
	ProjectID          int    `json:"project_id"`
	EpicID             int    `json:"epic_id"`
	Title              string `json:"title"`
	Description        string `json:"description"`
	AcceptanceCriteria string `json:"acceptance_criteria"`
	Priority           int    `json:"priority"`
}

type Step struct {
	Action   string `json:"action"`
	Expected string `json:"expected"`
	Result   Result `json:"result"`
}

type TestCase struct {
	ID            int    `json:"id"`
	RequirementID int    `json:"requirement_id"`
	Title         string `json:"title"`
	Steps         []Step `json:"steps"`
}

type HistoryEntry struct {
	At     time.Time `json:"at"`
	Step   int       `json:"step"`
	Result Result    `json:"result"`
}

type Sprint struct {
	ID             int    `json:"id"`
	ProjectID      int    `json:"project_id"`
	Name           string `json:"name"`
	State          string `json:"state"` // planned | active | closed
	RequirementIDs []int  `json:"requirement_ids"`
}

// Store is an in-memory implementation. It is safe for concurrent use.
// TODO: back it with the VibeHub Postgres database (DATABASE_URL) so the app stays stateless.
type Store struct {
	mu      sync.Mutex
	seq     int
	project map[int]*Project
	epic    map[int]*Epic
	req     map[int]*Requirement
	test    map[int]*TestCase
	sprint  map[int]*Sprint
	history map[int][]HistoryEntry
	evid    map[int]*evidenceRec
}

type evidenceRec struct {
	Evidence
	data []byte
}

func NewStore() *Store {
	return &Store{
		project: map[int]*Project{}, epic: map[int]*Epic{}, req: map[int]*Requirement{},
		test: map[int]*TestCase{}, sprint: map[int]*Sprint{}, history: map[int][]HistoryEntry{}, evid: map[int]*evidenceRec{},
	}
}

func (s *Store) next() int { s.seq++; return s.seq }

func (s *Store) CreateProject(name string) (Project, error) {
	if name == "" {
		return Project{}, ErrInvalid
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	p := &Project{ID: s.next(), Name: name}
	s.project[p.ID] = p
	return *p, nil
}

func (s *Store) ListProjects() ([]Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Project{}
	for _, p := range s.project {
		out = append(out, *p)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *Store) ArchiveProject(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.project[id]
	if !ok {
		return ErrNotFound
	}
	p.Archived = true
	return nil
}

func (s *Store) CreateEpic(projectID int, title string, priority int) (Epic, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.project[projectID]; !ok {
		return Epic{}, ErrNotFound
	}
	if title == "" || priority < 1 {
		return Epic{}, ErrInvalid
	}
	e := &Epic{ID: s.next(), ProjectID: projectID, Title: title, Priority: priority}
	s.epic[e.ID] = e
	return *e, nil
}

func (s *Store) ListEpics(projectID int) ([]Epic, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Epic{}
	for _, e := range s.epic {
		if e.ProjectID == projectID {
			out = append(out, *e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Priority < out[j].Priority || (out[i].Priority == out[j].Priority && out[i].ID < out[j].ID)
	})
	return out, nil
}

func (s *Store) CreateRequirement(r Requirement) (Requirement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.epic[r.EpicID]
	if !ok {
		return Requirement{}, ErrNotFound
	}
	if r.Title == "" {
		return Requirement{}, ErrInvalid
	}
	r.ID, r.ProjectID = s.next(), e.ProjectID
	s.req[r.ID] = &r
	return r, nil
}

func (s *Store) UpdateRequirement(id int, r Requirement) (Requirement, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.req[id]
	if !ok {
		return Requirement{}, ErrNotFound
	}
	if r.Title == "" {
		return Requirement{}, ErrInvalid
	}
	cur.Title, cur.Description, cur.AcceptanceCriteria, cur.Priority = r.Title, r.Description, r.AcceptanceCriteria, r.Priority
	return *cur, nil
}

// RequirementView is a requirement with its tests and derived status.
type RequirementView struct {
	Requirement
	Status ReqStatus  `json:"status"`
	Tests  []TestView `json:"tests"`
}

type TestView struct {
	TestCase
	Status TestStatus `json:"status"`
}

func (s *Store) testViewLocked(t *TestCase) TestView {
	res := make([]Result, len(t.Steps))
	for i, st := range t.Steps {
		res[i] = st.Result
	}
	cp := *t
	cp.Steps = append([]Step(nil), t.Steps...)
	return TestView{TestCase: cp, Status: DeriveTestStatus(res)}
}

func (s *Store) reqViewLocked(r *Requirement) RequirementView {
	v := RequirementView{Requirement: *r, Tests: []TestView{}}
	statuses := []TestStatus{}
	ids := []int{}
	for id, t := range s.test {
		if t.RequirementID == r.ID {
			ids = append(ids, id)
		}
	}
	sort.Ints(ids)
	for _, id := range ids {
		tv := s.testViewLocked(s.test[id])
		v.Tests = append(v.Tests, tv)
		statuses = append(statuses, tv.Status)
	}
	v.Status = DeriveReqStatus(statuses)
	return v
}

// ListRequirements filters by epic (0 = any) and derived status ("" = any).
func (s *Store) ListRequirements(projectID, epicID int, status ReqStatus) ([]RequirementView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []RequirementView{}
	for _, r := range s.req {
		if r.ProjectID != projectID || (epicID != 0 && r.EpicID != epicID) {
			continue
		}
		v := s.reqViewLocked(r)
		if status == "" || v.Status == status {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *Store) GetRequirement(id int) (RequirementView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, ok := s.req[id]
	if !ok {
		return RequirementView{}, ErrNotFound
	}
	return s.reqViewLocked(r), nil
}

func (s *Store) CreateTest(reqID int, title string, steps []Step) (TestView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.req[reqID]; !ok {
		return TestView{}, ErrNotFound
	}
	if title == "" || len(steps) == 0 {
		return TestView{}, ErrInvalid
	}
	for i := range steps {
		steps[i].Result = NotRun
	}
	t := &TestCase{ID: s.next(), RequirementID: reqID, Title: title, Steps: steps}
	s.test[t.ID] = t
	return s.testViewLocked(t), nil
}

// CopyTest duplicates a test case with all results cleared.
func (s *Store) CopyTest(id int) (TestView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	src, ok := s.test[id]
	if !ok {
		return TestView{}, ErrNotFound
	}
	steps := append([]Step(nil), src.Steps...)
	for i := range steps {
		steps[i].Result = NotRun
	}
	t := &TestCase{ID: s.next(), RequirementID: src.RequirementID, Title: src.Title + " (copy)", Steps: steps}
	s.test[t.ID] = t
	return s.testViewLocked(t), nil
}

// SetStepResult records a result for one step (0-based) and appends history.
func (s *Store) SetStepResult(testID, step int, r Result) (TestView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.test[testID]
	if !ok {
		return TestView{}, ErrNotFound
	}
	if step < 0 || step >= len(t.Steps) || (r != Passed && r != Failed && r != NotRun) {
		return TestView{}, ErrInvalid
	}
	t.Steps[step].Result = r
	s.history[testID] = append(s.history[testID], HistoryEntry{At: time.Now().UTC(), Step: step, Result: r})
	return s.testViewLocked(t), nil
}

func (s *Store) History(testID int) ([]HistoryEntry, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.test[testID]; !ok {
		return nil, ErrNotFound
	}
	return append([]HistoryEntry{}, s.history[testID]...), nil
}

func (s *Store) CreateSprint(projectID int, name string) (Sprint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.project[projectID]; !ok {
		return Sprint{}, ErrNotFound
	}
	if name == "" {
		return Sprint{}, ErrInvalid
	}
	sp := &Sprint{ID: s.next(), ProjectID: projectID, Name: name, State: "planned", RequirementIDs: []int{}}
	s.sprint[sp.ID] = sp
	return *sp, nil
}

func (s *Store) ListSprints(projectID int) ([]Sprint, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []Sprint{}
	for _, sp := range s.sprint {
		if sp.ProjectID == projectID {
			out = append(out, *sp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *Store) SetSprintState(id int, state string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sp, ok := s.sprint[id]
	if !ok {
		return ErrNotFound
	}
	if state != "planned" && state != "active" && state != "closed" {
		return ErrInvalid
	}
	sp.State = state
	return nil
}

func (s *Store) AddToSprint(sprintID, reqID int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sp, ok := s.sprint[sprintID]
	r, ok2 := s.req[reqID]
	if !ok || !ok2 {
		return ErrNotFound
	}
	if r.ProjectID != sp.ProjectID {
		return ErrInvalid
	}
	for _, id := range sp.RequirementIDs {
		if id == reqID {
			return nil
		}
	}
	sp.RequirementIDs = append(sp.RequirementIDs, reqID)
	return nil
}

func (s *Store) RemoveFromSprint(sprintID, reqID int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	sp, ok := s.sprint[sprintID]
	if !ok {
		return ErrNotFound
	}
	kept := sp.RequirementIDs[:0]
	for _, id := range sp.RequirementIDs {
		if id != reqID {
			kept = append(kept, id)
		}
	}
	sp.RequirementIDs = kept
	return nil
}

// Board is the live sprint view: its requirements with derived statuses and counts.
type Board struct {
	Sprint       Sprint            `json:"sprint"`
	Requirements []RequirementView `json:"requirements"`
	Counts       map[ReqStatus]int `json:"counts"`
}

func (s *Store) SprintBoard(id int) (Board, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sp, ok := s.sprint[id]
	if !ok {
		return Board{}, ErrNotFound
	}
	b := Board{Sprint: *sp, Requirements: []RequirementView{}, Counts: map[ReqStatus]int{ReqWaiting: 0, ReqVerified: 0, ReqFailed: 0}}
	for _, rid := range sp.RequirementIDs {
		if r, ok := s.req[rid]; ok {
			v := s.reqViewLocked(r)
			b.Requirements = append(b.Requirements, v)
			b.Counts[v.Status]++
		}
	}
	return b, nil
}

// Repository is the storage contract used by the HTTP layer.
// Store (memory) and PGStore (Postgres) implement it.
type Repository interface {
	CreateProject(name string) (Project, error)
	ListProjects() ([]Project, error)
	RenameProject(id int, name string) (Project, error)
	ArchiveProject(id int) error
	CreateEpic(projectID int, title string, priority int) (Epic, error)
	UpdateEpic(id int, title string, priority int) (Epic, error)
	ListEpics(projectID int) ([]Epic, error)
	CreateRequirement(r Requirement) (Requirement, error)
	UpdateRequirement(id int, r Requirement) (Requirement, error)
	ListRequirements(projectID, epicID int, status ReqStatus) ([]RequirementView, error)
	GetRequirement(id int) (RequirementView, error)
	CreateTest(reqID int, title string, steps []Step) (TestView, error)
	UpdateTest(id int, title string, steps []Step) (TestView, error)
	CopyTest(id int) (TestView, error)
	SetStepResult(testID, step int, r Result) (TestView, error)
	History(testID int) ([]HistoryEntry, error)
	AddEvidence(testID, step int, name string, data []byte) (Evidence, error)
	ListEvidence(testID int) ([]Evidence, error)
	GetEvidence(id int) (Evidence, []byte, error)
	DeleteEvidence(id int) error
	CreateSprint(projectID int, name string) (Sprint, error)
	ListSprints(projectID int) ([]Sprint, error)
	SetSprintState(id int, state string) error
	AddToSprint(sprintID, reqID int) error
	RemoveFromSprint(sprintID, reqID int) error
	DeleteRequirement(id int) error
	SprintBoard(id int) (Board, error)
}

var _ Repository = (*Store)(nil)

func (s *Store) RenameProject(id int, name string) (Project, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	p, ok := s.project[id]
	if !ok {
		return Project{}, ErrNotFound
	}
	if name == "" {
		return Project{}, ErrInvalid
	}
	p.Name = name
	return *p, nil
}

func (s *Store) UpdateEpic(id int, title string, priority int) (Epic, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.epic[id]
	if !ok {
		return Epic{}, ErrNotFound
	}
	if title == "" || priority < 1 {
		return Epic{}, ErrInvalid
	}
	e.Title, e.Priority = title, priority
	return *e, nil
}

// UpdateTest replaces the title and the ordered steps. Results are cleared
// because the old results no longer describe the new steps. History is kept.
func (s *Store) UpdateTest(id int, title string, steps []Step) (TestView, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.test[id]
	if !ok {
		return TestView{}, ErrNotFound
	}
	if title == "" || len(steps) == 0 {
		return TestView{}, ErrInvalid
	}
	fresh := make([]Step, len(steps))
	for i, st := range steps {
		fresh[i] = Step{Action: st.Action, Expected: st.Expected, Result: NotRun}
	}
	t.Title, t.Steps = title, fresh
	for id, e := range s.evid {
		if e.TestID == t.ID {
			delete(s.evid, id)
		}
	}
	return s.testViewLocked(t), nil
}

func (s *Store) AddEvidence(testID, step int, name string, data []byte) (Evidence, error) {
	safe, ctype, err := CheckEvidence(name, data)
	s.mu.Lock()
	defer s.mu.Unlock()
	t, ok := s.test[testID]
	if !ok {
		return Evidence{}, ErrNotFound
	}
	if err != nil || step < 0 || step >= len(t.Steps) {
		return Evidence{}, ErrInvalid
	}
	n := 0
	for _, e := range s.evid {
		if e.TestID == testID {
			n++
		}
	}
	if n >= MaxEvidencePerTest {
		return Evidence{}, ErrInvalid
	}
	rec := &evidenceRec{
		Evidence: Evidence{ID: s.next(), TestID: testID, Step: step, Name: safe, ContentType: ctype, Size: len(data), At: time.Now().UTC()},
		data:     append([]byte(nil), data...),
	}
	s.evid[rec.ID] = rec
	return rec.Evidence, nil
}

func (s *Store) ListEvidence(testID int) ([]Evidence, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.test[testID]; !ok {
		return nil, ErrNotFound
	}
	out := []Evidence{}
	for _, e := range s.evid {
		if e.TestID == testID {
			out = append(out, e.Evidence)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (s *Store) GetEvidence(id int) (Evidence, []byte, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	e, ok := s.evid[id]
	if !ok {
		return Evidence{}, nil, ErrNotFound
	}
	return e.Evidence, append([]byte(nil), e.data...), nil
}

func (s *Store) DeleteEvidence(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.evid[id]; !ok {
		return ErrNotFound
	}
	delete(s.evid, id)
	return nil
}

// DeleteRequirement removes a requirement together with its tests, results,
// evidence and sprint membership.
func (s *Store) DeleteRequirement(id int) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.req[id]; !ok {
		return ErrNotFound
	}
	for tid, t := range s.test {
		if t.RequirementID != id {
			continue
		}
		for eid, e := range s.evid {
			if e.TestID == tid {
				delete(s.evid, eid)
			}
		}
		delete(s.history, tid)
		delete(s.test, tid)
	}
	for _, sp := range s.sprint {
		kept := sp.RequirementIDs[:0]
		for _, rid := range sp.RequirementIDs {
			if rid != id {
				kept = append(kept, rid)
			}
		}
		sp.RequirementIDs = kept
	}
	delete(s.req, id)
	return nil
}
