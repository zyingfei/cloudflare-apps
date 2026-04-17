import { promises as fs } from "node:fs";
import os from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { marked } from "marked";

const rootDir = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");
const defaultSourceDir = path.join(os.homedir(), ".codex", "automations", "hackernews-watchers");
const sourceDir = path.resolve(process.env.HN_WATCHERS_SOURCE_DIR ?? defaultSourceDir);
const publicDir = path.join(rootDir, "public");
const dataDir = path.join(publicDir, "data");

marked.setOptions({
  gfm: true,
  breaks: false,
});

async function ensureDir(dirPath) {
  await fs.mkdir(dirPath, { recursive: true });
}

async function resetGeneratedOutput() {
  await fs.rm(dataDir, { recursive: true, force: true, maxRetries: 3, retryDelay: 50 });
  await fs.rm(path.join(publicDir, "feed.xml"), { force: true });
  await ensureDir(path.join(dataDir, "daily"));
  await ensureDir(path.join(dataDir, "threads"));
  await ensureDir(path.join(dataDir, "runs"));
}

function slugify(value) {
  return value
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
}

function escapeXml(value) {
  return value
    .replaceAll("&", "&amp;")
    .replaceAll("<", "&lt;")
    .replaceAll(">", "&gt;")
    .replaceAll('"', "&quot;")
    .replaceAll("'", "&apos;");
}

function stripMarkdown(value) {
  return value
    .replace(/^#{1,6}\s+/gm, "")
    .replace(/`([^`]+)`/g, "$1")
    .replace(/\[([^\]]+)\]\([^)]+\)/g, "$1")
    .replace(/[*_>~-]/g, "")
    .replace(/\n+/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

function excerptFromMarkdown(value) {
  const excerpt = stripMarkdown(value);
  if (excerpt.length <= 240) {
    return excerpt;
  }
  return `${excerpt.slice(0, 237).trimEnd()}...`;
}

function parseTitle(markdown, fallback) {
  const match = markdown.match(/^#\s+(.+)$/m);
  return match ? match[1].trim() : fallback;
}

function cleanTitlePrefix(value, prefix) {
  return value.replace(new RegExp(`^${prefix}\\s*[-:]+\\s*`), "").trim();
}

function normalizePathSlashes(value) {
  return value.replaceAll("\\", "/");
}

function isPublishRoute(value) {
  return /^\/(threads|runs|daily)\/[^/]+$/.test(value);
}

function relativeToSource(filePath) {
  const relativePath = normalizePathSlashes(path.relative(sourceDir, filePath));
  if (relativePath.startsWith("../") || relativePath === "..") {
    return null;
  }
  return relativePath;
}

function lookupPublishTarget(targetPath, indexes) {
  if (isPublishRoute(targetPath)) {
    return targetPath;
  }

  const directMatch = targetPath.match(/^(threads|runs|daily)\/(.+?)(?:\.md)?$/);
  if (directMatch) {
    const [, kind, slug] = directMatch;
    if (kind === "threads" && indexes.threadBySlug.has(slug)) {
      return `/threads/${slug}`;
    }
    if (kind === "runs" && indexes.runBySlug.has(slug)) {
      return `/runs/${slug}`;
    }
    if (kind === "daily" && indexes.dailySlugs.has(slug)) {
      return `/daily/${slug}`;
    }
  }

  return null;
}

function normalizeLinkTarget(rawHref, currentFilePath, indexes) {
  const href = rawHref.trim().replace(/^<|>$/g, "");
  if (!href) {
    return null;
  }

  if (/^(https?:|mailto:|#)/i.test(href)) {
    return href;
  }

  if (isPublishRoute(href)) {
    return href;
  }

  const currentDir = path.dirname(currentFilePath);
  const resolvedPath = path.isAbsolute(href) ? path.resolve(href) : path.resolve(currentDir, href);
  const relativePath = relativeToSource(resolvedPath);
  if (!relativePath) {
    if (href.startsWith("/") || href.startsWith("./") || href.startsWith("../")) {
      return null;
    }
    return href;
  }

  return lookupPublishTarget(relativePath, indexes);
}

function extractMarkdownDestination(destination) {
  const trimmed = destination.trim();
  const titleIndex = trimmed.search(/\s+"/);
  if (titleIndex === -1) {
    return { href: trimmed, suffix: "" };
  }
  return {
    href: trimmed.slice(0, titleIndex),
    suffix: trimmed.slice(titleIndex),
  };
}

function rewriteLinkLabel(label, normalizedHref, indexes) {
  const cleanedLabel = stripMarkdown(label).trim();
  const needsRewrite =
    cleanedLabel.includes(".md") ||
    cleanedLabel.includes("/Users/") ||
    cleanedLabel.startsWith("../") ||
    cleanedLabel.startsWith("./");

  if (!needsRewrite) {
    return label;
  }

  const threadMatch = normalizedHref.match(/^\/threads\/([^/]+)$/);
  if (threadMatch) {
    const thread = indexes.threadBySlug.get(threadMatch[1]);
    if (!thread) {
      return cleanedLabel;
    }
    const title = cleanTitlePrefix(thread.title, thread.id) || thread.title;
    return `\`${thread.id}\` ${title}`;
  }

  const runMatch = normalizedHref.match(/^\/runs\/([^/]+)$/);
  if (runMatch) {
    const run = indexes.runBySlug.get(runMatch[1]);
    return run ? run.title : runMatch[1];
  }

  const dayMatch = normalizedHref.match(/^\/daily\/([^/]+)$/);
  if (dayMatch) {
    return dayMatch[1];
  }

  return cleanedLabel;
}

