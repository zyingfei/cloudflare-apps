import { useEffect, useState } from "react";
import { Link, NavLink, Route, Routes, useParams } from "react-router-dom";

type ThreadPointer = {
  id: string;
  label: string;
  path: string | null;
};

type IndexEntry = {
  slug: string;
  title: string;
  excerpt: string;
  updated_at: string;
};

type DayEntry = IndexEntry & {
  date: string;
  scan_log_count: number;
  thread_pointer_count: number;
};

type ThreadEntry = IndexEntry & {
  id: string;
  story_url: string;
  discussion_url: string;
};

type RunEntry = IndexEntry & {
  id: string;
};

type IndexPayload = {
  generated_at: string;
  latest_day: (DayEntry & { thread_pointers: ThreadPointer[] }) | null;
  latest_run: RunEntry | null;
  daily: DayEntry[];
  threads: ThreadEntry[];
  runs: RunEntry[];
};

type Section = {
  title: string;
  slug: string;
  html: string;
  excerpt: string;
};

type DayPayload = {
  date: string;
  slug: string;
  title: string;
  html: string;
  excerpt: string;
  updated_at: string;
  sections: Section[];
  thread_pointers: ThreadPointer[];
  scan_log_count: number;
};

type ThreadPayload = {
  id: string;
  slug: string;
  title: string;
  html: string;
  excerpt: string;
  updated_at: string;
  story_url: string;
  discussion_url: string;
  sections: Section[];
};

type RunPayload = {
  id: string;
  slug: string;
  title: string;
  html: string;
  excerpt: string;
  updated_at: string;
  sections: Section[];
};

type NavItem = {
  href: string;
  label: string;
  title: string;
};

const HOME_PAGE_SIZE = 14;

async function fetchJson<T>(path: string): Promise<T> {
  const response = await fetch(path);
  if (!response.ok) {
    throw new Error(`Request failed: ${response.status}`);
  }
  return response.json() as Promise<T>;
}

function formatDate(value: string) {
  return new Date(value).toLocaleString(undefined, {
    dateStyle: "medium",
    timeStyle: "short",
  });
}

function HtmlBlock({ html }: { html: string }) {
  return <div className="rich-text" dangerouslySetInnerHTML={{ __html: html }} />;
}

function SectionPreview({ title, children }: { title: string; children: React.ReactNode }) {
  return (
    <section className="panel">
      <div className="panel-header">
        <p className="eyebrow">{title}</p>
      </div>
      {children}
    </section>
  );
}

function HomeSectionPager(props: {
  page: number;
  totalItems: number;
  pageSize: number;
  itemLabel: string;
  onPrevious: () => void;
  onNext: () => void;
}) {
  const { page, totalItems, pageSize, itemLabel, onPrevious, onNext } = props;
  const totalPages = Math.max(1, Math.ceil(totalItems / pageSize));
  const start = totalItems === 0 ? 0 : page * pageSize + 1;
  const end = Math.min(totalItems, (page + 1) * pageSize);

  return (
    <div className="section-pager">
      <p className="section-pager-status">
        {start}-{end} of {totalItems} {itemLabel}
      </p>
      <div className="section-pager-actions">
        <button className="button button-secondary" disabled={page === 0} onClick={onPrevious} type="button">
          Newer
        </button>
        <button
          className="button button-secondary"
          disabled={page >= totalPages - 1}
          onClick={onNext}
          type="button"
        >
          Older
        </button>
      </div>
    </div>
  );
}

function ArchivePager(props: { previous?: NavItem; next?: NavItem }) {
  const { previous, next } = props;
  if (!previous && !next) {
    return null;
  }

  return (
    <nav className="archive-pager" aria-label="Archive navigation">
      {previous ? (
        <Link className="archive-link" to={previous.href}>
          <span className="archive-link-label">Previous</span>
          <strong>{previous.title}</strong>
          <small>{previous.label}</small>
        </Link>
      ) : (
        <div className="archive-link archive-link-empty" />
      )}

      {next ? (
        <Link className="archive-link archive-link-next" to={next.href}>
          <span className="archive-link-label">Next</span>
          <strong>{next.title}</strong>
          <small>{next.label}</small>
        </Link>
      ) : (
        <div className="archive-link archive-link-empty" />
      )}
    </nav>
  );
}

function getPagerItems<T extends { slug: string; title: string }>(
  entries: T[],
  slug: string | undefined,
  toHref: (entry: T) => string,
  toLabel: (entry: T) => string,
) {
  const index = entries.findIndex((entry) => entry.slug === slug);
  if (index === -1) {
    return {};
  }

  const previousEntry = entries[index + 1];
  const nextEntry = entries[index - 1];

  return {
    previous: previousEntry
      ? {
          href: toHref(previousEntry),
          label: toLabel(previousEntry),
          title: previousEntry.title,
        }
      : undefined,
    next: nextEntry
      ? {
          href: toHref(nextEntry),
          label: toLabel(nextEntry),
          title: nextEntry.title,
        }
      : undefined,
  };
}

