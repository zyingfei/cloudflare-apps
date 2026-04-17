package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"sort"
	"strconv"
	"sync"
)

const toolVersion = "local-dev"

var semverPattern = regexp.MustCompile(`(\d+)\.(\d+)\.(\d+)`)

type Service struct {
	db          *sql.DB
	log         *slog.Logger
	githubToken string
	seedOnce    sync.Once
	seedErr     error
}

func New(db *sql.DB, logger *slog.Logger, githubToken string) *Service {
	if logger == nil {
		logger = slog.Default()
	}
	return &Service{db: db, log: logger, githubToken: githubToken}
}

func (s *Service) Ping(ctx context.Context) error {
	if s == nil || s.db == nil {
		return errors.New("database is not configured")
	}
	return s.db.PingContext(ctx)
}

func (s *Service) IngestRepo(ctx context.Context, gitURL, gitRef string) (IngestResponse, error) {
	owner, name, err := parseGitHubURL(gitURL)
	if err != nil {
		return IngestResponse{}, err
	}

	if err := s.ensureKnowledgeBase(ctx); err != nil {
		return IngestResponse{}, err
	}

	cloneDir, err := cloneRepo(ctx, gitURL, gitRef)
	if err != nil {
		return IngestResponse{}, err
	}
	defer func() { _ = removeAll(cloneDir) }()

	commitSHA, err := gitOutput(ctx, cloneDir, "rev-parse", "HEAD")
	if err != nil {
		return IngestResponse{}, err
	}

	files, deps, symbols, err := ingestWorkspace(cloneDir)
	if err != nil {
		return IngestResponse{}, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return IngestResponse{}, fmt.Errorf("begin ingest transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	repoID, err := upsertRepo(ctx, tx, owner, name)
	if err != nil {
		return IngestResponse{}, err
	}

	snapshotID, err := upsertSnapshot(ctx, tx, repoID, commitSHA)
	if err != nil {
		return IngestResponse{}, err
	}

	if err := insertRepoDeps(ctx, tx, snapshotID, deps); err != nil {
		return IngestResponse{}, err
	}

	if err := insertCodeSymbols(ctx, tx, snapshotID, symbols); err != nil {
		return IngestResponse{}, err
	}

	if err := tx.Commit(); err != nil {
		return IngestResponse{}, fmt.Errorf("commit ingest transaction: %w", err)
	}

	response := IngestResponse{
		RepoID:       repoID,
		SnapshotID:   snapshotID,
		Owner:        owner,
		Name:         name,
		CommitSHA:    commitSHA,
		FilesParsed:  files,
		SymbolsCount: len(symbols),
		DepsDetected: normalizeDetectedDeps(deps),
	}
	response.DepsDetected = s.enrichDetectedDeps(ctx, response.DepsDetected)
	return response, nil
}

func (s *Service) Impact(ctx context.Context, snapshotID int64, dep, from, to string) (ImpactResponse, error) {
	if err := s.ensureKnowledgeBase(ctx); err != nil {
		return ImpactResponse{}, err
	}
	if err := validateVersionProgression(from, to); err != nil {
		return ImpactResponse{}, err
	}

	repoRef, commitSHA, err := snapshotRepoRef(ctx, s.db, snapshotID)
	if err != nil {
		return ImpactResponse{}, err
	}

	ecosystem, err := repoDepEcosystem(ctx, s.db, snapshotID, dep)
	if err != nil {
		return ImpactResponse{}, err
	}

	rows, err := impactRows(ctx, s.db, snapshotID, ecosystem, dep, from, to, commitSHA, repoRef)
	if err != nil {
		return ImpactResponse{}, err
	}
	rows = dedupeImpactRows(rows)

	summary := ImpactSummary{
		FilesAffected:  uniqueFileCount(rows),
		SymbolsTouched: len(rows),
		EffortEstimate: estimateEffort(len(rows)),
	}

	grouped := groupImpactRows(rows)
	response := ImpactResponse{
		RepoSnapshotID: snapshotID,
		Repo:           repoRef,
		Dep:            dep,
		Ecosystem:      ecosystem,
		CurrentVersion: from,
		TargetVersion:  to,
		Summary:        summary,
		Groups:         grouped,
	}

	if err := upsertImpactReport(ctx, s.db, response); err != nil {
		return ImpactResponse{}, err
	}

	return response, nil
}

func (s *Service) enrichDetectedDeps(ctx context.Context, deps []DetectedDep) []DetectedDep {
	if s == nil || s.db == nil || len(deps) == 0 {
		return deps
	}

	for i := range deps {
		versions, err := availableVersionsForDep(ctx, s.db, deps[i].Ecosystem, deps[i].DepName)
		if err != nil {
			s.log.Warn("load available versions", "dep", deps[i].DepName, "ecosystem", deps[i].Ecosystem, "error", err)
			deps[i].AvailableVersions = []string{}
			continue
		}
		deps[i].AvailableVersions = upgradeableVersionsForDep(versions, deps[i].DeclaredRange)
	}

	return deps
}

func availableVersionsForDep(ctx context.Context, db *sql.DB, ecosystem, dep string) ([]string, error) {
	rows, err := db.QueryContext(ctx, `
		select version_to
		from api_changes
		where lower(ecosystem) = lower($1) and lower(dep_name) = lower($2)
		order by id desc
	`, ecosystem, dep)
	if err != nil {
		return nil, fmt.Errorf("query available versions: %w", err)
	}
	defer rows.Close()

	seen := map[string]struct{}{}
	versions := make([]string, 0)
	for rows.Next() {
		var version string
		if err := rows.Scan(&version); err != nil {
			return nil, fmt.Errorf("scan available version: %w", err)
		}
		if _, ok := seen[version]; ok {
			continue
		}
		seen[version] = struct{}{}
		versions = append(versions, version)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate available versions: %w", err)
	}

	return versions, nil
}

type semverTriple struct {
	major int
	minor int
	patch int
}

func parseSemverTriple(value string) (semverTriple, bool) {
	match := semverPattern.FindStringSubmatch(value)
	if match == nil {
		return semverTriple{}, false
	}

	return semverTriple{
		major: mustAtoi(match[1]),
		minor: mustAtoi(match[2]),
		patch: mustAtoi(match[3]),
	}, true
}

func compareSemverTriples(left, right semverTriple) int {
	switch {
	case left.major != right.major:
		return left.major - right.major
	case left.minor != right.minor:
		return left.minor - right.minor
	default:
		return left.patch - right.patch
	}
}

func sortVersionsDescending(versions []string) []string {
	out := append([]string(nil), versions...)
	sort.Slice(out, func(i, j int) bool {
		left, leftOK := parseSemverTriple(out[i])
		right, rightOK := parseSemverTriple(out[j])
		if !leftOK || !rightOK {
			return out[i] > out[j]
		}
		return compareSemverTriples(left, right) > 0
	})
	return out
}

func upgradeableVersionsForDep(versions []string, current string) []string {
	if len(versions) == 0 {
		return []string{}
	}

	baseline, ok := parseSemverTriple(current)
	if !ok {
		return sortVersionsDescending(versions)
	}

	filtered := make([]string, 0, len(versions))
	for _, version := range versions {
		parsed, ok := parseSemverTriple(version)
		if !ok {
			continue
		}
		if compareSemverTriples(parsed, baseline) > 0 {
			filtered = append(filtered, version)
		}
	}

	return sortVersionsDescending(filtered)
}

func validateVersionProgression(from, to string) error {
	if from == "" || to == "" {
		return nil
	}

	left, leftOK := parseSemverTriple(from)
	right, rightOK := parseSemverTriple(to)
	if !leftOK || !rightOK {
		return nil
	}

	if compareSemverTriples(right, left) <= 0 {
		return fmt.Errorf("target version %s must be greater than current version %s", to, from)
	}
	return nil
}

func versionAppliesToSource(sourceVersion, versionFrom string) bool {
	if sourceVersion == "" || versionFrom == "" {
		return true
	}

	source, sourceOK := parseSemverTriple(sourceVersion)
	from, fromOK := parseSemverTriple(versionFrom)
	if !sourceOK || !fromOK {
		return true
	}

	return compareSemverTriples(source, from) <= 0
}

func mustAtoi(value string) int {
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0
	}
	return n
}

func seedDemoData(ctx context.Context, db *sql.DB) error {
	var count int
	if err := db.QueryRowContext(ctx, `select count(*) from api_changes where dep_name = 'next' and version_to = '15.0.0'`).Scan(&count); err != nil {
		return fmt.Errorf("check demo data: %w", err)
	}
	if count > 0 {
		return nil
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin demo seed transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	body := "## Breaking Changes\n\n- `getServerSideProps` was removed.\n- `unstable_cache` behavior changed.\n- `cookies()` moved to `next/headers`.\n- `headers()` moved to `next/headers`.\n- `next/config` is deprecated."
	var releaseID int64
	err = tx.QueryRowContext(ctx, `
		insert into release_notes (
			ecosystem, dep_name, source_repo_owner, source_repo_name,
			version, published_at, body_md, source_url
		) values ($1, $2, $3, $4, $5, now(), $6, $7)
		returning id
	`, "npm", "next", "vercel", "next.js", "15.0.0", body, "https://github.com/vercel/next.js/releases/tag/v15.0.0").Scan(&releaseID)
	if err != nil {
		return fmt.Errorf("insert demo release note: %w", err)
	}

	type seedChange struct {
		symbol     string
		kind       string
		importPath string
		detail     string
		changeType string
		confidence int
	}

	changes := []seedChange{
		{symbol: "getServerSideProps", kind: "function", changeType: "removed", detail: "Removed in Next 15.0.0 for the App Router era.", confidence: 98},
		{symbol: "unstable_cache", kind: "call", changeType: "changed", detail: "Caching semantics changed in 15.0.0.", confidence: 92},
		{symbol: "cookies", kind: "call", importPath: "next/headers", changeType: "changed", detail: "Moved to the async headers/cookies API surface.", confidence: 95},
		{symbol: "headers", kind: "call", importPath: "next/headers", changeType: "changed", detail: "Moved to the async headers/cookies API surface.", confidence: 95},
		{symbol: "next/config", kind: "config", importPath: "next/config", changeType: "deprecated", detail: "Deprecated in favor of runtime config patterns.", confidence: 90},
	}

	for _, change := range changes {
		_, err := tx.ExecContext(ctx, `
			insert into api_changes (
				ecosystem, dep_name, version_from, version_to, change_type,
				symbol, symbol_kind, import_path, detail, source_url,
				release_notes_id, extractor_id, confidence
			) values (
				'npm', 'next', '14.2.3', '15.0.0', $1,
				$2, $3, nullif($4, ''), $5, 'https://github.com/vercel/next.js/releases/tag/v15.0.0',
				$6, 'demo-seed', $7
			)
			on conflict do nothing
		`, change.changeType, change.symbol, change.kind, change.importPath, change.detail, releaseID, change.confidence)
		if err != nil {
			return fmt.Errorf("insert demo api change %s: %w", change.symbol, err)
		}
	}

	return tx.Commit()
}

func seedUrllib3DemoData(ctx context.Context, db *sql.DB) error {
	var count int
	if err := db.QueryRowContext(ctx, `select count(*) from api_changes where ecosystem = 'pypi' and dep_name = 'urllib3' and version_to = $1`, urllib3Version).Scan(&count); err != nil {
		return fmt.Errorf("check urllib3 demo data: %w", err)
	}
	if count > 0 {
		return nil
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin urllib3 demo seed transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback()
	}()

	body := "## v2 Migration Guide\n\n- `VerifiedHTTPSConnection` remains on the migration path and callers should use `HTTPSConnection`.\n- urllib3 2.x raises the minimum supported Python version to 3.10."
	var releaseID int64
	err = tx.QueryRowContext(ctx, `
		insert into release_notes (
			ecosystem, dep_name, source_repo_owner, source_repo_name,
			version, published_at, body_md, source_url
		) values ($1, $2, $3, $4, $5, now(), $6, $7)
		on conflict (ecosystem, dep_name, version)
		do update set
			body_md = excluded.body_md,
			source_url = excluded.source_url,
			fetched_at = now()
		returning id
	`, "pypi", "urllib3", "urllib3", "urllib3", urllib3Version, body, urllib3GuideURL).Scan(&releaseID)
	if err != nil {
		return fmt.Errorf("insert urllib3 demo release note: %w", err)
	}

	for _, change := range []struct {
		symbol     string
		importPath string
		detail     string
	}{
		{
			symbol:     "VerifiedHTTPSConnection",
			importPath: "urllib3.connection",
			detail:     "urllib3 v2 migration keeps legacy VerifiedHTTPSConnection references on the compatibility path and points callers to HTTPSConnection.",
		},
		{
			symbol:     "HTTPSConnection",
			importPath: "urllib3.connection",
			detail:     "urllib3 v2 migration guide calls out HTTPSConnection as the supported class name replacing older compatibility references.",
		},
	} {
		_, err := tx.ExecContext(ctx, `
			insert into api_changes (
				ecosystem, dep_name, version_from, version_to, change_type,
				symbol, symbol_kind, import_path, detail, source_url,
				release_notes_id, extractor_id, confidence
			) values (
				'pypi', 'urllib3', $1, $2, 'changed',
				$3, 'class', $4, $5, $6,
				$7, 'demo-seed', 80
			)
			on conflict do nothing
		`, urllib3Baseline, urllib3Version, change.symbol, change.importPath, change.detail, urllib3GuideURL, releaseID)
		if err != nil {
			return fmt.Errorf("insert urllib3 demo api change %s: %w", change.symbol, err)
		}
	}

	return tx.Commit()
}

func upsertRepo(ctx context.Context, tx *sql.Tx, owner, name string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		insert into repos (provider, owner, name, default_branch)
		values ('github', $1, $2, '')
		on conflict (provider, owner, name)
		do update set default_branch = coalesce(nullif(excluded.default_branch, ''), repos.default_branch)
		returning id
	`, owner, name).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert repo: %w", err)
	}
	return id, nil
}

func upsertSnapshot(ctx context.Context, tx *sql.Tx, repoID int64, commitSHA string) (int64, error) {
	var id int64
	err := tx.QueryRowContext(ctx, `
		insert into repo_snapshots (
			repo_id, ref_type, ref_name, commit_sha, tool_version, status, started_at, finished_at
		) values (
			$1, 'commit', 'HEAD', $2, $3, 'succeeded', now(), now()
		)
		on conflict (repo_id, commit_sha, tool_version)
		do update set
			status = 'succeeded',
			finished_at = excluded.finished_at,
			started_at = coalesce(repo_snapshots.started_at, excluded.started_at)
		returning id
	`, repoID, commitSHA, toolVersion).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert snapshot: %w", err)
	}
	return id, nil
}

func insertRepoDeps(ctx context.Context, tx *sql.Tx, snapshotID int64, deps []repoDepRow) error {
	for _, dep := range deps {
		_, err := tx.ExecContext(ctx, `
			insert into repo_deps (
				repo_snapshot_id, ecosystem, dep_name, dep_kind,
				declared_range, resolved_version, manifest_path
			) values ($1, $2, $3, $4, $5, $6, $7)
			on conflict do nothing
		`, snapshotID, dep.Ecosystem, dep.Name, dep.Kind, dep.Range, dep.Resolved, dep.ManifestPath)
		if err != nil {
			return fmt.Errorf("insert repo dep %s: %w", dep.Name, err)
		}
	}
	return nil
}

func insertCodeSymbols(ctx context.Context, tx *sql.Tx, snapshotID int64, symbols []codeSymbolRow) error {
	for _, sym := range symbols {
		extra, err := json.Marshal(sym.Extra)
		if err != nil {
			return fmt.Errorf("marshal extra for %s: %w", sym.Symbol, err)
		}
		_, err = tx.ExecContext(ctx, `
			insert into code_symbols (
				repo_snapshot_id, language, file_path, line, col,
				symbol, kind, import_path, local_name, extra
			) values ($1, $2, $3, $4, $5, $6, $7, nullif($8, ''), nullif($9, ''), $10::jsonb)
		`, snapshotID, sym.Language, sym.FilePath, sym.Line, sym.Col, sym.Symbol, sym.Kind, sym.ImportPath, sym.LocalName, string(extra))
		if err != nil {
			return fmt.Errorf("insert code symbol %s: %w", sym.Symbol, err)
		}
	}
	return nil
}

func snapshotRepoRef(ctx context.Context, db *sql.DB, snapshotID int64) (string, string, error) {
	var owner, name, commitSHA string
	err := db.QueryRowContext(ctx, `
		select r.owner, r.name, rs.commit_sha
		from repo_snapshots rs
		join repos r on r.id = rs.repo_id
		where rs.id = $1
	`, snapshotID).Scan(&owner, &name, &commitSHA)
	if err != nil {
		return "", "", fmt.Errorf("load snapshot repo: %w", err)
	}
	return fmt.Sprintf("%s/%s", owner, name), commitSHA, nil
}

func repoDepEcosystem(ctx context.Context, db *sql.DB, snapshotID int64, dep string) (string, error) {
	var ecosystem string
	err := db.QueryRowContext(ctx, `
		select ecosystem
		from repo_deps
		where repo_snapshot_id = $1 and lower(dep_name) = lower($2)
		order by
			case ecosystem
				when 'npm' then 1
				when 'pypi' then 2
				else 9
			end,
			id asc
		limit 1
	`, snapshotID, dep).Scan(&ecosystem)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("dependency %s not found in snapshot %d", dep, snapshotID)
		}
		return "", fmt.Errorf("load dependency ecosystem: %w", err)
	}
	return ecosystem, nil
}

func impactRows(ctx context.Context, db *sql.DB, snapshotID int64, ecosystem, dep, from, to, commitSHA, repoRef string) ([]ImpactRow, error) {
	rows, err := db.QueryContext(ctx, `
		select
			cs.file_path,
			cs.line,
			cs.symbol,
			ac.change_type,
			ac.detail,
			coalesce(ac.version_from, '')
		from code_symbols cs
		join api_changes ac
			on lower(cs.symbol) = lower(ac.symbol)
			and lower(ac.ecosystem) = lower($2)
			and lower(ac.dep_name) = lower($3)
			and ac.version_to = $4
			and (
				ac.import_path is null
				or ac.import_path = ''
				or cs.import_path = ac.import_path
				or cs.import_path like ac.import_path || '%'
			)
		where cs.repo_snapshot_id = $1
		order by
			case ac.change_type
				when 'removed' then 1
				when 'changed' then 2
				when 'deprecated' then 3
				else 9
			end,
			cs.file_path,
			cs.line
		`, snapshotID, ecosystem, dep, to)
	if err != nil {
		return nil, fmt.Errorf("query impact rows: %w", err)
	}
	defer rows.Close()

	type rowData struct {
		file        string
		line        int
		symbol      string
		change      string
		detail      string
		versionFrom string
	}

	var out []ImpactRow
	for rows.Next() {
		var r rowData
		if err := rows.Scan(&r.file, &r.line, &r.symbol, &r.change, &r.detail, &r.versionFrom); err != nil {
			return nil, fmt.Errorf("scan impact row: %w", err)
		}
		if !versionAppliesToSource(from, r.versionFrom) {
			continue
		}
		out = append(out, ImpactRow{
			File:       r.file,
			Line:       r.line,
			Symbol:     r.symbol,
			ChangeType: r.change,
			Detail:     r.detail,
			GitHubURL:  githubBlobURL(repoRef, commitSHA, r.file, r.line),
		})
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate impact rows: %w", err)
	}

	return out, nil
}

func upsertImpactReport(ctx context.Context, db *sql.DB, response ImpactResponse) error {
	summary, err := json.Marshal(response.Summary)
	if err != nil {
		return fmt.Errorf("marshal impact summary: %w", err)
	}
	results, err := json.Marshal(response.Groups)
	if err != nil {
		return fmt.Errorf("marshal impact results: %w", err)
	}

	_, err = db.ExecContext(ctx, `
		insert into impact_reports (
			repo_snapshot_id, ecosystem, dep_name, current_version, target_version,
			status, finished_at, summary, results
		) values ($1, $2, $3, $4, $5, 'succeeded', now(), $6::jsonb, $7::jsonb)
		on conflict (repo_snapshot_id, ecosystem, dep_name, target_version)
		do update set
			status = 'succeeded',
			finished_at = now(),
			current_version = excluded.current_version,
			summary = excluded.summary,
			results = excluded.results
	`, response.RepoSnapshotID, response.Ecosystem, response.Dep, response.CurrentVersion, response.TargetVersion, string(summary), string(results))
	if err != nil {
		return fmt.Errorf("upsert impact report: %w", err)
	}
	return nil
}

func uniqueFileCount(rows []ImpactRow) int {
	files := map[string]struct{}{}
	for _, row := range rows {
		files[row.File] = struct{}{}
	}
	return len(files)
}

func estimateEffort(rows int) string {
	switch {
	case rows == 0:
		return "no known code changes"
	case rows <= 5:
		return "30-60 min"
	case rows <= 15:
		return "2-3 hours"
	default:
		return "half a day"
	}
}

func dedupeImpactRows(rows []ImpactRow) []ImpactRow {
	if len(rows) <= 1 {
		return rows
	}

	seen := make(map[string]struct{}, len(rows))
	out := make([]ImpactRow, 0, len(rows))
	for _, row := range rows {
		key := fmt.Sprintf("%s:%d:%s:%s:%s:%s", row.File, row.Line, row.Symbol, row.ChangeType, row.Detail, row.GitHubURL)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, row)
	}
	return out
}

func groupImpactRows(rows []ImpactRow) []ImpactGroup {
	groups := map[string][]ImpactRow{}
	for _, row := range rows {
		groups[row.ChangeType] = append(groups[row.ChangeType], row)
	}

	order := []string{"removed", "changed", "deprecated", "behavior"}
	out := make([]ImpactGroup, 0, len(groups))
	for _, changeType := range order {
		if rows, ok := groups[changeType]; ok && len(rows) > 0 {
			out = append(out, ImpactGroup{ChangeType: changeType, Rows: rows})
		}
	}
	return out
}

func normalizeDetectedDeps(deps []repoDepRow) []DetectedDep {
	out := make([]DetectedDep, 0, len(deps))
	for _, dep := range deps {
		out = append(out, DetectedDep{
			Ecosystem:     dep.Ecosystem,
			DepName:       dep.Name,
			DepKind:       dep.Kind,
			DeclaredRange: dep.Range,
			ManifestPath:  dep.ManifestPath,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].ManifestPath != out[j].ManifestPath {
			return out[i].ManifestPath < out[j].ManifestPath
		}
		if out[i].Ecosystem != out[j].Ecosystem {
			return out[i].Ecosystem < out[j].Ecosystem
		}
		if out[i].DepName != out[j].DepName {
			return out[i].DepName < out[j].DepName
		}
		return out[i].DepKind < out[j].DepKind
	})
	return out
}