function rewriteMarkdownLinks(markdown, currentFilePath, indexes) {
  return markdown.replace(/(?<!!)\[([^\]]+)\]\(([^)]+)\)/g, (_match, label, destination) => {
    const { href, suffix } = extractMarkdownDestination(destination);
    const normalizedHref = normalizeLinkTarget(href, currentFilePath, indexes);

    if (!normalizedHref) {
      const cleanedLabel = stripMarkdown(label).trim();
      if (cleanedLabel.startsWith("/Users/") || href.startsWith("/Users/")) {
        return "local document not published";
      }
      return rewriteLinkLabel(label, href, indexes);
    }

    const rewrittenLabel = rewriteLinkLabel(label, normalizedHref, indexes);
    return `[${rewrittenLabel}](${normalizedHref}${suffix})`;
  });
}

function parseSections(markdown) {
  const lines = markdown.split(/\r?\n/);
  const sections = [];
  let current = null;

  for (const line of lines) {
    const headingMatch = line.match(/^##\s+(.+)$/);
    if (headingMatch) {
      if (current) {
        sections.push(current);
      }
      const title = headingMatch[1].trim();
      current = {
        title,
        slug: slugify(title),
        lines: [],
      };
      continue;
    }

    if (current) {
      current.lines.push(line);
    }
  }

  if (current) {
    sections.push(current);
  }

  return sections.map((section) => {
    const markdownBody = section.lines.join("\n").trim();
    return {
      title: section.title,
      slug: section.slug,
      markdown: markdownBody,
      html: marked.parse(markdownBody),
      excerpt: excerptFromMarkdown(markdownBody),
    };
  });
}

function parseThreadPointers(section, threadIndexById, threadIndexBySlug, threadIndexByTitleSlug) {
  if (!section) {
    return [];
  }

  return section.markdown
    .split(/\r?\n/)
    .map((line) => {
      const linkMatch = line.match(/^- \[([^\]]+)\]\((\/threads\/[^)]+)\)$/);
      if (linkMatch) {
        const slugMatch = linkMatch[2].match(/^\/threads\/([^/]+)$/);
        if (!slugMatch) {
          return null;
        }

        const slug = slugMatch[1];
        const knownThread = threadIndexBySlug.get(slug);
        const derivedId = knownThread?.id ?? slug.match(/^(\d+)/)?.[1] ?? slug;
        const label = rewriteLinkLabel(linkMatch[1], `/threads/${slug}`, {
          threadBySlug: threadIndexBySlug,
          runBySlug: new Map(),
          dailySlugs: new Set(),
        });

        return {
          id: derivedId,
          label: label.replace(/^`\d+`\s*/, "").trim() || cleanTitlePrefix(knownThread?.title ?? slug, derivedId),
          path: `/threads/${slug}`,
        };
      }

      const idFirstMatch = line.match(/^- `(\d+)` - (.+)$/);
      if (idFirstMatch) {
        const id = idFirstMatch[1];
        const label = idFirstMatch[2].trim();
        const knownThread = threadIndexById.get(id);
        return {
          id,
          label,
          path: knownThread ? `/threads/${knownThread.slug}` : null,
        };
      }

      const titleIdMatch = line.match(/^- (.+?) \((?:`)?(\d+)(?:`)?\)$/);
      if (titleIdMatch) {
        const label = stripMarkdown(titleIdMatch[1]).trim();
        const id = titleIdMatch[2];
        const knownThread =
          threadIndexById.get(id) ??
          threadIndexBySlug.get(slugify(label)) ??
          threadIndexByTitleSlug.get(slugify(label));
        return {
          id: knownThread?.id ?? id,
          label,
          path: knownThread ? `/threads/${knownThread.slug}` : null,
        };
      }

      const titleOnlyMatch = line.match(/^- (.+)$/);
      if (titleOnlyMatch) {
        const label = stripMarkdown(titleOnlyMatch[1]).trim();
        const knownThread =
          threadIndexByTitleSlug.get(slugify(label)) ?? threadIndexBySlug.get(slugify(label));
        if (knownThread) {
          return {
            id: knownThread.id,
            label,
            path: `/threads/${knownThread.slug}`,
          };
        }
      }

      return null;
    })
    .filter(Boolean);
}

