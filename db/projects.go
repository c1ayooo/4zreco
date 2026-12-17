package db

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"
)

// Project is a row in the projects table (schema §D0). A project is the
// attribution and isolation axis for tasks and conversations: tasks carry
// project_id, the task list filters by it, and deleting a project cascades to
// everything attached to it. project_scope is the operator-entered definition
// of what the project covers; it seeds a task's initial task_scope when the
// task is created under the project.
type Project struct {
	ID          int64          `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Status      string         `json:"status"` // active | archived
	TaskCount   int64          `json:"task_count"`
	ConvCount   int64          `json:"conversation_count"`
	Scope       []ProjectScope `json:"scope"`
	CreatedAt   time.Time      `json:"created_at"`
	UpdatedAt   time.Time      `json:"updated_at"`
}

// ProjectScope is one scope rule of a project. It mirrors company_scope and
// reuses ParseScopeInput, so both axes share the same guardrails (no bare TLD,
// bounded CIDR sizes).
type ProjectScope struct {
	ID        int64     `json:"id"`
	ProjectID int64     `json:"project_id"`
	Kind      string    `json:"kind"` // domain|ip|cidr|icp|keyword
	Domain    string    `json:"domain,omitempty"`
	Net       string    `json:"net,omitempty"`
	Value     string    `json:"value,omitempty"`
	Raw       string    `json:"raw"`
	Reason    string    `json:"reason,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

const (
	projectCols = `id, name, description, status, created_at, updated_at`

	// ProjectStatusActive 可以挂新任务；ProjectStatusArchived 只读保留。
	ProjectStatusActive   = "active"
	ProjectStatusArchived = "archived"
)

// ErrProjectNotFound is returned by mutating calls whose target project does
// not exist (reads return a zero Project instead).
var ErrProjectNotFound = errors.New("项目不存在")

// ProjectStore holds project + project_scope queries.
type ProjectStore struct{ db *DB }

// Projects returns the project store.
func (d *DB) Projects() *ProjectStore { return &ProjectStore{db: d} }

func scanProject(row interface{ Scan(...any) error }) (Project, error) {
	var p Project
	err := row.Scan(&p.ID, &p.Name, &p.Description, &p.Status, &p.CreatedAt, &p.UpdatedAt)
	if p.Scope == nil {
		p.Scope = []ProjectScope{}
	}
	return p, err
}

// CreateProject inserts a new active project.
func (s *ProjectStore) CreateProject(name, description string) (Project, error) {
	return scanProject(s.db.QueryRow(`
INSERT INTO projects(name, description) VALUES (NULLIF($1,''), $2)
RETURNING `+projectCols, name, description))
}

// UpdateProject replaces the editable fields of a project.
func (s *ProjectStore) UpdateProject(id int64, name, description, status string) (Project, error) {
	p, err := scanProject(s.db.QueryRow(`
UPDATE projects SET name=NULLIF($2,''), description=$3, status=$4
WHERE id=$1
RETURNING `+projectCols, id, name, description, status))
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, ErrProjectNotFound
	}
	return p, err
}

// DeleteProject removes a project row. Scope rows cascade; tasks and
// conversations still pointing at the project (archived cold tasks that the
// server layer leaves alone) are detached by the FK. Live tasks and
// conversations are deleted by the server layer before this runs — see
// Server.deleteProject.
func (s *ProjectStore) DeleteProject(id int64) error {
	res, err := s.db.Exec(`DELETE FROM projects WHERE id=$1`, id)
	if err != nil {
		return err
	}
	if n, err := res.RowsAffected(); err == nil && n == 0 {
		return ErrProjectNotFound
	}
	return nil
}

