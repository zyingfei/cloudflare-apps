create table repos (
  id bigserial primary key,
  provider text not null check (provider in ('github')),
  owner text not null,
  name text not null,
  default_branch text,
  created_at timestamptz not null default now(),
  unique (provider, owner, name)
);

create table repo_snapshots (
  id bigserial primary key,
  repo_id bigint not null references repos(id) on delete cascade,
  ref_type text not null check (ref_type in ('branch', 'tag', 'commit')),
  ref_name text not null,
  commit_sha text not null,
  tool_version text not null,
  status text not null check (status in ('queued', 'running', 'succeeded', 'failed')),
  started_at timestamptz,
  finished_at timestamptz,
  error text,
  unique (repo_id, commit_sha, tool_version)
);

create table repo_deps (
  id bigserial primary key,
  repo_snapshot_id bigint not null references repo_snapshots(id) on delete cascade,
  ecosystem text not null,
  dep_name text not null,
  dep_kind text not null,
  declared_range text,
  resolved_version text,
  manifest_path text not null,
  unique (repo_snapshot_id, ecosystem, dep_name, dep_kind, manifest_path)
);

create table release_notes (
  id bigserial primary key,
  ecosystem text not null,
  dep_name text not null,
  source_repo_owner text not null,
  source_repo_name text not null,
  version text not null,
  published_at timestamptz,
  body_md text not null,
  source_url text not null,
  fetched_at timestamptz not null default now(),
  unique (ecosystem, dep_name, version)
);

alter table release_notes
  add column body_tsv tsvector generated always as (to_tsvector('english', body_md)) stored;

create index release_notes_body_tsv_gin on release_notes using gin (body_tsv);

create table api_changes (
  id bigserial primary key,
  ecosystem text not null,
  dep_name text not null,
  version_from text,
  version_to text not null,
  change_type text not null check (change_type in ('removed', 'changed', 'deprecated', 'behavior')),
  symbol text not null,
  symbol_kind text not null,
  import_path text,
  detail text not null,
  source_url text not null,
  release_notes_id bigint references release_notes(id) on delete set null,
  extractor_id text not null,
  confidence smallint not null check (confidence between 0 and 100)
);

create unique index api_changes_unique_idx
  on api_changes (
    ecosystem,
    dep_name,
    version_to,
    change_type,
    symbol,
    coalesce(import_path, '')
  );

create table code_symbols (
  id bigserial primary key,
  repo_snapshot_id bigint not null references repo_snapshots(id) on delete cascade,
  language text not null,
  file_path text not null,
  line integer not null,
  col integer not null,
  symbol text not null,
  kind text not null,
  import_path text,
  local_name text,
  extra jsonb not null default '{}'::jsonb
);

create index code_symbols_snapshot_symbol_idx on code_symbols (repo_snapshot_id, symbol);
create index code_symbols_snapshot_import_path_idx on code_symbols (repo_snapshot_id, import_path);

create table impact_reports (
  id bigserial primary key,
  repo_snapshot_id bigint not null references repo_snapshots(id) on delete cascade,
  ecosystem text not null,
  dep_name text not null,
  current_version text,
  target_version text not null,
  status text not null check (status in ('queued', 'running', 'succeeded', 'failed')),
  created_at timestamptz not null default now(),
  finished_at timestamptz,
  summary jsonb not null default '{}'::jsonb,
  results jsonb not null default '{}'::jsonb,
  unique (repo_snapshot_id, ecosystem, dep_name, target_version)
);