async function listMarkdownFiles(dirPath) {
  const entries = await fs.readdir(dirPath, { withFileTypes: true });
  return entries
    .filter((entry) => entry.isFile() && entry.name.endsWith(".md"))
    .map((entry) => entry.name)
    .sort();
}

async function readMarkdown(filePath) {
  return fs.readFile(filePath, "utf8");
}

async function writeJson(filePath, payload) {
  await ensureDir(path.dirname(filePath));
  await fs.writeFile(filePath, `${JSON.stringify(payload, null, 2)}\n`, "utf8");
}

async function buildThreads() {
  const threadDir = path.join(sourceDir, "threads");
  const files = await listMarkdownFiles(threadDir);
  const threads = [];
  const byId = new Map();
  const bySlug = new Map();
  const byTitleSlug = new Map();

  for (const fileName of files) {
    const fullPath = path.join(threadDir, fileName);
    const rawMarkdown = await readMarkdown(fullPath);
    const stat = await fs.stat(fullPath);
    const fileMatch = fileName.match(/^(\d+)-(.+)\.md$/);
    const id = fileMatch ? fileMatch[1] : fileName.replace(/\.md$/, "");
    const slug = fileName.replace(/\.md$/, "");
    const title = parseTitle(rawMarkdown, slug);
    const normalizedTitle = cleanTitlePrefix(title, id) || title;
    const payloadBase = {
      id,
      slug,
      title,
      updated_at: stat.mtime.toISOString(),
    };
    byId.set(id, payloadBase);
    bySlug.set(slug, payloadBase);
    byTitleSlug.set(slugify(normalizedTitle), payloadBase);
  }

  const indexes = {
    threadBySlug: bySlug,
    runBySlug: new Map(),
    dailySlugs: new Set(),
  };

  for (const fileName of files) {
    const fullPath = path.join(threadDir, fileName);
    const rawMarkdown = await readMarkdown(fullPath);
    const stat = await fs.stat(fullPath);
    const fileMatch = fileName.match(/^(\d+)-(.+)\.md$/);
    const id = fileMatch ? fileMatch[1] : fileName.replace(/\.md$/, "");
    const slug = fileName.replace(/\.md$/, "");
    const markdown = rewriteMarkdownLinks(rawMarkdown, fullPath, indexes);
    const title = parseTitle(markdown, slug);
    const sections = parseSections(markdown);
    const snapshotSection = sections.find((section) => section.slug === "hn-snapshot");
    const storyUrlMatch = snapshotSection?.markdown.match(/story_url:\s*`([^`]+)`/);
    const discussionUrlMatch = snapshotSection?.markdown.match(/discussion_url:\s*`([^`]+)`/);

    const payload = {
      id,
      slug,
      title,
      markdown,
      html: marked.parse(markdown),
      sections,
      excerpt: excerptFromMarkdown(markdown),
      story_url: storyUrlMatch?.[1] ?? "",
      discussion_url: discussionUrlMatch?.[1] ?? "",
      updated_at: stat.mtime.toISOString(),
    };

    threads.push(payload);
    byId.set(id, payload);
    bySlug.set(slug, payload);
    byTitleSlug.set(slugify(cleanTitlePrefix(title, id) || title), payload);
    await writeJson(path.join(dataDir, "threads", `${slug}.json`), payload);
  }

  threads.sort((left, right) => right.updated_at.localeCompare(left.updated_at));
  return { threads, byId, bySlug, byTitleSlug };
}

