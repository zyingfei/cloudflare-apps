import { useEffect, useState } from 'react';

type DetectedDep = {
  dep_name: string;
  dep_kind: string;
  declared_range: string;
  manifest_path: string;
  available_versions: string[] | null;
};

type IngestResponse = {
  repo_id: number;
  snapshot_id: number;
  owner: string;
  name: string;
  commit_sha: string;
  files_parsed: number;
  symbols_count: number;
  deps_detected: DetectedDep[];
};

type ImpactRow = {
  file: string;
  line: number;
  symbol: string;
  change_type: string;
  detail: string;
  github_url: string;
};

type ImpactGroup = {
  change_type: string;
  rows: ImpactRow[];
};

type ImpactResponse = {
  repo_snapshot_id: number;
  repo: string;
  dep: string;
  current_version: string;
  target_version: string;
  summary: {
    files_affected: number;
    symbols_touched: number;
    effort_estimate: string;
  };
  groups: ImpactGroup[];
};

type ReleaseNoteHit = {
  version: string;
  source_url: string;
  snippet: string;
  score: number;
};

type SearchResponse = {
  dep: string;
  query: string;
  hits: ReleaseNoteHit[];
};

type SessionResponse = {
  authenticated: boolean;
  auth_type: string;
  email: string;
  subject: string;
  required: boolean;
};

type DependencyFilter = 'upgradeable' | 'all';

type SemverTriplet = {
  major: number;
  minor: number;
  patch: number;
};

const apiBase = import.meta.env.VITE_API_BASE_URL ?? '';

function detectedDepKey(dep: DetectedDep) {
  return `${dep.manifest_path}:${dep.dep_name}:${dep.dep_kind}`;
}

function detectedDepLabel(dep: DetectedDep) {
  const range = dep.declared_range ? ` · ${dep.declared_range}` : '';
  return `${dep.dep_name} · ${dep.manifest_path}${range}`;
}

function depVersions(dep: DetectedDep | null | undefined) {
  return Array.isArray(dep?.available_versions) ? dep.available_versions : [];
}

function parseSemver(value: string): SemverTriplet | null {
  const match = value.match(/(\d+)\.(\d+)\.(\d+)/);
  if (!match) {
    return null;
  }

  return {
    major: Number(match[1]),
    minor: Number(match[2]),
    patch: Number(match[3]),
  };
}

function compareSemver(left: SemverTriplet, right: SemverTriplet) {
  if (left.major !== right.major) {
    return left.major - right.major;
  }
  if (left.minor !== right.minor) {
    return left.minor - right.minor;
  }
  return left.patch - right.patch;
}

function upgradeableVersionsForDep(dep: DetectedDep | null | undefined, currentVersion: string) {
  const versions = depVersions(dep);
  const baseline = parseSemver(currentVersion || dep?.declared_range || '');
  if (!baseline) {
    return versions;
  }

  return versions
    .filter((version) => {
      const parsed = parseSemver(version);
      return parsed ? compareSemver(parsed, baseline) > 0 : false;
    })
    .sort((left, right) => {
      const leftParsed = parseSemver(left);
      const rightParsed = parseSemver(right);
      if (!leftParsed || !rightParsed) {
        return left.localeCompare(right);
      }
      return compareSemver(rightParsed, leftParsed);
    });
}

function filterDetectedDeps(deps: DetectedDep[], dependencyFilter: DependencyFilter) {
  if (dependencyFilter === 'all') {
    return deps;
  }

  return deps.filter((dep) => upgradeableVersionsForDep(dep, dep.declared_range).length > 0);
}

function chooseDetectedDep(deps: DetectedDep[], preferredKey: string, preferredName: string) {
  if (preferredKey) {
    const preferredByKey = deps.find((dep) => detectedDepKey(dep) === preferredKey);
    if (preferredByKey) {
      return preferredByKey;
    }
  }

  if (preferredName) {
    const preferredByName = deps.find((dep) => dep.dep_name.toLowerCase() === preferredName.toLowerCase());
    if (preferredByName) {
      return preferredByName;
    }
  }

  return deps.find((dep) => upgradeableVersionsForDep(dep, dep.declared_range).length > 0) ?? deps[0] ?? null;
}

