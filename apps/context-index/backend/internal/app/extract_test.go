package app

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseGitHubURL(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		owner   string
		repo    string
		wantErr bool
	}{
		{name: "https", raw: "https://github.com/t3-oss/create-t3-app", owner: "t3-oss", repo: "create-t3-app"},
		{name: "ssh", raw: "git@github.com:vercel/next.js.git", owner: "vercel", repo: "next.js"},
		{name: "bad", raw: "https://example.com/foo/bar", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			owner, repo, err := parseGitHubURL(tt.raw)
			if tt.wantErr {
				if err == nil {
					t.Fatal("expected error")
				}
				return
			}
			if err != nil {
				t.Fatalf("parseGitHubURL() error = %v", err)
			}
			if owner != tt.owner || repo != tt.repo {
				t.Fatalf("parseGitHubURL() = %q/%q, want %q/%q", owner, repo, tt.owner, tt.repo)
			}
		})
	}
}

func TestExtractImportSymbols(t *testing.T) {
	rows := extractImportSymbols("React, { useState as useStateX, useEffect }")
	if len(rows) != 3 {
		t.Fatalf("len(rows) = %d, want 3", len(rows))
	}
	if rows[0].localName != "React" || rows[1].localName != "useStateX" || rows[2].localName != "useEffect" {
		t.Fatalf("unexpected rows: %#v", rows)
	}
}

func TestExtractMarkdownCodeSpans(t *testing.T) {
	rows := extractLineSymbols("md", "docs/usage.md", 12, "Use `getServerSideProps` for legacy pages.")
	if len(rows) != 1 {
		t.Fatalf("len(rows) = %d, want 1", len(rows))
	}
	if rows[0].Symbol != "getServerSideProps" || rows[0].Kind != "doc" {
		t.Fatalf("unexpected row: %#v", rows[0])
	}
}

func TestParseRequirementsManifest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "requirements.txt")
	content := "urllib3==1.26.2; python_version < '3.10.0'\nurllib3>=2.6.3; python_version >= '3.10.0'\n"
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	deps, err := parseRequirementsManifest(dir, path)
	if err != nil {
		t.Fatalf("parseRequirementsManifest() error = %v", err)
	}
	if len(deps) != 1 {
		t.Fatalf("len(deps) = %d, want 1 (%#v)", len(deps), deps)
	}
	if deps[0].Ecosystem != "pypi" || deps[0].Name != "urllib3" {
		t.Fatalf("unexpected dep: %#v", deps[0])
	}
	if deps[0].Range != "==1.26.2; python_version < '3.10.0' | >=2.6.3; python_version >= '3.10.0'" {
		t.Fatalf("unexpected range: %q", deps[0].Range)
	}
}

func TestParseSetupManifest(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "setup.py")
	content := `
requires = [
    "urllib3==1.26.2; python_version < '3.10.0'",
    "urllib3>=2.6.3; python_version >= '3.10.0'",
    "certifi",
]
`
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}

	deps, err := parseSetupManifest(dir, path)
	if err != nil {
		t.Fatalf("parseSetupManifest() error = %v", err)
	}
	if len(deps) != 2 {
		t.Fatalf("len(deps) = %d, want 2 (%#v)", len(deps), deps)
	}
	if deps[0].Name != "urllib3" || deps[1].Name != "certifi" {
		t.Fatalf("unexpected deps: %#v", deps)
	}
	if deps[0].Range != "==1.26.2; python_version < '3.10.0' | >=2.6.3; python_version >= '3.10.0'" {
		t.Fatalf("unexpected urllib3 range: %q", deps[0].Range)
	}
}

func TestExtractPythonLineSymbols(t *testing.T) {
	rows := extractLineSymbols("py", "src/oci/base_client.py", 42, "BaseHTTPSConnection = urllib3.connection.VerifiedHTTPSConnection")
	if len(rows) != 1 {
		t.Fatalf("len(rows) = %d, want 1 (%#v)", len(rows), rows)
	}
	if rows[0].Symbol != "VerifiedHTTPSConnection" || rows[0].ImportPath != "urllib3.connection" {
		t.Fatalf("unexpected row: %#v", rows[0])
	}
}
