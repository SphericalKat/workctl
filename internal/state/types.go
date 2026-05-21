package state

type Role string

const (
	RoleCoordinator Role = "coordinator"
	RolePlanner     Role = "planner"
	RoleWorker      Role = "worker"
	RoleReviewer    Role = "reviewer"
	RoleScout       Role = "scout"
)

type WorkKind string

const (
	WorkResearch       WorkKind = "research"
	WorkSpec           WorkKind = "spec"
	WorkImplementation WorkKind = "implementation"
	WorkIntegration    WorkKind = "integration"
	WorkConformance    WorkKind = "conformance"
	WorkReview         WorkKind = "review"
	WorkScout          WorkKind = "scout"
	WorkCleanup        WorkKind = "cleanup"
)

type WorkStatus string

const (
	WorkPending           WorkStatus = "pending"
	WorkReady             WorkStatus = "ready"
	WorkClaimed           WorkStatus = "claimed"
	WorkPlanning          WorkStatus = "planning"
	WorkBlockedOnQuestion WorkStatus = "blocked_on_question"
	WorkBlockedOnApproval WorkStatus = "blocked_on_approval"
	WorkImplementing      WorkStatus = "implementing"
	WorkVerifying         WorkStatus = "verifying"
	WorkNeedsReview       WorkStatus = "needs_review"
	WorkDone              WorkStatus = "done"
	WorkFailed            WorkStatus = "failed"
	WorkAbandoned         WorkStatus = "abandoned"
)

type State struct {
	SchemaVersion string      `json:"schema_version"`
	Project       string      `json:"project"`
	InitializedAt string      `json:"initialized_at"`
	Config        StateConfig `json:"config"`
	Intake        Intake      `json:"intake"`
	Approvals     []Approval  `json:"approvals"`
	Questions     []Question  `json:"questions"`
	Decisions     []Decision  `json:"decisions"`
	Contracts     []Contract  `json:"contracts"`
	Work          []WorkItem  `json:"work"`
	Gates         []GateRun   `json:"gates"`
}

type StateConfig struct {
	TrackWorkctlDir bool `json:"track_workctl_dir"`
}

type Intake struct {
	ID          string   `json:"id"`
	Seed        string   `json:"seed"`
	Status      string   `json:"status"`
	Decisions   []string `json:"decisions"`
	ScopePath   string   `json:"scope_path"`
	PlanPath    string   `json:"plan_path"`
	StartedAt   string   `json:"started_at"`
	CompletedAt string   `json:"completed_at"`
}

type WorkItem struct {
	ID              string     `json:"id"`
	Kind            WorkKind   `json:"kind"`
	Title           string     `json:"title"`
	Status          WorkStatus `json:"status"`
	Role            Role       `json:"role"`
	DependsOn       []string   `json:"depends_on"`
	BlockedBy       []string   `json:"blocked_by"`
	ContextFiles    []string   `json:"context_files"`
	TargetFiles     []string   `json:"target_files"`
	TestFiles       []string   `json:"test_files"`
	AllowedWriteSet []string   `json:"allowed_write_set"`
	Gates           []string   `json:"gates"`
	Consumes        []string   `json:"consumes"`
	Publishes       []string   `json:"publishes"`
	Evidence        []Evidence `json:"evidence"`
	ClaimedBy       string     `json:"claimed_by"`
	ClaimedAt       string     `json:"claimed_at"`
	ClaimTTLSeconds int        `json:"claim_ttl_seconds"`
	CreatedAt       string     `json:"created_at"`
	UpdatedAt       string     `json:"updated_at"`
}

type Approval struct {
	ID       string   `json:"id"`
	Type     string   `json:"type"`
	Status   string   `json:"status"`
	Title    string   `json:"title"`
	Summary  string   `json:"summary"`
	Artifact string   `json:"artifact"`
	Options  []string `json:"options"`
	Answer   string   `json:"answer"`
}

type Question struct {
	ID             string   `json:"id"`
	WorkID         string   `json:"work_id"`
	Kind           string   `json:"kind"`
	Status         string   `json:"status"`
	Prompt         string   `json:"prompt"`
	Recommendation string   `json:"recommendation"`
	Options        []string `json:"options"`
	Answer         string   `json:"answer"`
}

type Decision struct {
	ID         string `json:"id"`
	QuestionID string `json:"question_id"`
	Summary    string `json:"summary"`
	RecordedAt string `json:"recorded_at"`
}

type Contract struct {
	ID           string   `json:"id"`
	Provider     string   `json:"provider"`
	Consumers    []string `json:"consumers"`
	Summary      string   `json:"summary"`
	Invariants   []string `json:"invariants"`
	Examples     []string `json:"examples"`
	Verification string   `json:"verification"`
	OpenRisks    []string `json:"open_risks"`
}

type Evidence struct {
	Type      string `json:"type"`
	Path      string `json:"path"`
	Summary   string `json:"summary"`
	CreatedAt string `json:"created_at"`
}

type GateRun struct {
	ID         string `json:"id"`
	WorkID     string `json:"work_id"`
	Command    string `json:"command"`
	Dir        string `json:"dir"`
	StartedAt  string `json:"started_at"`
	FinishedAt string `json:"finished_at"`
	ExitCode   int    `json:"exit_code"`
	OutputPath string `json:"output_path"`
	Status     string `json:"status"`
}
