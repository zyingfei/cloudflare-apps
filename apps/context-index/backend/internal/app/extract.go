package app

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
)

type repoDepRow struct {
	Ecosystem    string
	Name         string
	Kind         string
	Range        string
	Resolved     string
	ManifestPath string
}

type codeSymbolRow struct {
	Language   string
	FilePath   string
	Line       int
	Col        int
	Symbol     string
	Kind       string
	ImportPath string
	LocalName  string
	Extra      map[string]any
}

var (
	githubHTTPSPattern      = regexp.MustCompile(`^https://github\.com/([^/]+)/([^/]+?)(?:\.git)?/?$`)
	githubSSHPattern        = regexp.MustCompile(`^git@github\.com:([^/]+)/([^/]+?)(?:\.git)?$`)
	commitSHARefPattern     = regexp.MustCompile(`^[0-9a-fA-F]{7,40}$`)
	importPattern           = regexp.MustCompile(`^\s*import\s+(?P<body>.+?)\s+from\s+['"](?P<path>[^'"]+)['"]`)
	requirePattern          = regexp.MustCompile(`^\s*(?:const|let|var)\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*require\(['"]([^'"]+)['"]\)`)
	funcPattern             = regexp.MustCompile(`^\s*(?:export\s+)?(?:async\s+)?function\s+([A-Za-z_][A-Za-z0-9_]*)`)
	constFnPattern          = regexp.MustCompile(`^\s*(?:export\s+)?const\s+([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(?:async\s+)?(?:function\b|(?:\([^)]*\)|[A-Za-z_][A-Za-z0-9_]*)\s*=>)`)
	classPattern            = regexp.MustCompile(`^\s*(?:export\s+)?class\s+([A-Za-z_][A-Za-z0-9_]*)`)
	typePattern             = regexp.MustCompile(`^\s*(?:export\s+)?(?:type|interface)\s+([A-Za-z_][A-Za-z0-9_]*)`)
	markdownCodeSpanPattern = regexp.MustCompile("`([^`]+)`")
	jsCallPattern           = regexp.MustCompile(`\b(getServerSideProps|unstable_cache|cookies|headers|draftMode|generateMetadata|notFound|redirect|router\.push|router\.replace)\s*\(`)
	jsxPattern              = regexp.MustCompile(`<([A-Z][A-Za-z0-9_]*)\b`)
	pyImportPattern         = regexp.MustCompile(`^\s*import\s+(.+)$`)
	pyFromImportPattern     = regexp.MustCompile(`^\s*from\s+([A-Za-z_][A-Za-z0-9_\.]*)\s+import\s+(.+)$`)
	pyRequirementPattern    = regexp.MustCompile(`^\s*([A-Za-z0-9_.-]+(?:\[[^\]]+\])?)\s*([<>=!~].*)?$`)
	pyUrllib3AttrPattern    = regexp.MustCompile(`\burllib3(?:\.[A-Za-z_][A-Za-z0-9_]*)+\b`)
)

func parseGitHubURL(raw string) (string, string, error) {
	if match := githubHTTPSPattern.FindStringSubmatch(strings.TrimSpace(raw)); match != nil {
		return match[1], strings.TrimSuffix(match[2], ".git"), nil
	}
	if match := githubSSHPattern.FindStringSubmatch(strings.TrimSpace(raw)); match != nil {
		return match[1], strings.TrimSuffix(match[2], ".git"), nil
	}
	return "", "", fmt.Errorf("unsupported GitHub URL: %q", raw)
}

