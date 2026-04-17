package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"
	"time"
)

const (
	nextGuideURL       = "https://nextjs.org/docs/app/building-your-application/upgrading/version-15"
	nextReleaseURL     = "https://github.com/vercel/next.js/releases/tag/v15.0.0"
	nextReleaseVersion = "15.0.0"
	nextBaseline       = "14.2.3"
	urllib3GuideURL    = "https://urllib3.readthedocs.io/en/latest/v2-migration-guide.html"
	urllib3ReleaseURL  = "https://github.com/urllib3/urllib3/releases/tag/2.6.3"
	urllib3Version     = "2.6.3"
	urllib3Baseline    = "1.26.2"
)

type releaseNoteSeed struct {
	Ecosystem       string
	DepName         string
	SourceRepoOwner string
	SourceRepoName  string
	Version         string
	PublishedAt     time.Time
	BodyMD          string
	SourceURL       string
}

type apiChangeSeed struct {
	Ecosystem   string
	DepName     string
	VersionFrom string
	VersionTo   string
	ChangeType  string
	Symbol      string
	SymbolKind  string
	ImportPath  string
	Detail      string
	SourceURL   string
	ExtractorID string
	Confidence  int
}

func SyncKnowledgeBase(ctx context.Context, db *sql.DB, logger *slog.Logger, githubToken string) error {
	if db == nil {
		return errors.New("database is not configured")
	}
	if logger == nil {
		logger = slog.Default()
	}

	client := &http.Client{Timeout: 30 * time.Second}
	var errs []string
	if err := syncNextKnowledgeBase(ctx, db, client, logger, githubToken); err != nil {
		logger.Warn("sync next knowledge base", "error", err)
		if seedErr := seedDemoData(ctx, db); seedErr != nil {
			errs = append(errs, fmt.Sprintf("next: %v (fallback: %v)", err, seedErr))
		}
	}
	if err := syncUrllib3KnowledgeBase(ctx, db, client, logger, githubToken); err != nil {
		logger.Warn("sync urllib3 knowledge base", "error", err)
		if seedErr := seedUrllib3DemoData(ctx, db); seedErr != nil {
			errs = append(errs, fmt.Sprintf("urllib3: %v (fallback: %v)", err, seedErr))
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("knowledge base sync failed: %s", strings.Join(errs, "; "))
	}
	return nil
}

func (s *Service) ensureKnowledgeBase(ctx context.Context) error {
	if s == nil || s.db == nil {
		return errors.New("database is not configured")
	}

	s.seedOnce.Do(func() {
		s.seedErr = SyncKnowledgeBase(ctx, s.db, s.log, s.githubToken)
		if s.seedErr != nil {
			s.log.Warn("knowledge base sync failed; falling back to demo seed", "error", s.seedErr)
			s.seedErr = seedDemoData(ctx, s.db)
		}
	})
	return s.seedErr
}

func (s *Service) SearchReleaseNotes(ctx context.Context, dep, query string) (SearchResponse, error) {
	if err := s.ensureKnowledgeBase(ctx); err != nil {
		return SearchResponse{}, err
	}
	return searchReleaseNotes(ctx, s.db, dep, query)
}

func syncNextKnowledgeBase(ctx context.Context, db *sql.DB, client *http.Client, logger *slog.Logger, githubToken string) error {
	releaseBody, releasePublishedAt, releaseURL, err := fetchGitHubRelease(ctx, client, githubToken, "vercel", "next.js", "v15.0.0")
	if err != nil {
		logger.Warn("fetch next release body", "error", err)
		releaseBody = ""
		releaseURL = nextReleaseURL
		releasePublishedAt = time.Time{}
	}

	guideHTML, err := fetchURLBody(ctx, client, nextGuideURL)
	if err != nil {
		return fmt.Errorf("fetch next upgrade guide: %w", err)
	}

	guideSummary := buildNextGuideSummary(guideHTML)
	if strings.TrimSpace(releaseBody) == "" && strings.TrimSpace(guideSummary) == "" {
		return errors.New("next knowledge base body is empty")
	}
	bodyMD := strings.TrimSpace(strings.Join([]string{
		"## GitHub Release Body",
		strings.TrimSpace(releaseBody),
		"## Official Upgrade Guide Summary",
		strings.TrimSpace(guideSummary),
	}, "\n\n"))

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin knowledge base transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	noteID, err := upsertReleaseNote(ctx, tx, releaseNoteSeed{
		Ecosystem:       "npm",
		DepName:         "next",
		SourceRepoOwner: "vercel",
		SourceRepoName:  "next.js",
		Version:         nextReleaseVersion,
		PublishedAt:     releasePublishedAt,
		BodyMD:          bodyMD,
		SourceURL:       releaseURL,
	})
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
		delete from api_changes
		where ecosystem = 'npm' and lower(dep_name) = lower($1) and version_to = $2
	`, "next", nextReleaseVersion); err != nil {
		return fmt.Errorf("clear previous next api changes: %w", err)
	}

	changes := normalizeChangeOrder(extractNext15Changes(releaseBody + "\n\n" + guideHTML))
	for _, change := range changes {
		if err := upsertAPIChange(ctx, tx, change, noteID); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit knowledge base transaction: %w", err)
	}

	logger.Info("knowledge base synced", "dep", "next", "release", nextReleaseVersion, "changes", len(changes))
	return nil
}

func syncUrllib3KnowledgeBase(ctx context.Context, db *sql.DB, client *http.Client, logger *slog.Logger, githubToken string) error {
	releaseBody, releasePublishedAt, releaseURL, err := fetchGitHubRelease(ctx, client, githubToken, "urllib3", "urllib3", urllib3Version)
	if err != nil {
		logger.Warn("fetch urllib3 release body", "error", err)
		releaseBody = ""
		releaseURL = urllib3ReleaseURL
		releasePublishedAt = time.Time{}
	}

	guideHTML, err := fetchURLBody(ctx, client, urllib3GuideURL)
	if err != nil {
		return fmt.Errorf("fetch urllib3 migration guide: %w", err)
	}

	guideSummary := buildUrllib3GuideSummary(guideHTML)
	if strings.TrimSpace(releaseBody) == "" && strings.TrimSpace(guideSummary) == "" {
		return errors.New("urllib3 knowledge base body is empty")
	}
	bodyMD := strings.TrimSpace(strings.Join([]string{
		"## GitHub Release Body",
		strings.TrimSpace(releaseBody),
		"## Official Migration Guide Summary",
		strings.TrimSpace(guideSummary),
	}, "\n\n"))

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin urllib3 knowledge base transaction: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	noteID, err := upsertReleaseNote(ctx, tx, releaseNoteSeed{
		Ecosystem:       "pypi",
		DepName:         "urllib3",
		SourceRepoOwner: "urllib3",
		SourceRepoName:  "urllib3",
		Version:         urllib3Version,
		PublishedAt:     releasePublishedAt,
		BodyMD:          bodyMD,
		SourceURL:       releaseURL,
	})
	if err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
		delete from api_changes
		where ecosystem = 'pypi' and lower(dep_name) = lower($1) and version_to = $2
	`, "urllib3", urllib3Version); err != nil {
		return fmt.Errorf("clear previous urllib3 api changes: %w", err)
	}

	changes := normalizeChangeOrder(extractUrllib3V2Changes(releaseBody + "\n\n" + guideHTML))
	for _, change := range changes {
		if err := upsertAPIChange(ctx, tx, change, noteID); err != nil {
			return err
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit urllib3 knowledge base transaction: %w", err)
	}

	logger.Info("knowledge base synced", "dep", "urllib3", "release", urllib3Version, "changes", len(changes))
	return nil
}

func upsertReleaseNote(ctx context.Context, tx *sql.Tx, seed releaseNoteSeed) (int64, error) {
	var publishedAt any
	if !seed.PublishedAt.IsZero() {
		publishedAt = seed.PublishedAt
	}

	var id int64
	err := tx.QueryRowContext(ctx, `
		insert into release_notes (
			ecosystem, dep_name, source_repo_owner, source_repo_name,
			version, published_at, body_md, source_url
		) values ($1, $2, $3, $4, $5, $6, $7, $8)
		on conflict (ecosystem, dep_name, version)
		do update set
			source_repo_owner = excluded.source_repo_owner,
			source_repo_name = excluded.source_repo_name,
			published_at = excluded.published_at,
			body_md = excluded.body_md,
			source_url = excluded.source_url,
			fetched_at = now()
		returning id
	`, seed.Ecosystem, seed.DepName, seed.SourceRepoOwner, seed.SourceRepoName, seed.Version, publishedAt, seed.BodyMD, seed.SourceURL).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert release note: %w", err)
	}
	return id, nil
}

