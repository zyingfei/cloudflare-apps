package app

type IngestRequest struct {
	GitURL string `json:"git_url"`
	GitRef string `json:"git_ref"`
}

type DetectedDep struct {
	DepName           string   `json:"dep_name"`
	Ecosystem         string   `json:"ecosystem"`
	DepKind           string   `json:"dep_kind"`
	DeclaredRange     string   `json:"declared_range"`
	ManifestPath      string   `json:"manifest_path"`
	AvailableVersions []string `json:"available_versions"`
}

type IngestResponse struct {
	RepoID       int64         `json:"repo_id"`
	SnapshotID   int64         `json:"snapshot_id"`
	Owner        string        `json:"owner"`
	Name         string        `json:"name"`
	CommitSHA    string        `json:"commit_sha"`
	FilesParsed  int           `json:"files_parsed"`
	SymbolsCount int           `json:"symbols_count"`
	DepsDetected []DetectedDep `json:"deps_detected"`
}

type ImpactRow struct {
	File       string `json:"file"`
	Line       int    `json:"line"`
	Symbol     string `json:"symbol"`
	ChangeType string `json:"change_type"`
	Detail     string `json:"detail"`
	GitHubURL  string `json:"github_url"`
}

type ImpactGroup struct {
	ChangeType string      `json:"change_type"`
	Rows       []ImpactRow `json:"rows"`
}

type ImpactSummary struct {
	FilesAffected  int    `json:"files_affected"`
	SymbolsTouched int    `json:"symbols_touched"`
	EffortEstimate string `json:"effort_estimate"`
}

type ImpactResponse struct {
	RepoSnapshotID int64         `json:"repo_snapshot_id"`
	Repo           string        `json:"repo"`
	Dep            string        `json:"dep"`
	Ecosystem      string        `json:"ecosystem"`
	CurrentVersion string        `json:"current_version"`
	TargetVersion  string        `json:"target_version"`
	Summary        ImpactSummary `json:"summary"`
	Groups         []ImpactGroup `json:"groups"`
}

type ReleaseNoteHit struct {
	Version   string  `json:"version"`
	SourceURL string  `json:"source_url"`
	Snippet   string  `json:"snippet"`
	Score     float64 `json:"score"`
}

type SearchResponse struct {
	Dep   string           `json:"dep"`
	Query string           `json:"query"`
	Hits  []ReleaseNoteHit `json:"hits"`
}

type SessionResponse struct {
	Authenticated bool   `json:"authenticated"`
	AuthType      string `json:"auth_type"`
	Email         string `json:"email"`
	Subject       string `json:"subject"`
	Required      bool   `json:"required"`
}