func cloneRepo(ctx context.Context, gitURL, gitRef string) (string, error) {
	dir, err := os.MkdirTemp("", "context-index-clone-*")
	if err != nil {
		return "", fmt.Errorf("create clone dir: %w", err)
	}

	gitRef = strings.TrimSpace(gitRef)
	if gitRef == "" {
		if err := runGit(ctx, "", "clone", "--depth=1", "--filter=blob:none", gitURL, dir); err != nil {
			_ = os.RemoveAll(dir)
			dir, err = os.MkdirTemp("", "context-index-clone-*")
			if err != nil {
				return "", fmt.Errorf("create fallback clone dir: %w", err)
			}
			if fallbackErr := runGit(ctx, "", "clone", "--depth=1", gitURL, dir); fallbackErr != nil {
				_ = os.RemoveAll(dir)
				return "", fallbackErr
			}
		}
		return dir, nil
	}

	if commitSHARefPattern.MatchString(gitRef) {
		if err := runGit(ctx, "", "clone", "--filter=blob:none", gitURL, dir); err != nil {
			_ = os.RemoveAll(dir)
			return "", err
		}
		if err := runGit(ctx, dir, "checkout", "--force", gitRef); err != nil {
			_ = os.RemoveAll(dir)
			return "", err
		}
		return dir, nil
	}

	if err := runGit(ctx, "", "clone", "--branch", gitRef, "--single-branch", "--depth=1", "--filter=blob:none", gitURL, dir); err == nil {
		return dir, nil
	}

	_ = os.RemoveAll(dir)
	dir, err = os.MkdirTemp("", "context-index-clone-*")
	if err != nil {
		return "", fmt.Errorf("create fallback clone dir: %w", err)
	}
	if err := runGit(ctx, "", "clone", "--filter=blob:none", gitURL, dir); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}
	if err := runGit(ctx, dir, "checkout", "--force", gitRef); err != nil {
		_ = os.RemoveAll(dir)
		return "", err
	}

	return dir, nil
}

func removeAll(path string) error {
	return os.RemoveAll(path)
}

func gitOutput(ctx context.Context, dir string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

func runGit(ctx context.Context, dir string, args ...string) error {
	cmdArgs := args
	if dir != "" {
		cmdArgs = append([]string{"-C", dir}, args...)
	}
	cmd := exec.CommandContext(ctx, "git", cmdArgs...)
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(out)))
	}
	return nil
}

func ingestWorkspace(root string) (filesParsed int, deps []repoDepRow, symbols []codeSymbolRow, err error) {
	deps = make([]repoDepRow, 0)
	symbolSeen := map[string]struct{}{}

	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if shouldSkipDir(d.Name()) {
				return fs.SkipDir
			}
			return nil
		}

		switch filepath.Base(path) {
		case "package.json":
			detected, parseErr := parsePackageManifest(root, path)
			if parseErr != nil {
				return parseErr
			}
			for _, dep := range detected {
				deps = appendMergedRepoDep(deps, dep)
			}
			return nil
		case "requirements.txt":
			detected, parseErr := parseRequirementsManifest(root, path)
			if parseErr != nil {
				return parseErr
			}
			for _, dep := range detected {
				deps = appendMergedRepoDep(deps, dep)
			}
			return nil
		case "setup.py":
			detected, parseErr := parseSetupManifest(root, path)
			if parseErr != nil {
				return parseErr
			}
			for _, dep := range detected {
				deps = appendMergedRepoDep(deps, dep)
			}
			return nil
		}

		if !isSourceFile(path) {
			return nil
		}

		filesParsed++
		rows, parseErr := parseSourceFile(root, path)
		if parseErr != nil {
			return parseErr
		}
		for _, row := range rows {
			key := fmt.Sprintf("%s|%d|%s|%s|%s", row.FilePath, row.Line, row.Symbol, row.Kind, row.ImportPath)
			if _, ok := symbolSeen[key]; ok {
				continue
			}
			symbolSeen[key] = struct{}{}
			symbols = append(symbols, row)
		}
		return nil
	})
	if err != nil {
		return 0, nil, nil, err
	}

	return filesParsed, deps, symbols, nil
}

func parsePackageManifest(root, manifestPath string) ([]repoDepRow, error) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", manifestPath, err)
	}

	var manifest struct {
		Dependencies         map[string]string `json:"dependencies"`
		DevDependencies      map[string]string `json:"devDependencies"`
		PeerDependencies     map[string]string `json:"peerDependencies"`
		OptionalDependencies map[string]string `json:"optionalDependencies"`
	}
	if err := jsonUnmarshal(data, &manifest); err != nil {
		return nil, fmt.Errorf("parse %s: %w", manifestPath, err)
	}

	var deps []repoDepRow
	add := func(kind string, items map[string]string) {
		for name, declaredRange := range items {
			deps = appendMergedRepoDep(deps, repoDepRow{
				Ecosystem:    "npm",
				Name:         name,
				Kind:         kind,
				Range:        declaredRange,
				Resolved:     "",
				ManifestPath: relativePath(root, manifestPath),
			})
		}
	}

	add("dependencies", manifest.Dependencies)
	add("devDependencies", manifest.DevDependencies)
	add("peerDependencies", manifest.PeerDependencies)
	add("optionalDependencies", manifest.OptionalDependencies)
	return deps, nil
}