function ContentPage<T extends { title: string; html: string; updated_at: string }>(props: {
  path: string;
  renderMeta?: (payload: T) => React.ReactNode;
  previous?: NavItem;
  next?: NavItem;
}) {
  const { path, renderMeta, previous, next } = props;
  const [payload, setPayload] = useState<T | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    fetchJson<T>(path)
      .then((next) => {
        if (!cancelled) {
          setPayload(next);
          setError(null);
        }
      })
      .catch((nextError) => {
        if (!cancelled) {
          setError(nextError instanceof Error ? nextError.message : "Failed to load content.");
        }
      });

    return () => {
      cancelled = true;
    };
  }, [path]);

  if (error) {
    return (
      <section className="panel">
        <h2>Not found</h2>
        <p>{error}</p>
      </section>
    );
  }

  if (!payload) {
    return (
      <section className="panel">
        <p>Loading content…</p>
      </section>
    );
  }

  return (
    <section className="stack">
      <section className="hero hero-compact">
        <div>
          <p className="eyebrow">Archive entry</p>
          <h1>{payload.title}</h1>
          <p className="hero-meta">Updated {formatDate(payload.updated_at)}</p>
        </div>
      </section>

      {renderMeta ? <section className="panel">{renderMeta(payload)}</section> : null}
      <ArchivePager previous={previous} next={next} />
      <section className="panel">
        <HtmlBlock html={payload.html} />
      </section>
      <ArchivePager previous={previous} next={next} />
    </section>
  );
}

function DayRoute({ index }: { index: IndexPayload }) {
  const { date } = useParams();
  const pager = getPagerItems(index.daily, date, (entry) => `/daily/${entry.slug}`, (entry) => entry.date);
  return (
    <ContentPage<DayPayload>
      path={`/data/daily/${date}.json`}
      previous={pager.previous}
      next={pager.next}
      renderMeta={(payload) =>
        payload.thread_pointers.length ? (
          <>
            <p className="eyebrow">Threads To Read First</p>
            <div className="pill-grid">
              {payload.thread_pointers.map((item) =>
                item.path ? (
                  <Link className="pill" key={item.id} to={item.path}>
                    <span>{item.id}</span>
                    <strong>{item.label}</strong>
                  </Link>
                ) : (
                  <div className="pill" key={item.id}>
                    <span>{item.id}</span>
                    <strong>{item.label}</strong>
                  </div>
                ),
              )}
            </div>
          </>
        ) : (
          <p>No thread pointers were extracted for this day.</p>
        )
      }
    />
  );
}

function ThreadRoute({ index }: { index: IndexPayload }) {
  const { slug } = useParams();
  const pager = getPagerItems(index.threads, slug, (entry) => `/threads/${entry.slug}`, (entry) =>
    formatDate(entry.updated_at),
  );
  return (
    <ContentPage<ThreadPayload>
      path={`/data/threads/${slug}.json`}
      previous={pager.previous}
      next={pager.next}
      renderMeta={(payload) => (
        <div className="meta-links">
          {payload.story_url ? (
            <a href={payload.story_url} rel="noreferrer" target="_blank">
              Source story
            </a>
          ) : null}
          {payload.discussion_url ? (
            <a href={payload.discussion_url} rel="noreferrer" target="_blank">
              Hacker News thread
            </a>
          ) : null}
        </div>
      )}
    />
  );
}

function RunRoute({ index }: { index: IndexPayload }) {
  const { id } = useParams();
  const pager = getPagerItems(index.runs, id, (entry) => `/runs/${entry.slug}`, (entry) => entry.id);
  return <ContentPage<RunPayload> path={`/data/runs/${id}.json`} previous={pager.previous} next={pager.next} />;
}