async function buildRuns() {
  const runDir = path.join(sourceDir, "runs");
  const files = await listMarkdownFiles(runDir);
  const runs = [];
  const bySlug = new Map();

  for (const fileName of files) {
    const id = fileName.replace(/\.md$/, "");
    bySlug.set(id, {
      id,
      slug: id,
      title: id,
    });
  }

  const indexes = {
    threadBySlug: new Map(),
    runBySlug: bySlug,
    dailySlugs: new Set(),
  };

  for (const fileName of files) {
    const fullPath = path.join(runDir, fileName);
    const rawMarkdown = await readMarkdown(fullPath);
    const stat = await fs.stat(fullPath);
    const id = fileName.replace(/\.md$/, "");
    const markdown = rewriteMarkdownLinks(rawMarkdown, fullPath, indexes);
    const title = parseTitle(markdown, id);
    const sections = parseSections(markdown);
    const frontPageSection = sections.find((section) => section.slug === "front-page");
    const payload = {
      id,
      slug: id,
      title,
      markdown,
      html: marked.parse(markdown),
      sections,
      excerpt: frontPageSection?.excerpt ?? excerptFromMarkdown(markdown),
      updated_at: stat.mtime.toISOString(),
    };

    runs.push(payload);
    bySlug.set(id, payload);
    await writeJson(path.join(dataDir, "runs", `${id}.json`), payload);
  }

  runs.sort((left, right) => right.id.localeCompare(left.id));
  return { runs, bySlug };
}

async function buildDaily(threadIndexById, threadIndexBySlug, threadIndexByTitleSlug, runIndexBySlug) {
  const dailyDir = path.join(sourceDir, "daily");
  const files = await listMarkdownFiles(dailyDir);
  const days = [];
  const dailySlugs = new Set(files.map((fileName) => fileName.replace(/\.md$/, "")));
  const indexes = {
    threadBySlug: threadIndexBySlug,
    runBySlug: runIndexBySlug,
    dailySlugs,
  };

  for (const fileName of files) {
    const fullPath = path.join(dailyDir, fileName);
    const rawMarkdown = await readMarkdown(fullPath);
    const stat = await fs.stat(fullPath);
    const date = fileName.replace(/\.md$/, "");
    const markdown = rewriteMarkdownLinks(rawMarkdown, fullPath, indexes);
    const title = parseTitle(markdown, date);
    const sections = parseSections(markdown);
    const dayState = sections.find((section) => section.slug === "day-state");
    const whatMattered = sections.find((section) => section.slug === "what-mattered-today");
    const readFirst = sections.find((section) => section.slug === "threads-to-read-first");
    const scanLog = sections.find((section) => section.slug === "scan-log");

    const payload = {
      date,
      slug: date,
      title,
      markdown,
      html: marked.parse(markdown),
      sections,
      excerpt: whatMattered?.excerpt ?? dayState?.excerpt ?? excerptFromMarkdown(markdown),
      thread_pointers: parseThreadPointers(readFirst, threadIndexById, threadIndexBySlug, threadIndexByTitleSlug),
      scan_log_count: scanLog ? scanLog.markdown.split(/\r?\n/).filter((line) => line.trim().startsWith("- ")).length : 0,
      updated_at: stat.mtime.toISOString(),
    };

    days.push(payload);
    await writeJson(path.join(dataDir, "daily", `${date}.json`), payload);
  }

  days.sort((left, right) => right.date.localeCompare(left.date));
  return days;
}