func parseRequirementsManifest(root, manifestPath string) ([]repoDepRow, error) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", manifestPath, err)
	}

	deps := make([]repoDepRow, 0)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		raw := stripPythonComment(scanner.Text())
		if raw == "" || strings.HasPrefix(raw, "-") {
			continue
		}
		name, declaredRange, ok := parsePythonRequirement(raw)
		if !ok {
			continue
		}
		deps = appendMergedRepoDep(deps, repoDepRow{
			Ecosystem:    "pypi",
			Name:         name,
			Kind:         "dependencies",
			Range:        declaredRange,
			ManifestPath: relativePath(root, manifestPath),
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan %s: %w", manifestPath, err)
	}
	return deps, nil
}

func parseSetupManifest(root, manifestPath string) ([]repoDepRow, error) {
	data, err := os.ReadFile(manifestPath)
	if err != nil {
		return nil, fmt.Errorf("read %s: %w", manifestPath, err)
	}

	content := string(data)
	block := extractPythonListBlock(content, "requires")
	if strings.TrimSpace(block) == "" {
		block = extractPythonListBlock(content, "install_requires")
	}
	if strings.TrimSpace(block) == "" {
		return nil, nil
	}

	deps := make([]repoDepRow, 0)
	scanner := bufio.NewScanner(strings.NewReader(block))
	for scanner.Scan() {
		literal, ok := parsePythonStringLiteralLine(scanner.Text())
		if !ok {
			continue
		}
		name, declaredRange, ok := parsePythonRequirement(literal)
		if !ok {
			continue
		}
		deps = appendMergedRepoDep(deps, repoDepRow{
			Ecosystem:    "pypi",
			Name:         name,
			Kind:         "dependencies",
			Range:        declaredRange,
			ManifestPath: relativePath(root, manifestPath),
		})
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan %s: %w", manifestPath, err)
	}
	return deps, nil
}

func parseSourceFile(root, path string) ([]codeSymbolRow, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)

	var rows []codeSymbolRow
	for lineNo := 1; scanner.Scan(); lineNo++ {
		line := scanner.Text()
		language := languageForPath(path)
		filePath := relativePath(root, path)
		rows = append(rows, extractLineSymbols(language, filePath, lineNo, line)...)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("scan %s: %w", path, err)
	}

	return rows, nil
}

func extractLineSymbols(language, filePath string, lineNo int, line string) []codeSymbolRow {
	var rows []codeSymbolRow
	add := func(symbol, kind, importPath, localName string) {
		symbol = strings.TrimSpace(symbol)
		if symbol == "" {
			return
		}
		rows = append(rows, codeSymbolRow{
			Language:   language,
			FilePath:   filePath,
			Line:       lineNo,
			Col:        1,
			Symbol:     symbol,
			Kind:       kind,
			ImportPath: importPath,
			LocalName:  localName,
			Extra:      map[string]any{"source": "heuristic"},
		})
	}

	if language == "md" || language == "mdx" {
		for _, match := range markdownCodeSpanPattern.FindAllStringSubmatch(line, -1) {
			add(match[1], "doc", "", match[1])
		}
	}

	if language == "py" {
		for _, row := range extractPythonLineSymbols(filePath, lineNo, line) {
			rows = append(rows, row)
		}
		return rows
	}

	if match := importPattern.FindStringSubmatch(line); match != nil {
		modulePath := strings.TrimSpace(match[2])
		for _, symbol := range extractImportSymbols(match[1]) {
			add(symbol.localName, "import", modulePath, symbol.localName)
		}
	}

	if match := requirePattern.FindStringSubmatch(line); match != nil {
		add(match[1], "import", match[2], match[1])
	}

	if match := funcPattern.FindStringSubmatch(line); match != nil {
		add(match[1], "declaration", "", match[1])
	}
	if match := constFnPattern.FindStringSubmatch(line); match != nil {
		add(match[1], "declaration", "", match[1])
	}
	if match := classPattern.FindStringSubmatch(line); match != nil {
		add(match[1], "declaration", "", match[1])
	}
	if match := typePattern.FindStringSubmatch(line); match != nil {
		add(match[1], "type", "", match[1])
	}

	for _, match := range jsCallPattern.FindAllStringSubmatch(line, -1) {
		add(match[1], "call", "", match[1])
	}
	for _, match := range jsxPattern.FindAllStringSubmatch(line, -1) {
		add(match[1], "jsx", "", match[1])
	}

	return rows
}