// queryIDList scans a single bigint id column (shared shape of the two project
// cascade lookups below).
func (s *ProjectStore) queryIDList(query string, args ...any) ([]int64, error) {
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

// ProjectLiveTaskIDs returns the ids of a project's live (non-archived,
// non-deleted) tasks, i.e. the ones the server layer deletes together with the
// project. Archived cold tasks are excluded: their archive packages must
// survive for restore.
func (s *ProjectStore) ProjectLiveTaskIDs(projectID int64) ([]int64, error) {
	return s.queryIDList(`SELECT id FROM tasks WHERE project_id=$1 AND deleted_at IS NULL ORDER BY id`, projectID)
}

// ProjectConversationIDs returns the ids of a project's conversations.
func (s *ProjectStore) ProjectConversationIDs(projectID int64) ([]int64, error) {
	return s.queryIDList(`SELECT id FROM conversations WHERE project_id=$1 ORDER BY id`, projectID)
}

// GetProject returns one project enriched with counts and scope (zero Project
// when absent).
func (s *ProjectStore) GetProject(id int64) (Project, error) {
	p, err := scanProject(s.db.QueryRow(`SELECT `+projectCols+` FROM projects WHERE id=$1`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Project{}, nil
	}
	if err != nil {
		return Project{}, err
	}
	if err := s.enrich(&p); err != nil {
		return Project{}, err
	}
	return p, nil
}

// ListProjects returns all projects, newest first, with counts and scope.
func (s *ProjectStore) ListProjects() ([]Project, error) {
	rows, err := s.db.Query(`SELECT ` + projectCols + ` FROM projects ORDER BY id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Project{}
	for rows.Next() {
		p, err := scanProject(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := s.enrichBatch(out); err != nil {
		return nil, err
	}
	return out, nil
}

// enrich fills counts and scope of one project.
func (s *ProjectStore) enrich(p *Project) error {
	if err := s.db.QueryRow(`SELECT count(*) FROM tasks WHERE project_id=$1 AND deleted_at IS NULL`, p.ID).Scan(&p.TaskCount); err != nil {
		return err
	}
	if err := s.db.QueryRow(`SELECT count(*) FROM conversations WHERE project_id=$1`, p.ID).Scan(&p.ConvCount); err != nil {
		return err
	}
	rules, err := s.ProjectScopeRules(p.ID)
	if err != nil {
		return err
	}
	p.Scope = rules
	return nil
}

// enrichBatch fills counts and scope for a whole listing in three aggregate
// queries instead of three per project (no N+1 on the listing endpoint).
// Per-project scope order (ORDER BY id) is preserved by ORDER BY project_id, id.
func (s *ProjectStore) enrichBatch(ps []Project) error {
	if len(ps) == 0 {
		return nil
	}
	taskCounts, err := s.countByProject(`SELECT project_id, count(*) FROM tasks
WHERE project_id IS NOT NULL AND deleted_at IS NULL GROUP BY project_id`)
	if err != nil {
		return err
	}
	convCounts, err := s.countByProject(`SELECT project_id, count(*) FROM conversations
WHERE project_id IS NOT NULL GROUP BY project_id`)
	if err != nil {
		return err
	}
	scopeByProject := map[int64][]ProjectScope{}
	if rows, err := s.db.Query(`SELECT id, project_id, kind, COALESCE(domain,''),
COALESCE(net::text,''), COALESCE(value,''), raw, COALESCE(reason,''), created_at
FROM project_scope ORDER BY project_id, id`); err == nil {
		for rows.Next() {
			var r ProjectScope
			if err := rows.Scan(&r.ID, &r.ProjectID, &r.Kind, &r.Domain, &r.Net, &r.Value, &r.Raw, &r.Reason, &r.CreatedAt); err == nil {
				scopeByProject[r.ProjectID] = append(scopeByProject[r.ProjectID], r)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return err
		}
	} else {
		return err
	}
	for i := range ps {
		ps[i].TaskCount = taskCounts[ps[i].ID]
		ps[i].ConvCount = convCounts[ps[i].ID]
		ps[i].Scope = scopeByProject[ps[i].ID]
		if ps[i].Scope == nil {
			ps[i].Scope = []ProjectScope{}
		}
	}
	return nil
}

// countByProject runs a "SELECT project_id, count(*) … GROUP BY project_id"
// aggregate into a map.
func (s *ProjectStore) countByProject(query string) (map[int64]int64, error) {
	rows, err := s.db.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	counts := map[int64]int64{}
	for rows.Next() {
		var id, n int64
		if err := rows.Scan(&id, &n); err != nil {
			return nil, err
		}
		counts[id] = n
	}
	return counts, rows.Err()
}

// AddProjectScope parses multi-line scope text and inserts the rules. Parsing
// reuses ParseScopeInput (same guardrails as the company scope: no bare TLD,
// bounded CIDR sizes); duplicates are reported as skipped, not errors. Lines
// that fail to parse are counted as invalid and never abort the valid ones.
func (s *ProjectStore) AddProjectScope(projectID int64, lines []string, reason string) (added, skipped, invalid int, errMsgs []string) {
	errMsgs = []string{}
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if utf8.RuneCountInString(line) > MaxCompanyScopeRawRunes {
			invalid++
			errMsgs = append(errMsgs, fmt.Sprintf("%s: 项目范围单条最多 %d 个字符", truncateRunes(line, 64), MaxCompanyScopeRawRunes))
			continue
		}
		parsed, err := ParseScopeInput(ScopeInput{Value: line})
		if err != nil {
			invalid++
			errMsgs = append(errMsgs, fmt.Sprintf("%s: %v", line, err))
			continue
		}
		if err := validateParsedScopeBounds([]ParsedScope{parsed}); err != nil {
			invalid++
			errMsgs = append(errMsgs, fmt.Sprintf("%s: %v", line, err))
			continue
		}
		inserted, err := s.insertScopeRule(projectID, parsed, reason)
		if err != nil {
			errMsgs = append(errMsgs, fmt.Sprintf("%s: %v", line, err))
			continue
		}
		if !inserted {
			skipped++
			continue
		}
		added++
	}
	return added, skipped, invalid, errMsgs
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	runes := []rune(s)
	return string(runes[:max]) + "…"
}

func (s *ProjectStore) insertScopeRule(projectID int64, rule ParsedScope, reason string) (inserted bool, err error) {
	var res sql.Result
	switch rule.Kind {
	case "domain":
		res, err = s.db.Exec(`
INSERT INTO project_scope(project_id, kind, domain, raw, reason)
VALUES ($1, 'domain', $2, $3, NULLIF($4,''))
ON CONFLICT ON CONSTRAINT uq_project_scope_domain DO NOTHING`,
			projectID, rule.Domain, rule.Raw, reason)
	case "ip", "cidr":
		res, err = s.db.Exec(`
INSERT INTO project_scope(project_id, kind, net, raw, reason)
VALUES ($1, $2, $3::cidr, $4, NULLIF($5,''))
ON CONFLICT ON CONSTRAINT uq_project_scope_net DO NOTHING`,
			projectID, rule.Kind, rule.Net, rule.Raw, reason)
	case "icp", "keyword":
		res, err = s.db.Exec(`
INSERT INTO project_scope(project_id, kind, value, raw, reason)
VALUES ($1, $2, $3, $4, NULLIF($5,''))
ON CONFLICT (project_id, kind, value) WHERE kind IN ('icp','keyword') DO NOTHING`,
			projectID, rule.Kind, rule.Value, rule.Raw, reason)
	default:
		return false, fmt.Errorf("unknown scope kind: %s", rule.Kind)
	}
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

// DeleteProjectScope removes one scope rule of a project.
func (s *ProjectStore) DeleteProjectScope(projectID, scopeID int64) error {
	_, err := s.db.Exec(`DELETE FROM project_scope WHERE id=$2 AND project_id=$1`, projectID, scopeID)
	return err
}

// ProjectScopeRules returns all scope rules of a project, oldest first.
func (s *ProjectStore) ProjectScopeRules(projectID int64) ([]ProjectScope, error) {
	rows, err := s.db.Query(`
SELECT id, project_id, kind, COALESCE(domain,''), COALESCE(net::text,''), COALESCE(value,''), raw, COALESCE(reason,''), created_at
FROM project_scope WHERE project_id=$1 ORDER BY id`, projectID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ProjectScope{}
	for rows.Next() {
		var r ProjectScope
		if err := rows.Scan(&r.ID, &r.ProjectID, &r.Kind, &r.Domain, &r.Net, &r.Value, &r.Raw, &r.Reason, &r.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// TaskProjectID resolves a task's project; 0 = not attached.
func (d *DB) TaskProjectID(taskID int64) (int64, error) {
	return d.projectIDOf(`SELECT project_id FROM tasks WHERE id=$1`, taskID)
}

// ConvProjectID resolves a conversation's project; 0 = not attached.
func (d *DB) ConvProjectID(convID int64) (int64, error) {
	return d.projectIDOf(`SELECT project_id FROM conversations WHERE id=$1`, convID)
}

func (d *DB) projectIDOf(query string, id int64) (int64, error) {
	var pid sql.NullInt64
	if err := d.QueryRow(query, id).Scan(&pid); err != nil {
		return 0, err
	}
	if !pid.Valid {
		return 0, nil
	}
	return pid.Int64, nil
}

// insertTaskProjectScopeTx seeds a task's initial task_scope from its project's
// scope rules: domain→root_domain, ip/cidr keep their kind. Rows are
// source='project' and state='approved' — the project scope is entered by the
// operator, so it belongs to the operator-authorized baseline
// (state='approved' AND source<>'auto') exactly like manually registered scope.
// icp/keyword are hint-only rules and are not seeded. Runs inside the
// CreateTaskWithOptions transaction.
func insertTaskProjectScopeTx(tx *sql.Tx, taskID, projectID int64) error {
	_, err := tx.Exec(`
INSERT INTO task_scope(task_id, kind, domain, net, source, state, reason)
SELECT $1,
       CASE ps.kind WHEN 'domain' THEN 'root_domain' ELSE ps.kind END,
       NULLIF(ps.domain, ''),
       ps.net,
       'project',
       $3,
       '任务创建时继承项目范围(project_scope #' || ps.id || ')'
FROM project_scope ps
WHERE ps.project_id = $2 AND ps.kind IN ('domain','ip','cidr')
ON CONFLICT DO NOTHING`, taskID, projectID, StateScopeApproved)
	return err
}