function buildFeedXml(days) {
  const siteUrl = process.env.HN_PUBLISH_SITE_URL ?? "https://hn-watchers.pages.dev";
  const recentDays = days.slice(0, 20);
  const items = recentDays
    .map((day) => {
      const link = `${siteUrl}/daily/${day.slug}`;
      const pubDate = new Date(day.updated_at).toUTCString();
      return [
        "  <item>",
        `    <title>${escapeXml(day.title)}</title>`,
        `    <link>${escapeXml(link)}</link>`,
        `    <guid>${escapeXml(link)}</guid>`,
        `    <pubDate>${escapeXml(pubDate)}</pubDate>`,
        `    <description>${escapeXml(day.excerpt)}</description>`,
        "  </item>",
      ].join("\n");
    })
    .join("\n");

  return [
    '<?xml version="1.0" encoding="UTF-8"?>',
    '<rss version="2.0">',
    "  <channel>",
    "    <title>HN Watchers</title>",
    `    <link>${escapeXml(siteUrl)}</link>`,
    "    <description>Access-protected archive of Hacker News watcher daily summaries.</description>",
    items,
    "  </channel>",
    "</rss>",
    "",
  ].join("\n");
}

async function main() {
  const stat = await fs.stat(sourceDir).catch(() => null);
  if (!stat || !stat.isDirectory()) {
    throw new Error(
      "Hacker News watcher source directory not found. Set HN_WATCHERS_SOURCE_DIR to a readable archive root.",
    );
  }

  await resetGeneratedOutput();

  const { threads, byId, bySlug, byTitleSlug } = await buildThreads();
  const { runs, bySlug: runBySlug } = await buildRuns();
  const days = await buildDaily(byId, bySlug, byTitleSlug, runBySlug);

  const latestDay = days[0] ?? null;
  const latestRun = runs[0] ?? null;

  const indexPayload = {
    generated_at: new Date().toISOString(),
    latest_day: latestDay
      ? {
          date: latestDay.date,
          slug: latestDay.slug,
          title: latestDay.title,
          excerpt: latestDay.excerpt,
          updated_at: latestDay.updated_at,
          thread_pointers: latestDay.thread_pointers,
        }
      : null,
    latest_run: latestRun
      ? {
          id: latestRun.id,
          slug: latestRun.slug,
          title: latestRun.title,
          excerpt: latestRun.excerpt,
          updated_at: latestRun.updated_at,
        }
      : null,
    daily: days.map((day) => ({
      date: day.date,
      slug: day.slug,
      title: day.title,
      excerpt: day.excerpt,
      updated_at: day.updated_at,
      scan_log_count: day.scan_log_count,
      thread_pointer_count: day.thread_pointers.length,
    })),
    threads: threads.slice(0, 80).map((thread) => ({
      id: thread.id,
      slug: thread.slug,
      title: thread.title,
      excerpt: thread.excerpt,
      updated_at: thread.updated_at,
      story_url: thread.story_url,
      discussion_url: thread.discussion_url,
    })),
    runs: runs.slice(0, 80).map((run) => ({
      id: run.id,
      slug: run.slug,
      title: run.title,
      excerpt: run.excerpt,
      updated_at: run.updated_at,
    })),
  };

  await writeJson(path.join(dataDir, "index.json"), indexPayload);
  await fs.writeFile(path.join(publicDir, "feed.xml"), buildFeedXml(days), "utf8");
  console.log("Synced HN watcher content.");
}

main().catch((error) => {
  console.error(error instanceof Error ? error.message : error);
  process.exitCode = 1;
});