func extractPythonLineSymbols(filePath string, lineNo int, line string) []codeSymbolRow {
	var rows []codeSymbolRow
	isImportLine := false
	add := func(symbol, kind, importPath, localName string) {
		symbol = strings.TrimSpace(symbol)
		if symbol == "" {
			return
		}
		rows = append(rows, codeSymbolRow{
			Language:   "py",
			FilePath:   filePath,
			Line:       lineNo,
			Col:        1,
			Symbol:     symbol,
			Kind:       kind,
			ImportPath: importPath,
			LocalName:  localName,
			Extra:      map[string]any{"source": "heuristic"},
		})
	}

	if match := pyImportPattern.FindStringSubmatch(line); match != nil {
		isImportLine = true
		for _, part := range strings.Split(match[1], ",") {
			part = strings.TrimSpace(part)
			if part == "" {
				continue
			}
			modulePath := part
			localName := part
			if strings.Contains(part, " as ") {
				pieces := strings.SplitN(part, " as ", 2)
				modulePath = strings.TrimSpace(pieces[0])
				localName = strings.TrimSpace(pieces[1])
			}
			add(localName, "import", modulePath, localName)
		}
	}

	if match := pyFromImportPattern.FindStringSubmatch(line); match != nil {
		isImportLine = true
		modulePath := strings.TrimSpace(match[1])
		body := strings.TrimSpace(strings.Trim(match[2], "()"))
		for _, part := range strings.Split(body, ",") {
			part = strings.TrimSpace(part)
			if part == "" || part == "*" {
				continue
			}
			localName := part
			if strings.Contains(part, " as ") {
				pieces := strings.SplitN(part, " as ", 2)
				localName = strings.TrimSpace(pieces[1])
			}
			add(localName, "import", modulePath, localName)
		}
	}

	if !isImportLine {
		for _, match := range pyUrllib3AttrPattern.FindAllString(line, -1) {
			segments := strings.Split(match, ".")
			if len(segments) < 2 {
				continue
			}
			symbol := segments[len(segments)-1]
			importPath := strings.Join(segments[:len(segments)-1], ".")
			add(symbol, "reference", importPath, symbol)
		}
	}

	return rows
}

type importSymbol struct {
	localName string
}

func extractImportSymbols(body string) []importSymbol {
	body = strings.TrimSpace(body)
	body = strings.TrimPrefix(body, "type ")

	var out []importSymbol
	if strings.HasPrefix(body, "* as ") {
		name := strings.TrimSpace(strings.TrimPrefix(body, "* as "))
		if name != "" {
			out = append(out, importSymbol{localName: name})
		}
		return out
	}

	parts := splitTopLevelImportBody(body)
	if len(parts) == 0 {
		return out
	}

	defaultPart := strings.TrimSpace(parts[0])
	if defaultPart != "" && !strings.HasPrefix(defaultPart, "{") {
		if idx := strings.Index(defaultPart, ","); idx >= 0 {
			defaultName := strings.TrimSpace(defaultPart[:idx])
			if defaultName != "" {
				out = append(out, importSymbol{localName: defaultName})
			}
			defaultPart = strings.TrimSpace(defaultPart[idx+1:])
		} else if !strings.HasPrefix(defaultPart, "{") {
			out = append(out, importSymbol{localName: defaultPart})
			defaultPart = ""
		}
	}

	if strings.Contains(body, "{") {
		start := strings.Index(body, "{")
		end := strings.LastIndex(body, "}")
		if start >= 0 && end > start {
			named := body[start+1 : end]
			for _, part := range strings.Split(named, ",") {
				name := strings.TrimSpace(part)
				if name == "" {
					continue
				}
				local := name
				if strings.Contains(name, " as ") {
					pieces := strings.Split(name, " as ")
					local = strings.TrimSpace(pieces[len(pieces)-1])
				}
				if local != "" {
					out = append(out, importSymbol{localName: local})
				}
			}
		}
	}

	return out
}

