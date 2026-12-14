package tracker

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" database/sql driver
)

const schema = `
CREATE TABLE IF NOT EXISTS projects (
  id SERIAL PRIMARY KEY, name TEXT NOT NULL, archived BOOLEAN NOT NULL DEFAULT FALSE);
CREATE TABLE IF NOT EXISTS epics (
  id SERIAL PRIMARY KEY, project_id INT NOT NULL REFERENCES projects(id),
  title TEXT NOT NULL, priority INT NOT NULL);
CREATE TABLE IF NOT EXISTS requirements (
  id SERIAL PRIMARY KEY, project_id INT NOT NULL REFERENCES projects(id),
  epic_id INT NOT NULL REFERENCES epics(id), title TEXT NOT NULL,
  description TEXT NOT NULL DEFAULT '', acceptance_criteria TEXT NOT NULL DEFAULT '',
  priority INT NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS tests (
  id SERIAL PRIMARY KEY, requirement_id INT NOT NULL REFERENCES requirements(id),
  title TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS steps (
  test_id INT NOT NULL REFERENCES tests(id), idx INT NOT NULL,
  action TEXT NOT NULL DEFAULT '', expected TEXT NOT NULL DEFAULT '',
  result TEXT NOT NULL DEFAULT '', PRIMARY KEY (test_id, idx));
CREATE TABLE IF NOT EXISTS sprints (
  id SERIAL PRIMARY KEY, project_id INT NOT NULL REFERENCES projects(id),
  name TEXT NOT NULL, state TEXT NOT NULL DEFAULT 'planned');
CREATE TABLE IF NOT EXISTS sprint_requirements (
  sprint_id INT NOT NULL REFERENCES sprints(id),
  requirement_id INT NOT NULL REFERENCES requirements(id),
  PRIMARY KEY (sprint_id, requirement_id));
CREATE TABLE IF NOT EXISTS history (
  id SERIAL PRIMARY KEY, test_id INT NOT NULL REFERENCES tests(id),
  step INT NOT NULL, result TEXT NOT NULL, at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE TABLE IF NOT EXISTS evidence (
  id SERIAL PRIMARY KEY, test_id INT NOT NULL REFERENCES tests(id) ON DELETE CASCADE,
  step INT NOT NULL, name TEXT NOT NULL, content_type TEXT NOT NULL, size INT NOT NULL,
  data BYTEA NOT NULL, at TIMESTAMPTZ NOT NULL DEFAULT now());
CREATE INDEX IF NOT EXISTS evidence_test_idx ON evidence(test_id);
`

// PGStore keeps all state in Postgres, so the app itself stays stateless.
type PGStore struct{ db *sql.DB }

// OpenPG connects to Postgres and creates the tables if they do not exist.
func OpenPG(ctx context.Context, dsn string) (*PGStore, error) {
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(10)
	db.SetConnMaxLifetime(30 * time.Minute)
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("ping: %w", err)
	}
	if _, err := db.ExecContext(ctx, schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("schema: %w", err)
	}
	return &PGStore{db: db}, nil
}

func (s *PGStore) Close() error { return s.db.Close() }

var _ Repository = (*PGStore)(nil)

func ctx() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 10*time.Second)
}

func exists(c context.Context, db *sql.DB, table string, id int) (bool, error) {
	var ok bool
	err := db.QueryRowContext(c, "SELECT EXISTS(SELECT 1 FROM "+table+" WHERE id=$1)", id).Scan(&ok)
	return ok, err
}

// needs returns ErrNotFound when the row is missing.
func (s *PGStore) needs(c context.Context, table string, id int) error {
	ok, err := exists(c, s.db, table, id)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) CreateProject(name string) (Project, error) {
	if name == "" {
		return Project{}, ErrInvalid
	}
	c, cancel := ctx()
	defer cancel()
	p := Project{Name: name}
	err := s.db.QueryRowContext(c, "INSERT INTO projects(name) VALUES($1) RETURNING id", name).Scan(&p.ID)
	return p, err
}

