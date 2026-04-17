package app

import "testing"

func TestExtractNext15Changes(t *testing.T) {
	body := `
		## Breaking Changes
		- getServerSideProps is still mentioned here.
		- draftMode must be async.
		- cookies and headers are async.
		- serverComponentsExternalPackages renamed to serverExternalPackages.
		- next/config is deprecated.
	`

	changes := extractNext15Changes(body)
	if len(changes) != 6 {
		t.Fatalf("len(changes) = %d, want 6", len(changes))
	}

	wantSymbols := []string{
		"getServerSideProps",
		"draftMode",
		"cookies",
		"headers",
		"serverExternalPackages",
		"next/config",
	}
	for _, want := range wantSymbols {
		found := false
		for _, change := range changes {
			if change.Symbol == want {
				found = true
				if change.VersionTo != nextReleaseVersion {
					t.Fatalf("version_to for %s = %q, want %q", want, change.VersionTo, nextReleaseVersion)
				}
				break
			}
		}
		if !found {
			t.Fatalf("missing symbol %q in changes: %#v", want, changes)
		}
	}
}

func TestBuildNextGuideSummary(t *testing.T) {
	body := `
		<div>getServerSideProps</div>
		<div>draftMode</div>
		<div>serverExternalPackages</div>
	`

	summary := buildNextGuideSummary(body)
	if summary == "" {
		t.Fatal("expected non-empty summary")
	}
	if !containsAnyFold(summary, "getserversideprops", "draftmode", "serverexternalpackages") {
		t.Fatalf("summary = %q, want extracted symbols", summary)
	}
}

func TestExtractUrllib3V2Changes(t *testing.T) {
	body := `
		AttributeError: module 'urllib3.connectionpool' has no attribute 'VerifiedHTTPSConnection'
		Note that the new name of this class is HTTPSConnection.
	`

	changes := extractUrllib3V2Changes(body)
	if len(changes) != 2 {
		t.Fatalf("len(changes) = %d, want 2 (%#v)", len(changes), changes)
	}

	want := map[string]string{
		"VerifiedHTTPSConnection": "urllib3.connection",
		"HTTPSConnection":         "urllib3.connection",
	}
	for _, change := range changes {
		importPath, ok := want[change.Symbol]
		if !ok {
			t.Fatalf("unexpected symbol: %#v", change)
		}
		if change.VersionTo != urllib3Version || change.ImportPath != importPath {
			t.Fatalf("unexpected change: %#v", change)
		}
	}
}
