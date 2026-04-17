package app

import "testing"

func TestVersionAppliesToSource(t *testing.T) {
	tests := []struct {
		name        string
		source      string
		versionFrom string
		wantApplies bool
	}{
		{name: "older source matches newer baseline", source: "12.2.1", versionFrom: "14.2.3", wantApplies: true},
		{name: "newer source does not match older baseline", source: "14.2.4", versionFrom: "14.2.3", wantApplies: false},
		{name: "missing version data falls back to apply", source: "", versionFrom: "14.2.3", wantApplies: true},
		{name: "missing baseline falls back to apply", source: "12.2.1", versionFrom: "", wantApplies: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := versionAppliesToSource(tt.source, tt.versionFrom); got != tt.wantApplies {
				t.Fatalf("versionAppliesToSource(%q, %q) = %v, want %v", tt.source, tt.versionFrom, got, tt.wantApplies)
			}
		})
	}
}

func TestUpgradeableVersionsForDep(t *testing.T) {
	dep := DetectedDep{
		DeclaredRange:     "12.2.1",
		AvailableVersions: []string{"15.0.0", "14.2.3", "12.0.0"},
	}

	got := upgradeableVersionsForDep(dep.AvailableVersions, dep.DeclaredRange)
	want := []string{"15.0.0", "14.2.3"}

	if len(got) != len(want) {
		t.Fatalf("len(got) = %d, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("got[%d] = %q, want %q (all = %v)", i, got[i], want[i], got)
		}
	}
}

func TestDedupeImpactRows(t *testing.T) {
	rows := []ImpactRow{
		{
			File:       "www/src/pages/en/usage/next-js.md",
			Line:       31,
			Symbol:     "getServerSideProps",
			ChangeType: "removed",
			Detail:     "Pages Router server-side data fetching remains a breaking-change touchpoint in the Next 15 upgrade guide.",
			GitHubURL:  "https://github.com/t3-oss/create-t3-app/blob/sha/www/src/pages/en/usage/next-js.md#L31",
		},
		{
			File:       "www/src/pages/en/usage/next-js.md",
			Line:       31,
			Symbol:     "getServerSideProps",
			ChangeType: "removed",
			Detail:     "Pages Router server-side data fetching remains a breaking-change touchpoint in the Next 15 upgrade guide.",
			GitHubURL:  "https://github.com/t3-oss/create-t3-app/blob/sha/www/src/pages/en/usage/next-js.md#L31",
		},
		{
			File:       "www/src/pages/en/usage/next-js.md",
			Line:       44,
			Symbol:     "unstable_cache",
			ChangeType: "changed",
			Detail:     "Caching semantics changed in 15.0.0.",
			GitHubURL:  "https://github.com/t3-oss/create-t3-app/blob/sha/www/src/pages/en/usage/next-js.md#L44",
		},
	}

	got := dedupeImpactRows(rows)
	if len(got) != 2 {
		t.Fatalf("len(got) = %d, want 2 (%#v)", len(got), got)
	}
	if got[0].Line != 31 || got[1].Line != 44 {
		t.Fatalf("unexpected rows after dedupe: %#v", got)
	}
}