function Home({ index }: { index: IndexPayload }) {
  const latestDay = index.latest_day;
  const latestRun = index.latest_run;
  const [dailyPage, setDailyPage] = useState(0);
  const [threadPage, setThreadPage] = useState(0);
  const dailyStart = dailyPage * HOME_PAGE_SIZE;
  const threadStart = threadPage * HOME_PAGE_SIZE;
  const dailyPageItems = index.daily.slice(dailyStart, dailyStart + HOME_PAGE_SIZE);
  const threadPageItems = index.threads.slice(threadStart, threadStart + HOME_PAGE_SIZE);

  return (
    <section className="stack">
      <section className="hero">
        <div>
          <p className="eyebrow">Access-protected publication</p>
          <h1>Hacker News watcher updates, published as a readable archive.</h1>
          <p className="hero-copy">
            Daily rollups stay human-readable. Thread notes stay durable. Raw scans remain available,
            but secondary.
          </p>
        </div>
        <div className="hero-card">
          <p className="eyebrow">Current snapshot</p>
          <dl>
            <div>
              <dt>Latest day</dt>
              <dd>{latestDay ? latestDay.date : "No daily summaries yet"}</dd>
            </div>
            <div>
              <dt>Latest run</dt>
              <dd>{latestRun ? latestRun.id : "No scan snapshots yet"}</dd>
            </div>
            <div>
              <dt>Published feed</dt>
              <dd>
                <a href="/feed.xml">RSS</a>
              </dd>
            </div>
          </dl>
        </div>
      </section>

      {latestDay ? (
        <SectionPreview title="Latest day">
          <div className="feature-card">
            <div className="feature-copy">
              <h2>{latestDay.title}</h2>
              <p>{latestDay.excerpt}</p>
              <div className="meta-row">
                <span>{latestDay.scan_log_count} scans logged</span>
                <span>{latestDay.thread_pointer_count} highlighted threads</span>
                <span>Updated {formatDate(latestDay.updated_at)}</span>
              </div>
            </div>
            <div className="feature-actions">
              <Link className="button" to={`/daily/${latestDay.slug}`}>
                Read daily summary
              </Link>
            </div>
          </div>

          {latestDay.thread_pointers.length ? (
            <div className="pill-grid">
              {latestDay.thread_pointers.map((item) =>
                item.path ? (
                  <Link className="pill" key={item.id} to={item.path}>
                    <span>{item.id}</span>
                    <strong>{item.label}</strong>
                  </Link>
                ) : (
                  <div className="pill" key={item.id}>
                    <span>{item.id}</span>
                    <strong>{item.label}</strong>
                  </div>
                ),
              )}
            </div>
          ) : null}
        </SectionPreview>
      ) : null}

      <div className="grid two-up">
        <SectionPreview title="Recent daily summaries">
          <HomeSectionPager
            itemLabel="days"
            onNext={() => setDailyPage((current) => current + 1)}
            onPrevious={() => setDailyPage((current) => Math.max(0, current - 1))}
            page={dailyPage}
            pageSize={HOME_PAGE_SIZE}
            totalItems={index.daily.length}
          />
          <div className="list">
            {dailyPageItems.map((day) => (
              <Link className="list-item" key={day.slug} to={`/daily/${day.slug}`}>
                <div>
                  <strong>{day.title}</strong>
                  <p>{day.excerpt}</p>
                </div>
                <span>{day.date}</span>
              </Link>
            ))}
          </div>
        </SectionPreview>

        <SectionPreview title="Recent thread notes">
          <HomeSectionPager
            itemLabel="threads"
            onNext={() => setThreadPage((current) => current + 1)}
            onPrevious={() => setThreadPage((current) => Math.max(0, current - 1))}
            page={threadPage}
            pageSize={HOME_PAGE_SIZE}
            totalItems={index.threads.length}
          />
          <div className="list">
            {threadPageItems.map((thread) => (
              <Link className="list-item" key={thread.slug} to={`/threads/${thread.slug}`}>
                <div>
                  <strong>{thread.title}</strong>
                  <p>{thread.excerpt}</p>
                </div>
                <span>{formatDate(thread.updated_at)}</span>
              </Link>
            ))}
          </div>
        </SectionPreview>
      </div>

      {latestRun ? (
        <SectionPreview title="Latest raw scan">
          <div className="feature-card feature-card-compact">
            <div className="feature-copy">
              <h2>{latestRun.title}</h2>
              <p>{latestRun.excerpt}</p>
            </div>
            <div className="feature-actions">
              <Link className="button button-secondary" to={`/runs/${latestRun.slug}`}>
                Inspect raw scan
              </Link>
            </div>
          </div>
        </SectionPreview>
      ) : null}
    </section>
  );
}

export function App() {
  const [index, setIndex] = useState<IndexPayload | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    let cancelled = false;
    fetchJson<IndexPayload>("/data/index.json")
      .then((payload) => {
        if (!cancelled) {
          setIndex(payload);
          setError(null);
        }
      })
      .catch((nextError) => {
        if (!cancelled) {
          setError(nextError instanceof Error ? nextError.message : "Failed to load archive.");
        }
      });

    return () => {
      cancelled = true;
    };
  }, []);

  return (
    <div className="shell">
      <header className="topbar">
        <Link className="brand" to="/">
          <span className="brand-kicker">HN</span>
          <span>Watchers</span>
        </Link>
        <nav className="nav">
          <NavLink to="/">Home</NavLink>
          <a href="/feed.xml">RSS</a>
        </nav>
      </header>

      <main className="content">
        {error ? (
          <section className="panel">
            <h1>Archive unavailable</h1>
            <p>{error}</p>
            <p>
              Run <code>npm run sync</code> in <code>apps/hn-watcher/</code> to regenerate content from the
              watcher archive.
            </p>
          </section>
        ) : index ? (
          <Routes>
            <Route path="/" element={<Home index={index} />} />
            <Route path="/daily/:date" element={<DayRoute index={index} />} />
            <Route path="/threads/:slug" element={<ThreadRoute index={index} />} />
            <Route path="/runs/:id" element={<RunRoute index={index} />} />
            <Route
              path="*"
              element={
                <section className="panel">
                  <h1>Not found</h1>
                  <p>The requested archive entry does not exist.</p>
                </section>
              }
            />
          </Routes>
        ) : (
          <section className="panel">
            <p>Loading archive…</p>
          </section>
        )}
      </main>
    </div>
  );
}