async function fetchJson<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(`${apiBase}${path}`, {
    headers: {
      'content-type': 'application/json',
      ...(init?.headers ?? {}),
    },
    ...init,
  });

  const text = await response.text();
  const payload = text ? JSON.parse(text) : null;

  if (!response.ok) {
    throw new Error(payload?.error ?? `Request failed with status ${response.status}`);
  }

  return payload as T;
}

function titleCase(value: string) {
  return value
    .split(/[_-]/)
    .map((part) => part.charAt(0).toUpperCase() + part.slice(1))
    .join(' ');
}

function cleanSnippet(value: string) {
  return value.replace(/<[^>]+>/g, '').trim();
}

export function App() {
  const [repoUrl, setRepoUrl] = useState('https://github.com/t3-oss/create-t3-app');
  const [gitRef, setGitRef] = useState('');
  const [dependencyFilter, setDependencyFilter] = useState<DependencyFilter>('upgradeable');
  const [selectedDepKey, setSelectedDepKey] = useState('');
  const [currentVersion, setCurrentVersion] = useState('');
  const [targetVersion, setTargetVersion] = useState('');
  const [loading, setLoading] = useState(false);
  const [status, setStatus] = useState('Ready to ingest a repo.');
  const [error, setError] = useState<string | null>(null);
  const [ingest, setIngest] = useState<IngestResponse | null>(null);
  const [detectedDeps, setDetectedDeps] = useState<DetectedDep[]>([]);
  const [report, setReport] = useState<ImpactResponse | null>(null);
  const [releaseNoteHits, setReleaseNoteHits] = useState<ReleaseNoteHit[]>([]);
  const [releaseNoteQuery, setReleaseNoteQuery] = useState('');
  const [session, setSession] = useState<SessionResponse | null>(null);

  const visibleDetectedDeps = filterDetectedDeps(detectedDeps, dependencyFilter);
  const selectedDetectedDep =
    visibleDetectedDeps.find((item) => detectedDepKey(item) === selectedDepKey) ?? null;
  const selectedDepName = selectedDetectedDep?.dep_name ?? '';
  const availableVersions = upgradeableVersionsForDep(
    selectedDetectedDep,
    currentVersion || selectedDetectedDep?.declared_range || '',
  );
  const upgradeableDetectedDeps = filterDetectedDeps(detectedDeps, 'upgradeable');
  const authLocked = Boolean(session?.required && !session.authenticated);

  useEffect(() => {
    let cancelled = false;

    fetchJson<SessionResponse>('/api/v1/session')
      .then((payload) => {
        if (!cancelled) {
          setSession(payload);
        }
      })
      .catch(() => {
        if (!cancelled) {
          setSession(null);
        }
      });

    return () => {
      cancelled = true;
    };
  }, []);

  function selectDependency(nextDep: DetectedDep) {
    setSelectedDepKey(detectedDepKey(nextDep));
    setCurrentVersion(nextDep.declared_range || '');
    setTargetVersion(upgradeableVersionsForDep(nextDep, nextDep.declared_range || '')[0] || '');
  }

  function handleDependencyFilterChange(nextFilter: DependencyFilter) {
    setDependencyFilter(nextFilter);

    const nextVisibleDeps = filterDetectedDeps(detectedDeps, nextFilter);
    const retainedSelection = nextVisibleDeps.find((item) => detectedDepKey(item) === selectedDepKey);
    if (retainedSelection) {
      return;
    }

    const nextDep = nextVisibleDeps.find((item) => depVersions(item).length > 0) ?? nextVisibleDeps[0] ?? null;
    if (nextDep) {
      selectDependency(nextDep);
      return;
    }

    setSelectedDepKey('');
    setCurrentVersion('');
    setTargetVersion('');
  }

  async function handleAnalyze() {
    setLoading(true);
    setError(null);
    setStatus('Cloning repository...');
    setReport(null);
    setReleaseNoteHits([]);
    setReleaseNoteQuery('');

    try {
      const ingestResponse = await fetchJson<IngestResponse>('/api/v1/repos', {
        method: 'POST',
        body: JSON.stringify({ git_url: repoUrl, git_ref: gitRef.trim() }),
      });
      setIngest(ingestResponse);
      setDetectedDeps(ingestResponse.deps_detected);
      setStatus(`Parsed ${ingestResponse.files_parsed} files and ${ingestResponse.symbols_count} symbols.`);

      const filteredDeps = filterDetectedDeps(ingestResponse.deps_detected, dependencyFilter);
      const chosenDep = chooseDetectedDep(filteredDeps, selectedDepKey, selectedDepName);
      if (!chosenDep) {
        throw new Error(
          dependencyFilter === 'upgradeable'
            ? 'No dependencies with indexed target versions were detected in the source tree.'
            : 'No dependencies were detected in the source tree.',
        );
      }

      const nextDepName = chosenDep.dep_name;
      const nextCurrentVersion = currentVersion || chosenDep.declared_range || '';
      const nextAvailableVersions = upgradeableVersionsForDep(chosenDep, nextCurrentVersion);
      const nextTargetVersion = targetVersion || nextAvailableVersions[0] || '';
      setSelectedDepKey(detectedDepKey(chosenDep));
      setCurrentVersion(nextCurrentVersion);
      setTargetVersion(nextTargetVersion);

      if (targetVersion && !nextAvailableVersions.includes(targetVersion)) {
        throw new Error(
          `Target version ${targetVersion} is not newer than ${nextCurrentVersion || 'the current source version'} for ${nextDepName}.`,
        );
      }

      if (!nextTargetVersion) {
        throw new Error(
          `No target versions newer than ${nextCurrentVersion || 'the current source version'} were found for ${nextDepName}.`,
        );
      }

      const query = new URLSearchParams({
        repo_snapshot_id: String(ingestResponse.snapshot_id),
        dep: nextDepName,
        from: nextCurrentVersion,
        to: nextTargetVersion,
      });
      setStatus(`Computing impact report for ${nextDepName}...`);
      const impactResponse = await fetchJson<ImpactResponse>(`/api/v1/impact?${query.toString()}`);
      setReport(impactResponse);
      if (impactResponse.groups.length === 0) {
        const fallbackQuery = `${nextDepName} breaking removed deprecated async`;
        setReleaseNoteQuery(fallbackQuery);
        try {
          const searchResponse = await fetchJson<SearchResponse>(
            `/api/v1/search?${new URLSearchParams({ dep: nextDepName, q: fallbackQuery }).toString()}`,
          );
          setReleaseNoteHits(searchResponse.hits);
          setStatus(
            searchResponse.hits.length > 0
              ? `Report empty; surfaced ${searchResponse.hits.length} release-note hits for ${nextDepName}.`
              : `Report ready for ${impactResponse.repo}, but no exact matches were found.`,
          );
        } catch {
          setReleaseNoteHits([]);
          setStatus(`Report ready for ${impactResponse.repo}, but no exact matches were found.`);
        }
      } else {
        setStatus(`Report ready for ${impactResponse.repo}.`);
      }
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Analysis failed');
      setStatus('Analysis failed.');
    } finally {
      setLoading(false);
    }
  }

  return (
    <main className="app-shell">
      <section className="hero">
        <div className="eyebrow">Deterministic upgrade impact</div>
        <h1>See what breaks before you open the PR.</h1>
        <p className="lede">
          Context Index turns release-note prose and repo source into a pre-upgrade impact report with exact
          file:line links. No hot-path LLM. No guesswork.
        </p>

        <div className="pill-row">
          <span className="pill">Pages SPA</span>
          <span className="pill">BFF</span>
          <span className="pill">Access</span>
          <span className="pill">K3s</span>
          <span className="pill">Postgres</span>
          <span className="pill">
            {session?.authenticated
              ? `${session.auth_type || 'user'}: ${session.email || session.subject}`
              : session?.required
                ? 'Access required'
                : 'Auth pending'}
          </span>
        </div>
      </section>

      <section className="workspace">
        <div className="panel input-panel">
          <div className="panel-label">Repo</div>
          <label className="field">
            <span>GitHub URL</span>
            <input value={repoUrl} onChange={(event) => setRepoUrl(event.target.value)} />
          </label>

          <label className="field">
            <span>Git ref</span>
            <input
              value={gitRef}
              onChange={(event) => setGitRef(event.target.value)}
              placeholder="branch, tag, or commit SHA"
            />
            <p className="footnote">Leave blank to analyze the repo default branch. Use this to verify an older checkout.</p>
          </label>

          <label className="field">
            <span>Dependency filter</span>
            <select
              value={dependencyFilter}
              onChange={(event) => handleDependencyFilterChange(event.target.value as DependencyFilter)}
            >
              <option value="upgradeable">Upgradeable only</option>
              <option value="all">All detected</option>
            </select>
            <p className="footnote">Upgradeable means indexed release versions newer than the source baseline exist.</p>
          </label>

          <div className="grid">
            <label className="field">
              <span>Dependency</span>
              {visibleDetectedDeps.length > 0 ? (
                <select
                  value={selectedDepKey}
                  onChange={(event) => {
                    const nextDep = visibleDetectedDeps.find((option) => detectedDepKey(option) === event.target.value);
                    if (nextDep) {
                      selectDependency(nextDep);
                    }
                  }}
                >
                  {visibleDetectedDeps.map((option) => (
                    <option key={detectedDepKey(option)} value={detectedDepKey(option)}>
                      {detectedDepLabel(option)}
                    </option>
                  ))}
                </select>
              ) : (
                <input
                  value={dependencyFilter === 'upgradeable' ? 'No upgradeable dependencies found' : 'Ingest a repo first'}
                  readOnly
                />
              )}
            </label>

            <label className="field">
              <span>Current version</span>
              <input value={currentVersion} onChange={(event) => setCurrentVersion(event.target.value)} />
            </label>
          </div>

          <label className="field">
              <span>Target version</span>
              {availableVersions.length > 0 ? (
                <select value={targetVersion} onChange={(event) => setTargetVersion(event.target.value)}>
                {availableVersions.map((version) => (
                  <option key={version} value={version}>
                    {version}
                  </option>
                ))}
              </select>
              ) : (
                <input
                  value={targetVersion}
                  onChange={(event) => setTargetVersion(event.target.value)}
                  placeholder="No newer indexed versions found"
                />
              )}
          </label>

          <button className="cta" onClick={handleAnalyze} disabled={loading || authLocked}>
            {loading ? 'Analyzing...' : authLocked ? 'Access required' : 'Analyze upgrade'}
          </button>

          <div className="status-card">
            <strong>{status}</strong>
            <p>Cloudflare Pages SPA {"→"} Pages Functions BFF {"→"} Cloudflare Access {"→"} OCI K3s origin.</p>
            <p>
              {session?.authenticated
                ? `Authenticated as ${session.email || session.subject} via ${session.auth_type || 'access'}.`
                : session?.required
                  ? 'Access is required on this deployment path. Sign in through Cloudflare Access to continue.'
                  : 'No Access identity detected on this path yet.'}
            </p>
          </div>

          {authLocked && (
            <div className="status-card" style={{ borderColor: 'rgba(255, 180, 80, 0.35)' }}>
              <strong>Authentication required</strong>
              <p>
                This deployment is configured to require Cloudflare Access before repo analysis can run.
              </p>
            </div>
          )}

          {ingest && (
            <div className="status-card">
              <strong>Last ingest</strong>
              <p>
                {ingest.owner}/{ingest.name}@{ingest.commit_sha.slice(0, 8)} · {ingest.files_parsed} files ·{' '}
                {ingest.symbols_count} symbols
              </p>
              <p>
                {detectedDeps.length > 0
                  ? `${upgradeableDetectedDeps.length} upgradeable of ${detectedDeps.length} dependencies detected from source.`
                  : 'No dependencies detected yet.'}
              </p>
              <div className="pill-row" style={{ marginTop: '12px' }}>
                {visibleDetectedDeps.slice(0, 6).map((item) => (
                  <span className="pill" key={detectedDepKey(item)}>
                    {item.dep_name}
                  </span>
                ))}
              </div>
              {selectedDetectedDep && depVersions(selectedDetectedDep).length > 0 && (
                <p style={{ marginTop: '12px' }}>
                  Indexed versions for <strong>{selectedDetectedDep.dep_name}</strong>:{' '}
                  {depVersions(selectedDetectedDep).slice(0, 5).join(', ')}
                </p>
              )}
            </div>
          )}

          {error && (
            <div className="status-card" style={{ borderColor: 'rgba(255, 120, 120, 0.35)' }}>
              <strong>Analysis error</strong>
              <p>{error}</p>
            </div>
          )}
        </div>

        <div className="panel report-panel">
          <div className="panel-label">Impact report</div>
          <div className="report-header">
            <div>
              <h2>
                {report
                  ? `${report.dep} ${report.current_version} → ${report.target_version}`
                  : selectedDepName
                    ? `${selectedDepName} ${currentVersion || '?'} → ${targetVersion || '?'}`
                    : 'Dependency and target version will populate from source'}
              </h2>
              <p>
                {report
                  ? `Repo ${report.repo}`
                  : 'Run the analysis to detect the dependency from source and load analyzable release versions.'}
              </p>
            </div>
            <div className="summary-badge">
              {report ? `${report.summary.files_affected} files` : 'Awaiting run'}
            </div>
          </div>

          {report ? (
            <>
              <div className="status-card" style={{ marginTop: 0 }}>
                <strong>Summary</strong>
                <p>
                  {report.summary.symbols_touched} symbols touched · {report.summary.effort_estimate}
                </p>
              </div>

              {report.groups.length === 0 ? (
                <>
                  <div className="status-card">
                    <strong>No exact matches</strong>
                    <p>
                      The repo ingest completed, but the current release data did not directly overlap the selected
                      dependency. Release-note hits appear below when the fallback KB search finds evidence.
                    </p>
                  </div>

                  {releaseNoteHits.length > 0 && (
                    <div className="report-group">
                      <h3>Release-note hits</h3>
                      <p className="footnote">Fallback query: {releaseNoteQuery}</p>
                      <ul>
                        {releaseNoteHits.map((hit) => (
                          <li key={`${hit.version}:${hit.score}`}>
                            <div>
                              <a href={hit.source_url} target="_blank" rel="noreferrer">
                                {hit.version}
                              </a>
                              <span>{cleanSnippet(hit.snippet)}</span>
                            </div>
                            <code>{hit.score.toFixed(2)}</code>
                          </li>
                        ))}
                      </ul>
                    </div>
                  )}
                </>
              ) : (
                report.groups.map((group) => (
                  <div className="report-group" key={group.change_type}>
                    <h3>{titleCase(group.change_type)}</h3>
                    <ul>
                      {group.rows.map((row) => (
                        <li key={`${row.file}:${row.line}:${row.symbol}`}>
                          <div>
                            <a href={row.github_url} target="_blank" rel="noreferrer">
                              {row.symbol}
                            </a>
                            <span>{row.detail}</span>
                          </div>
                          <code>
                            {row.file}:{row.line}
                          </code>
                        </li>
                      ))}
                    </ul>
                  </div>
                ))
              )}
            </>
          ) : (
            <div className="status-card" style={{ marginTop: 0 }}>
              <strong>Awaiting run</strong>
              <p>Run the analysis to populate the impact report from indexed release data and source symbols.</p>
            </div>
          )}
        </div>
      </section>
    </main>
  );
}