func (s *PGStore) ListProjects() ([]Project, error) {
	c, cancel := ctx()
	defer cancel()
	rows, err := s.db.QueryContext(c, "SELECT id, name, archived FROM projects ORDER BY id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		var p Project
		if err := rows.Scan(&p.ID, &p.Name, &p.Archived); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *PGStore) ArchiveProject(id int) error {
	c, cancel := ctx()
	defer cancel()
	res, err := s.db.ExecContext(c, "UPDATE projects SET archived=TRUE WHERE id=$1", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *PGStore) CreateEpic(projectID int, title string, priority int) (Epic, error) {
	c, cancel := ctx()
	defer cancel()
	if err := s.needs(c, "projects", projectID); err != nil {
		return Epic{}, err
	}
	if title == "" || priority < 1 {
		return Epic{}, ErrInvalid
	}
	e := Epic{ProjectID: projectID, Title: title, Priority: priority}
	err := s.db.QueryRowContext(c, "INSERT INTO epics(project_id,title,priority) VALUES($1,$2,$3) RETURNING id", projectID, title, priority).Scan(&e.ID)
	return e, err
}

func (s *PGStore) ListEpics(projectID int) ([]Epic, error) {
	c, cancel := ctx()
	defer cancel()
	rows, err := s.db.QueryContext(c, "SELECT id, project_id, title, priority FROM epics WHERE project_id=$1 ORDER BY priority, id", projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Epic{}
	for rows.Next() {
		var e Epic
		if err := rows.Scan(&e.ID, &e.ProjectID, &e.Title, &e.Priority); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateRequirement(r Requirement) (Requirement, error) {
	c, cancel := ctx()
	defer cancel()
	err := s.db.QueryRowContext(c, "SELECT project_id FROM epics WHERE id=$1", r.EpicID).Scan(&r.ProjectID)
	if errors.Is(err, sql.ErrNoRows) {
		return Requirement{}, ErrNotFound
	}
	if err != nil {
		return Requirement{}, err
	}
	if r.Title == "" {
		return Requirement{}, ErrInvalid
	}
	err = s.db.QueryRowContext(c, `INSERT INTO requirements(project_id,epic_id,title,description,acceptance_criteria,priority)
		VALUES($1,$2,$3,$4,$5,$6) RETURNING id`, r.ProjectID, r.EpicID, r.Title, r.Description, r.AcceptanceCriteria, r.Priority).Scan(&r.ID)
	return r, err
}

func (s *PGStore) UpdateRequirement(id int, r Requirement) (Requirement, error) {
	c, cancel := ctx()
	defer cancel()
	if r.Title == "" {
		return Requirement{}, ErrInvalid
	}
	res, err := s.db.ExecContext(c, `UPDATE requirements SET title=$2, description=$3, acceptance_criteria=$4, priority=$5 WHERE id=$1`,
		id, r.Title, r.Description, r.AcceptanceCriteria, r.Priority)
	if err != nil {
		return Requirement{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return Requirement{}, ErrNotFound
	}
	v, err := s.requirementViews(c, id, 0, 0)
	if err != nil || len(v) == 0 {
		return Requirement{}, err
	}
	return v[0].Requirement, nil
}

// requirementViews loads requirements matching the WHERE clause together with tests and derived statuses.
// Exactly one of id, projectID may be non-zero; epicID narrows a project listing. Zero means "no filter".
func (s *PGStore) requirementViews(c context.Context, id, projectID, epicID int) ([]RequirementView, error) {
	rows, err := s.db.QueryContext(c, `SELECT id, project_id, epic_id, title, description, acceptance_criteria, priority
		FROM requirements
		WHERE ($1 = 0 OR id = $1) AND ($2 = 0 OR project_id = $2) AND ($3 = 0 OR epic_id = $3)
		ORDER BY id`, id, projectID, epicID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	views := []RequirementView{}
	idx := map[int]int{}
	for rows.Next() {
		var v RequirementView
		if err := rows.Scan(&v.ID, &v.ProjectID, &v.EpicID, &v.Title, &v.Description, &v.AcceptanceCriteria, &v.Priority); err != nil {
			return nil, err
		}
		v.Tests = []TestView{}
		idx[v.ID] = len(views)
		views = append(views, v)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range views {
		tests, err := s.testsOf(c, 0, views[i].ID)
		if err != nil {
			return nil, err
		}
		views[i].Tests = tests
		st := make([]TestStatus, len(tests))
		for j, t := range tests {
			st[j] = t.Status
		}
		views[i].Status = DeriveReqStatus(st)
	}
	return views, nil
}

// Zero means "no filter on this column".
func (s *PGStore) testsOf(c context.Context, id, reqID int) ([]TestView, error) {
	rows, err := s.db.QueryContext(c, "SELECT id, requirement_id, title FROM tests WHERE ($1 = 0 OR id = $1) AND ($2 = 0 OR requirement_id = $2) ORDER BY id", id, reqID)
	if err != nil {
		return nil, err
	}
	var tests []TestView
	for rows.Next() {
		var t TestView
		if err := rows.Scan(&t.ID, &t.RequirementID, &t.Title); err != nil {
			_ = rows.Close()
			return nil, err
		}
		tests = append(tests, t)
	}
	_ = rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	out := make([]TestView, 0, len(tests))
	for _, t := range tests {
		srows, err := s.db.QueryContext(c, "SELECT action, expected, result FROM steps WHERE test_id=$1 ORDER BY idx", t.ID)
		if err != nil {
			return nil, err
		}
		t.Steps = []Step{}
		res := []Result{}
		for srows.Next() {
			var st Step
			var r string
			if err := srows.Scan(&st.Action, &st.Expected, &r); err != nil {
				_ = srows.Close()
				return nil, err
			}
			st.Result = Result(r)
			t.Steps = append(t.Steps, st)
			res = append(res, st.Result)
		}
		_ = srows.Close()
		if err := srows.Err(); err != nil {
			return nil, err
		}
		t.Status = DeriveTestStatus(res)
		out = append(out, t)
	}
	return out, nil
}

func (s *PGStore) ListRequirements(projectID, epicID int, status ReqStatus) ([]RequirementView, error) {
	c, cancel := ctx()
	defer cancel()
	all, err := s.requirementViews(c, 0, projectID, epicID)
	if err != nil || status == "" {
		return all, err
	}
	out := []RequirementView{}
	for _, v := range all {
		if v.Status == status {
			out = append(out, v)
		}
	}
	return out, nil
}

func (s *PGStore) GetRequirement(id int) (RequirementView, error) {
	c, cancel := ctx()
	defer cancel()
	v, err := s.requirementViews(c, id, 0, 0)
	if err != nil {
		return RequirementView{}, err
	}
	if len(v) == 0 {
		return RequirementView{}, ErrNotFound
	}
	return v[0], nil
}

func (s *PGStore) insertTest(c context.Context, reqID int, title string, steps []Step) (int, error) {
	tx, err := s.db.BeginTx(c, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	var id int
	if err := tx.QueryRowContext(c, "INSERT INTO tests(requirement_id,title) VALUES($1,$2) RETURNING id", reqID, title).Scan(&id); err != nil {
		return 0, err
	}
	for i, st := range steps {
		if _, err := tx.ExecContext(c, "INSERT INTO steps(test_id,idx,action,expected,result) VALUES($1,$2,$3,$4,'')", id, i, st.Action, st.Expected); err != nil {
			return 0, err
		}
	}
	return id, tx.Commit()
}

func (s *PGStore) oneTest(c context.Context, id int) (TestView, error) {
	t, err := s.testsOf(c, id, 0)
	if err != nil {
		return TestView{}, err
	}
	if len(t) == 0 {
		return TestView{}, ErrNotFound
	}
	return t[0], nil
}

func (s *PGStore) CreateTest(reqID int, title string, steps []Step) (TestView, error) {
	c, cancel := ctx()
	defer cancel()
	if err := s.needs(c, "requirements", reqID); err != nil {
		return TestView{}, err
	}
	if title == "" || len(steps) == 0 {
		return TestView{}, ErrInvalid
	}
	id, err := s.insertTest(c, reqID, title, steps)
	if err != nil {
		return TestView{}, err
	}
	return s.oneTest(c, id)
}

func (s *PGStore) CopyTest(id int) (TestView, error) {
	c, cancel := ctx()
	defer cancel()
	src, err := s.oneTest(c, id)
	if err != nil {
		return TestView{}, err
	}
	nid, err := s.insertTest(c, src.RequirementID, src.Title+" (copy)", src.Steps)
	if err != nil {
		return TestView{}, err
	}
	return s.oneTest(c, nid)
}

func (s *PGStore) SetStepResult(testID, step int, r Result) (TestView, error) {
	c, cancel := ctx()
	defer cancel()
	if err := s.needs(c, "tests", testID); err != nil {
		return TestView{}, err
	}
	if step < 0 || (r != Passed && r != Failed && r != NotRun) {
		return TestView{}, ErrInvalid
	}
	tx, err := s.db.BeginTx(c, nil)
	if err != nil {
		return TestView{}, err
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(c, "UPDATE steps SET result=$3 WHERE test_id=$1 AND idx=$2", testID, step, string(r))
	if err != nil {
		return TestView{}, err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return TestView{}, ErrInvalid
	}
	if _, err := tx.ExecContext(c, "INSERT INTO history(test_id,step,result) VALUES($1,$2,$3)", testID, step, string(r)); err != nil {
		return TestView{}, err
	}
	if err := tx.Commit(); err != nil {
		return TestView{}, err
	}
	return s.oneTest(c, testID)
}

func (s *PGStore) History(testID int) ([]HistoryEntry, error) {
	c, cancel := ctx()
	defer cancel()
	if err := s.needs(c, "tests", testID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(c, "SELECT at, step, result FROM history WHERE test_id=$1 ORDER BY id", testID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []HistoryEntry{}
	for rows.Next() {
		var h HistoryEntry
		var r string
		if err := rows.Scan(&h.At, &h.Step, &r); err != nil {
			return nil, err
		}
		h.Result = Result(r)
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *PGStore) CreateSprint(projectID int, name string) (Sprint, error) {
	c, cancel := ctx()
	defer cancel()
	if err := s.needs(c, "projects", projectID); err != nil {
		return Sprint{}, err
	}
	if name == "" {
		return Sprint{}, ErrInvalid
	}
	sp := Sprint{ProjectID: projectID, Name: name, State: "planned", RequirementIDs: []int{}}
	err := s.db.QueryRowContext(c, "INSERT INTO sprints(project_id,name) VALUES($1,$2) RETURNING id", projectID, name).Scan(&sp.ID)
	return sp, err
}

func (s *PGStore) sprintByID(c context.Context, id int) (Sprint, error) {
	sp := Sprint{RequirementIDs: []int{}}
	err := s.db.QueryRowContext(c, "SELECT id, project_id, name, state FROM sprints WHERE id=$1", id).Scan(&sp.ID, &sp.ProjectID, &sp.Name, &sp.State)
	if errors.Is(err, sql.ErrNoRows) {
		return sp, ErrNotFound
	}
	if err != nil {
		return sp, err
	}
	rows, err := s.db.QueryContext(c, "SELECT requirement_id FROM sprint_requirements WHERE sprint_id=$1 ORDER BY requirement_id", id)
	if err != nil {
		return sp, err
	}
	defer rows.Close()
	for rows.Next() {
		var rid int
		if err := rows.Scan(&rid); err != nil {
			return sp, err
		}
		sp.RequirementIDs = append(sp.RequirementIDs, rid)
	}
	return sp, rows.Err()
}

func (s *PGStore) ListSprints(projectID int) ([]Sprint, error) {
	c, cancel := ctx()
	defer cancel()
	rows, err := s.db.QueryContext(c, "SELECT id FROM sprints WHERE project_id=$1 ORDER BY id", projectID)
	if err != nil {
		return nil, err
	}
	var ids []int
	for rows.Next() {
		var id int
		if err := rows.Scan(&id); err != nil {
			_ = rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	_ = rows.Close()
	sort.Ints(ids)
	out := []Sprint{}
	for _, id := range ids {
		sp, err := s.sprintByID(c, id)
		if err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, nil
}

func (s *PGStore) SetSprintState(id int, state string) error {
	c, cancel := ctx()
	defer cancel()
	if err := s.needs(c, "sprints", id); err != nil {
		return err
	}
	if state != "planned" && state != "active" && state != "closed" {
		return ErrInvalid
	}
	_, err := s.db.ExecContext(c, "UPDATE sprints SET state=$2 WHERE id=$1", id, state)
	return err
}

func (s *PGStore) AddToSprint(sprintID, reqID int) error {
	c, cancel := ctx()
	defer cancel()
	sp, err := s.sprintByID(c, sprintID)
	if err != nil {
		return err
	}
	var proj int
	err = s.db.QueryRowContext(c, "SELECT project_id FROM requirements WHERE id=$1", reqID).Scan(&proj)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if proj != sp.ProjectID {
		return ErrInvalid
	}
	_, err = s.db.ExecContext(c, "INSERT INTO sprint_requirements(sprint_id,requirement_id) VALUES($1,$2) ON CONFLICT DO NOTHING", sprintID, reqID)
	return err
}

func (s *PGStore) RemoveFromSprint(sprintID, reqID int) error {
	c, cancel := ctx()
	defer cancel()
	if err := s.needs(c, "sprints", sprintID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(c, "DELETE FROM sprint_requirements WHERE sprint_id=$1 AND requirement_id=$2", sprintID, reqID)
	return err
}

func (s *PGStore) SprintBoard(id int) (Board, error) {
	c, cancel := ctx()
	defer cancel()
	sp, err := s.sprintByID(c, id)
	if err != nil {
		return Board{}, err
	}
	b := Board{Sprint: sp, Requirements: []RequirementView{}, Counts: map[ReqStatus]int{ReqWaiting: 0, ReqVerified: 0, ReqFailed: 0}}
	for _, rid := range sp.RequirementIDs {
		v, err := s.requirementViews(c, rid, 0, 0)
		if err != nil {
			return Board{}, err
		}
		if len(v) == 1 {
			b.Requirements = append(b.Requirements, v[0])
			b.Counts[v[0].Status]++
		}
	}
	return b, nil
}

func (s *PGStore) RenameProject(id int, name string) (Project, error) {
	if name == "" {
		return Project{}, ErrInvalid
	}
	c, cancel := ctx()
	defer cancel()
	p := Project{ID: id}
	err := s.db.QueryRowContext(c, "UPDATE projects SET name=$2 WHERE id=$1 RETURNING name, archived", id, name).Scan(&p.Name, &p.Archived)
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	return p, err
}

func (s *PGStore) UpdateEpic(id int, title string, priority int) (Epic, error) {
	if title == "" || priority < 1 {
		return Epic{}, ErrInvalid
	}
	c, cancel := ctx()
	defer cancel()
	e := Epic{ID: id}
	err := s.db.QueryRowContext(c, "UPDATE epics SET title=$2, priority=$3 WHERE id=$1 RETURNING project_id, title, priority", id, title, priority).Scan(&e.ProjectID, &e.Title, &e.Priority)
	if errors.Is(err, sql.ErrNoRows) {
		return Epic{}, ErrNotFound
	}
	return e, err
}

// UpdateTest replaces the title and ordered steps and clears results; history stays.
func (s *PGStore) UpdateTest(id int, title string, steps []Step) (TestView, error) {
	c, cancel := ctx()
	defer cancel()
	if err := s.needs(c, "tests", id); err != nil {
		return TestView{}, err
	}
	if title == "" || len(steps) == 0 {
		return TestView{}, ErrInvalid
	}
	tx, err := s.db.BeginTx(c, nil)
	if err != nil {
		return TestView{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(c, "UPDATE tests SET title=$2 WHERE id=$1", id, title); err != nil {
		return TestView{}, err
	}
	if _, err := tx.ExecContext(c, "DELETE FROM evidence WHERE test_id=$1", id); err != nil {
		return TestView{}, err
	}
	if _, err := tx.ExecContext(c, "DELETE FROM steps WHERE test_id=$1", id); err != nil {
		return TestView{}, err
	}
	for i, st := range steps {
		if _, err := tx.ExecContext(c, "INSERT INTO steps(test_id,idx,action,expected,result) VALUES($1,$2,$3,$4,'')", id, i, st.Action, st.Expected); err != nil {
			return TestView{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return TestView{}, err
	}
	return s.oneTest(c, id)
}

func (s *PGStore) AddEvidence(testID, step int, name string, data []byte) (Evidence, error) {
	safe, ctype, err := CheckEvidence(name, data)
	c, cancel := ctx()
	defer cancel()
	if nf := s.needs(c, "tests", testID); nf != nil {
		return Evidence{}, nf
	}
	if err != nil {
		return Evidence{}, ErrInvalid
	}
	var steps, have int
	if err := s.db.QueryRowContext(c, "SELECT (SELECT count(*) FROM steps WHERE test_id=$1), (SELECT count(*) FROM evidence WHERE test_id=$1)", testID).Scan(&steps, &have); err != nil {
		return Evidence{}, err
	}
	if step < 0 || step >= steps || have >= MaxEvidencePerTest {
		return Evidence{}, ErrInvalid
	}
	e := Evidence{TestID: testID, Step: step, Name: safe, ContentType: ctype, Size: len(data)}
	err = s.db.QueryRowContext(c,
		"INSERT INTO evidence(test_id,step,name,content_type,size,data) VALUES($1,$2,$3,$4,$5,$6) RETURNING id, at",
		testID, step, safe, ctype, len(data), data).Scan(&e.ID, &e.At)
	return e, err
}

func (s *PGStore) ListEvidence(testID int) ([]Evidence, error) {
	c, cancel := ctx()
	defer cancel()
	if err := s.needs(c, "tests", testID); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(c, "SELECT id, test_id, step, name, content_type, size, at FROM evidence WHERE test_id=$1 ORDER BY id", testID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Evidence{}
	for rows.Next() {
		var e Evidence
		if err := rows.Scan(&e.ID, &e.TestID, &e.Step, &e.Name, &e.ContentType, &e.Size, &e.At); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *PGStore) GetEvidence(id int) (Evidence, []byte, error) {
	c, cancel := ctx()
	defer cancel()
	var e Evidence
	var data []byte
	err := s.db.QueryRowContext(c, "SELECT id, test_id, step, name, content_type, size, at, data FROM evidence WHERE id=$1", id).
		Scan(&e.ID, &e.TestID, &e.Step, &e.Name, &e.ContentType, &e.Size, &e.At, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return Evidence{}, nil, ErrNotFound
	}
	return e, data, err
}

func (s *PGStore) DeleteEvidence(id int) error {
	c, cancel := ctx()
	defer cancel()
	res, err := s.db.ExecContext(c, "DELETE FROM evidence WHERE id=$1", id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// DeleteRequirement removes a requirement with its tests, steps, history,
// evidence and sprint membership in one transaction.
func (s *PGStore) DeleteRequirement(id int) error {
	c, cancel := ctx()
	defer cancel()
	if err := s.needs(c, "requirements", id); err != nil {
		return err
	}
	tx, err := s.db.BeginTx(c, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for _, q := range []string{
		"DELETE FROM evidence WHERE test_id IN (SELECT id FROM tests WHERE requirement_id=$1)",
		"DELETE FROM history WHERE test_id IN (SELECT id FROM tests WHERE requirement_id=$1)",
		"DELETE FROM steps WHERE test_id IN (SELECT id FROM tests WHERE requirement_id=$1)",
		"DELETE FROM tests WHERE requirement_id=$1",
		"DELETE FROM sprint_requirements WHERE requirement_id=$1",
		"DELETE FROM requirements WHERE id=$1",
	} {
		if _, err := tx.ExecContext(c, q, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}