func splitTopLevelImportBody(body string) []string {
	depth := 0
	start := 0
	var parts []string
	for i, r := range body {
		switch r {
		case '{':
			depth++
		case '}':
			if depth > 0 {
				depth--
			}
		case ',':
			if depth == 0 {
				parts = append(parts, strings.TrimSpace(body[start:i]))
				start = i + 1
			}
		}
	}
	parts = append(parts, strings.TrimSpace(body[start:]))
	return parts
}

func isSourceFile(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".ts", ".tsx", ".js", ".jsx", ".md", ".mdx", ".py":
		return true
	default:
		return false
	}
}

func languageForPath(path string) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".tsx", ".ts":
		return "ts"
	case ".jsx", ".js":
		return "js"
	case ".md":
		return "md"
	case ".mdx":
		return "mdx"
	case ".py":
		return "py"
	default:
		return "unknown"
	}
}

func shouldSkipDir(name string) bool {
	if name == "" {
		return false
	}
	switch name {
	case ".git", "node_modules", "dist", "build", "coverage", ".next", ".turbo", "out":
		return true
	default:
		return false
	}
}

func relativePath(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}

func jsonUnmarshal(data []byte, v any) error {
	return json.NewDecoder(bytes.NewReader(data)).Decode(v)
}

func githubBlobURL(repoRef, commitSHA, filePath string, line int) string {
	parts := strings.Split(repoRef, "/")
	if len(parts) != 2 {
		return ""
	}
	return fmt.Sprintf(
		"https://github.com/%s/%s/blob/%s/%s#L%d",
		parts[0], parts[1], commitSHA, escapeGitHubPath(filePath), line,
	)
}

func escapeGitHubPath(filePath string) string {
	segments := strings.Split(filePath, "/")
	for i, segment := range segments {
		segments[i] = urlPathEscape(segment)
	}
	return strings.Join(segments, "/")
}

func urlPathEscape(s string) string {
	replacer := strings.NewReplacer(" ", "%20", "#", "%23", "?", "%3F", "%", "%25", "[", "%5B", "]", "%5D")
	return replacer.Replace(s)
}

func appendMergedRepoDep(rows []repoDepRow, dep repoDepRow) []repoDepRow {
	for i := range rows {
		if rows[i].Ecosystem == dep.Ecosystem &&
			rows[i].Name == dep.Name &&
			rows[i].Kind == dep.Kind &&
			rows[i].ManifestPath == dep.ManifestPath {
			rows[i].Range = mergeConstraint(rows[i].Range, dep.Range)
			rows[i].Resolved = mergeConstraint(rows[i].Resolved, dep.Resolved)
			return rows
		}
	}
	return append(rows, dep)
}

func mergeConstraint(current, next string) string {
	current = strings.TrimSpace(current)
	next = strings.TrimSpace(next)
	switch {
	case current == "":
		return next
	case next == "" || next == current:
		return current
	default:
		return current + " | " + next
	}
}

func stripPythonComment(line string) string {
	trimmed := strings.TrimSpace(line)
	if trimmed == "" || strings.HasPrefix(trimmed, "#") {
		return ""
	}
	if idx := strings.Index(trimmed, " #"); idx >= 0 {
		trimmed = strings.TrimSpace(trimmed[:idx])
	}
	return trimmed
}

func parsePythonRequirement(raw string) (name string, declaredRange string, ok bool) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", false
	}
	match := pyRequirementPattern.FindStringSubmatch(raw)
	if match == nil {
		return "", "", false
	}
	name = strings.ToLower(strings.TrimSpace(match[1]))
	name = strings.SplitN(name, "[", 2)[0]
	declaredRange = strings.TrimSpace(match[2])
	if markerIdx := strings.Index(raw, ";"); markerIdx >= 0 {
		declaredRange = strings.TrimSpace(strings.TrimSpace(raw[len(match[1]):]))
	}
	return name, declaredRange, true
}

func extractPythonListBlock(content, variable string) string {
	marker := variable + " = ["
	start := strings.Index(content, marker)
	if start < 0 {
		return ""
	}
	start += len(marker)
	for i := start; i < len(content); i++ {
		if content[i] == ']' {
			return content[start:i]
		}
	}
	return ""
}

func parsePythonStringLiteralLine(line string) (string, bool) {
	trimmed := strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(line), ","))
	if len(trimmed) < 2 {
		return "", false
	}
	quote := trimmed[0]
	if (quote != '\'' && quote != '"') || trimmed[len(trimmed)-1] != quote {
		return "", false
	}
	return trimmed[1 : len(trimmed)-1], true
}
