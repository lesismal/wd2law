// Package store reads and writes wd2law project data under .wd2law/.
package store

// SchemaVersion is the current data format version.
const SchemaVersion = 1

// Status values.
const (
	MsPlanned = "planned"
	MsActive  = "active"
	MsDone    = "done"
	MsDropped = "dropped"

	TaskTodo    = "todo"
	TaskDoing   = "doing"
	TaskReview  = "review"
	TaskDone    = "done"
	TaskBlocked = "blocked"
	TaskDropped = "dropped"

	SessOpen   = "open"
	SessPaused = "paused"
	SessClosed = "closed"

	DecProposed   = "proposed"
	DecAccepted   = "accepted"
	DecSuperseded = "superseded"
)

// Valid status sets per entity.
var (
	MsStatuses   = []string{MsPlanned, MsActive, MsDone, MsDropped}
	TaskStatuses = []string{TaskTodo, TaskDoing, TaskReview, TaskDone, TaskBlocked, TaskDropped}
	DecStatuses  = []string{DecProposed, DecAccepted, DecSuperseded}
)

// Member is a person or agent that takes part in the project.
type Member struct {
	ID   string `yaml:"id" json:"id"`
	Name string `yaml:"name" json:"name"`
	Kind string `yaml:"kind" json:"kind"` // human | agent
	Role string `yaml:"role,omitempty" json:"role,omitempty"`
}

// Project is .wd2law/project.yaml.
type Project struct {
	SchemaVersion int               `yaml:"schema_version" json:"schema_version"`
	Name          string            `yaml:"name" json:"name"`
	Type          string            `yaml:"type" json:"type"`
	Language      string            `yaml:"language" json:"language"`
	Description   string            `yaml:"description,omitempty" json:"description,omitempty"`
	Stack         []string          `yaml:"stack,omitempty" json:"stack,omitempty"`
	Agents        []string          `yaml:"agents,omitempty" json:"agents,omitempty"`
	Conventions   map[string]string `yaml:"conventions,omitempty" json:"conventions,omitempty"`
	Brand         map[string]string `yaml:"brand,omitempty" json:"brand,omitempty"`
	// Modules maps a module name to path globs ("internal/api/**"); unmatched files use their folder.
	Modules map[string][]string `yaml:"modules,omitempty" json:"modules,omitempty"`
	// Pricing maps a model-name prefix to USD per million tokens, for cost estimates.
	Pricing   map[string]Price `yaml:"pricing,omitempty" json:"pricing,omitempty"`
	Members   []Member         `yaml:"members" json:"members"`
	CreatedAt string           `yaml:"created_at" json:"created_at"`
	CreatedBy string           `yaml:"created_by" json:"created_by"`
}

// Price is USD per million tokens.
type Price struct {
	In         float64 `yaml:"in" json:"in"`
	Out        float64 `yaml:"out" json:"out"`
	CacheRead  float64 `yaml:"cache_read,omitempty" json:"cache_read,omitempty"`
	CacheWrite float64 `yaml:"cache_write,omitempty" json:"cache_write,omitempty"`
}

// Meta holds the fields every record carries: time, people, links.
type Meta struct {
	ID           string   `yaml:"id" json:"id"`
	Title        string   `yaml:"title" json:"title"`
	Status       string   `yaml:"status" json:"status"`
	Owner        string   `yaml:"owner,omitempty" json:"owner,omitempty"`
	Assignees    []string `yaml:"assignees,omitempty" json:"assignees,omitempty"`
	Reviewer     string   `yaml:"reviewer,omitempty" json:"reviewer,omitempty"`
	PlannedStart string   `yaml:"planned_start,omitempty" json:"planned_start,omitempty"`
	Due          string   `yaml:"due,omitempty" json:"due,omitempty"`
	StartedAt    string   `yaml:"started_at,omitempty" json:"started_at,omitempty"`
	FinishedAt   string   `yaml:"finished_at,omitempty" json:"finished_at,omitempty"`
	Estimate     string   `yaml:"estimate,omitempty" json:"estimate,omitempty"`
	Actual       string   `yaml:"actual,omitempty" json:"actual,omitempty"`
	Refs         []string `yaml:"refs,omitempty" json:"refs,omitempty"`
	CreatedAt    string   `yaml:"created_at" json:"created_at"`
	CreatedBy    string   `yaml:"created_by" json:"created_by"`
	UpdatedAt    string   `yaml:"updated_at" json:"updated_at"`
	UpdatedBy    string   `yaml:"updated_by" json:"updated_by"`
}

// Milestone is plans/<ID>/_milestone.md.
type Milestone struct {
	Meta  `yaml:",inline"`
	Order int    `yaml:"order" json:"order"`
	Body  string `yaml:"-" json:"-"`
}

// Task is plans/<MS>/<T>.md; its ID is "<MS>-<T>".
type Task struct {
	Meta      `yaml:",inline"`
	Milestone string   `yaml:"milestone" json:"milestone"`
	Deps      []string `yaml:"deps,omitempty" json:"deps,omitempty"`
	ActualMin int      `yaml:"actual_min,omitempty" json:"actual_min,omitempty"`
	Body      string   `yaml:"-" json:"-"`
}

// Session is sessions/{active,archive/YYYY-MM}/<ID>.md.
type Session struct {
	Meta     `yaml:",inline"`
	Intent   string   `yaml:"intent" json:"intent"`
	Tasks    []string `yaml:"tasks,omitempty" json:"tasks,omitempty"`
	Actor    string   `yaml:"actor" json:"actor"`
	Device   string   `yaml:"device" json:"device"`
	Branch   string   `yaml:"branch,omitempty" json:"branch,omitempty"`
	Last     string   `yaml:"last,omitempty" json:"last,omitempty"`
	Next     []string `yaml:"next,omitempty" json:"next,omitempty"`
	Blockers []string `yaml:"blockers,omitempty" json:"blockers,omitempty"`
	Body     string   `yaml:"-" json:"-"`
	Archived bool     `yaml:"-" json:"archived"`
}

// Decision is decisions/<ID>-<slug>.md (an ADR).
type Decision struct {
	Meta `yaml:",inline"`
	Body string `yaml:"-" json:"-"`
}

// Event is one line of events/YYYY-MM.jsonl.
type Event struct {
	TS     string `json:"ts"`
	By     string `json:"by"`
	Actor  string `json:"actor"`
	Device string `json:"device"`
	Branch string `json:"branch,omitempty"`
	Kind   string `json:"kind"`
	ID     string `json:"id,omitempty"`
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Note   string `json:"note,omitempty"`
}