func upsertAPIChange(ctx context.Context, tx *sql.Tx, seed apiChangeSeed, releaseNoteID int64) error {
	_, err := tx.ExecContext(ctx, `
		insert into api_changes (
			ecosystem, dep_name, version_from, version_to, change_type,
			symbol, symbol_kind, import_path, detail, source_url,
			release_notes_id, extractor_id, confidence
		) values (
			$1, $2, nullif($3, ''), $4, $5,
			$6, $7, nullif($8, ''), $9, $10,
			$11, $12, $13
		)
	`, seed.Ecosystem, seed.DepName, seed.VersionFrom, seed.VersionTo, seed.ChangeType, seed.Symbol, seed.SymbolKind, seed.ImportPath, seed.Detail, seed.SourceURL, releaseNoteID, seed.ExtractorID, seed.Confidence)
	if err != nil {
		return fmt.Errorf("insert api change %s: %w", seed.Symbol, err)
	}
	return nil
}

func fetchGitHubRelease(ctx context.Context, client *http.Client, githubToken, owner, repo, tag string) (body string, publishedAt time.Time, sourceURL string, err error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/tags/%s", owner, repo, tag)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", time.Time{}, "", fmt.Errorf("build github release request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", "upgrade-scope")
	if githubToken != "" {
		req.Header.Set("Authorization", "Bearer "+githubToken)
	}

	resp, err := client.Do(req)
	if err != nil {
		return "", time.Time{}, "", fmt.Errorf("request github release: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		payload, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return "", time.Time{}, "", fmt.Errorf("github release %s returned %s: %s", url, resp.Status, strings.TrimSpace(string(payload)))
	}

	var payload struct {
		Body        string `json:"body"`
		HTMLURL     string `json:"html_url"`
		PublishedAt string `json:"published_at"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return "", time.Time{}, "", fmt.Errorf("decode github release: %w", err)
	}

	if payload.PublishedAt != "" {
		if parsed, parseErr := time.Parse(time.RFC3339, payload.PublishedAt); parseErr == nil {
			publishedAt = parsed
		}
	}
	if publishedAt.IsZero() {
		publishedAt = time.Now().UTC()
	}

	return strings.TrimSpace(payload.Body), publishedAt, payload.HTMLURL, nil
}

func fetchURLBody(ctx context.Context, client *http.Client, rawURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return "", fmt.Errorf("build request for %s: %w", rawURL, err)
	}
	req.Header.Set("User-Agent", "upgrade-scope")

	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("request %s: %w", rawURL, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		payload, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<10))
		return "", fmt.Errorf("%s returned %s: %s", rawURL, resp.Status, strings.TrimSpace(string(payload)))
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read %s: %w", rawURL, err)
	}

	return strings.TrimSpace(string(data)), nil
}

type nextRule struct {
	symbol      string
	kind        string
	importPath  string
	changeType  string
	detail      string
	terms       []string
	extractorID string
}

func extractNext15Changes(body string) []apiChangeSeed {
	rules := []nextRule{
		{
			symbol:      "getServerSideProps",
			kind:        "function",
			changeType:  "removed",
			detail:      "Pages Router server-side data fetching remains a breaking-change touchpoint in the Next 15 upgrade guide.",
			terms:       []string{"getserverSideProps", "getserversideprops"},
			extractorID: "next-upgrade-guide-v15",
		},
		{
			symbol:      "draftMode",
			kind:        "call",
			importPath:  "next/headers",
			changeType:  "changed",
			detail:      "Request-time APIs are asynchronous in the Next 15 upgrade guide.",
			terms:       []string{"draftmode"},
			extractorID: "next-upgrade-guide-v15",
		},
		{
			symbol:      "cookies",
			kind:        "call",
			importPath:  "next/headers",
			changeType:  "changed",
			detail:      "Request-time APIs are asynchronous in the Next 15 upgrade guide.",
			terms:       []string{"cookies"},
			extractorID: "next-upgrade-guide-v15",
		},
		{
			symbol:      "headers",
			kind:        "call",
			importPath:  "next/headers",
			changeType:  "changed",
			detail:      "Request-time APIs are asynchronous in the Next 15 upgrade guide.",
			terms:       []string{"headers"},
			extractorID: "next-upgrade-guide-v15",
		},
		{
			symbol:      "params",
			kind:        "property",
			changeType:  "changed",
			detail:      "Route params are asynchronous in the Next 15 upgrade guide.",
			terms:       []string{"params"},
			extractorID: "next-upgrade-guide-v15",
		},
		{
			symbol:      "searchParams",
			kind:        "property",
			changeType:  "changed",
			detail:      "Route params are asynchronous in the Next 15 upgrade guide.",
			terms:       []string{"searchparams"},
			extractorID: "next-upgrade-guide-v15",
		},
		{
			symbol:      "serverExternalPackages",
			kind:        "config",
			importPath:  "next/config",
			changeType:  "changed",
			detail:      "The config option was renamed from serverComponentsExternalPackages in the Next 15 upgrade guide.",
			terms:       []string{"serverexternalpackages", "servercomponentsexternalpackages"},
			extractorID: "next-upgrade-guide-v15",
		},
		{
			symbol:      "next/config",
			kind:        "config",
			importPath:  "next/config",
			changeType:  "deprecated",
			detail:      "Legacy Next.js config surfaces are called out as deprecated in the Next 15 upgrade guide.",
			terms:       []string{"next/config"},
			extractorID: "next-upgrade-guide-v15",
		},
	}

	var out []apiChangeSeed
	for _, rule := range rules {
		if !containsAnyFold(body, rule.terms...) {
			continue
		}
		out = append(out, apiChangeSeed{
			Ecosystem:   "npm",
			DepName:     "next",
			VersionFrom: nextBaseline,
			VersionTo:   nextReleaseVersion,
			ChangeType:  rule.changeType,
			Symbol:      rule.symbol,
			SymbolKind:  rule.kind,
			ImportPath:  rule.importPath,
			Detail:      rule.detail,
			SourceURL:   nextGuideURL,
			ExtractorID: rule.extractorID,
			Confidence:  96,
		})
	}

	return out
}

func buildNextGuideSummary(body string) string {
	type row struct {
		title  string
		detail string
		terms  []string
	}
	rows := []row{
		{title: "getServerSideProps", detail: "Pages Router server-side data fetching remains a breaking-change touchpoint.", terms: []string{"getserversideprops"}},
		{title: "draftMode", detail: "Request-time APIs are asynchronous.", terms: []string{"draftmode"}},
		{title: "cookies()", detail: "Request-time APIs are asynchronous.", terms: []string{"cookies"}},
		{title: "headers()", detail: "Request-time APIs are asynchronous.", terms: []string{"headers"}},
		{title: "params / searchParams", detail: "Route params are asynchronous.", terms: []string{"params", "searchparams"}},
		{title: "serverExternalPackages", detail: "The config option was renamed from serverComponentsExternalPackages.", terms: []string{"serverexternalpackages", "servercomponentsexternalpackages"}},
		{title: "next/config", detail: "Legacy config surfaces are deprecated.", terms: []string{"next/config"}},
	}

	lines := make([]string, 0, len(rows))
	for _, item := range rows {
		if !containsAnyFold(body, item.terms...) {
			continue
		}
		lines = append(lines, fmt.Sprintf("- `%s` %s", item.title, item.detail))
	}

	return strings.Join(lines, "\n")
}

func extractUrllib3V2Changes(body string) []apiChangeSeed {
	type rule struct {
		symbol      string
		kind        string
		importPath  string
		changeType  string
		detail      string
		terms       []string
		extractorID string
	}

	rules := []rule{
		{
			symbol:      "VerifiedHTTPSConnection",
			kind:        "class",
			importPath:  "urllib3.connection",
			changeType:  "changed",
			detail:      "urllib3 v2 migration keeps legacy VerifiedHTTPSConnection references on the compatibility path and points callers to HTTPSConnection.",
			terms:       []string{"verifiedhttpsconnection", "httpsconnection", "attributeerror", "connectionpool"},
			extractorID: "urllib3-v2-migration-guide",
		},
		{
			symbol:      "HTTPSConnection",
			kind:        "class",
			importPath:  "urllib3.connection",
			changeType:  "changed",
			detail:      "urllib3 v2 migration guide calls out HTTPSConnection as the supported class name replacing older compatibility references.",
			terms:       []string{"verifiedhttpsconnection", "httpsconnection"},
			extractorID: "urllib3-v2-migration-guide",
		},
	}

	out := make([]apiChangeSeed, 0, len(rules))
	for _, rule := range rules {
		if !containsAnyFold(body, rule.terms...) {
			continue
		}
		out = append(out, apiChangeSeed{
			Ecosystem:   "pypi",
			DepName:     "urllib3",
			VersionFrom: urllib3Baseline,
			VersionTo:   urllib3Version,
			ChangeType:  rule.changeType,
			Symbol:      rule.symbol,
			SymbolKind:  rule.kind,
			ImportPath:  rule.importPath,
			Detail:      rule.detail,
			SourceURL:   urllib3GuideURL,
			ExtractorID: rule.extractorID,
			Confidence:  88,
		})
	}

	return out
}

func buildUrllib3GuideSummary(body string) string {
	type row struct {
		title  string
		detail string
		terms  []string
	}
	rows := []row{
		{title: "VerifiedHTTPSConnection", detail: "legacy compatibility references are on the migration path and HTTPSConnection is the supported class name.", terms: []string{"verifiedhttpsconnection", "httpsconnection", "connectionpool"}},
		{title: "Python 3.10+", detail: "urllib3 2.x raises the minimum supported Python version to 3.10.", terms: []string{"python version must be 3.10 or later", "3.10 or later"}},
	}

	lines := make([]string, 0, len(rows))
	for _, item := range rows {
		if !containsAnyFold(body, item.terms...) {
			continue
		}
		lines = append(lines, fmt.Sprintf("- `%s` %s", item.title, item.detail))
	}

	return strings.Join(lines, "\n")
}

func searchReleaseNotes(ctx context.Context, db *sql.DB, dep, query string) (SearchResponse, error) {
	if query == "" {
		query = dep
	}
	hits, effectiveQuery, err := searchReleaseNotesQuery(ctx, db, dep, query)
	if err != nil {
		return SearchResponse{}, err
	}
	return SearchResponse{
		Dep:   dep,
		Query: effectiveQuery,
		Hits:  hits,
	}, nil
}

func searchReleaseNotesQuery(ctx context.Context, db *sql.DB, dep, query string) ([]ReleaseNoteHit, string, error) {
	queryRows, effectiveQuery, err := searchReleaseNotesRows(ctx, db, dep, query)
	if err != nil {
		return nil, "", err
	}
	if len(queryRows) > 0 || strings.EqualFold(effectiveQuery, dep) {
		return queryRows, effectiveQuery, nil
	}

	depRows, _, err := searchReleaseNotesRows(ctx, db, dep, dep)
	if err != nil {
		return nil, "", err
	}
	return depRows, dep, nil
}

func searchReleaseNotesRows(ctx context.Context, db *sql.DB, dep, query string) ([]ReleaseNoteHit, string, error) {
	rows, err := db.QueryContext(ctx, `
		select
			version,
			source_url,
			ts_headline(body_md, websearch_to_tsquery('english', $1), 'StartSel=<mark>, StopSel=</mark>, MaxWords=24, MinWords=8, ShortWord=3') as snippet,
			ts_rank_cd(body_tsv, websearch_to_tsquery('english', $1)) as score
		from release_notes
		where lower(dep_name) = lower($2)
		  and body_tsv @@ websearch_to_tsquery('english', $1)
		order by score desc, version desc
		limit 5
	`, query, dep)
	if err != nil {
		return nil, "", fmt.Errorf("search release notes: %w", err)
	}
	defer rows.Close()

	var hits []ReleaseNoteHit
	for rows.Next() {
		var hit ReleaseNoteHit
		if err := rows.Scan(&hit.Version, &hit.SourceURL, &hit.Snippet, &hit.Score); err != nil {
			return nil, "", fmt.Errorf("scan release note hit: %w", err)
		}
		hits = append(hits, hit)
	}
	if err := rows.Err(); err != nil {
		return nil, "", fmt.Errorf("iterate release note hits: %w", err)
	}

	return hits, query, nil
}

func containsAnyFold(value string, terms ...string) bool {
	lower := strings.ToLower(value)
	for _, term := range terms {
		if term != "" && strings.Contains(lower, strings.ToLower(term)) {
			return true
		}
	}
	return false
}

func normalizeChangeOrder(changes []apiChangeSeed) []apiChangeSeed {
	out := append([]apiChangeSeed(nil), changes...)
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].ChangeType != out[j].ChangeType {
			return out[i].ChangeType < out[j].ChangeType
		}
		return out[i].Symbol < out[j].Symbol
	})
	return out
}
