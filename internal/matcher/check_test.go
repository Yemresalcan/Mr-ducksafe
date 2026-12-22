package matcher

import (
	"strings"
	"testing"
)

func TestCheck_EmbeddedMappingsAreValid(t *testing.T) {
	cpes, problems := Check(EmbeddedMappings())
	if len(problems) > 0 {
		t.Errorf("problems:\n%s", strings.Join(problems, "\n"))
	}
	if len(cpes) < 45 {
		t.Errorf("cpes = %d", len(cpes))
	}
}

func TestCheck_FindsMistakes(t *testing.T) {
	const good = `mappings:
  - registry_name_pattern: "^App.*"
    publisher: "V"
    identifier: {type: cpe, value: "cpe:2.3:a:v:app"}
    version_normalize: semver
    version_from_name: "(\\d+)"
    winget_id: "V.App"
    update_url: "https://example.com/"
`
	if _, p := Check([]byte(good)); len(p) != 0 {
		t.Fatalf("valid entry rejected: %v", p)
	}
	for _, tc := range []struct{ name, old, new, want string }{
		{"misspelled field", "winget_id", "wingetid", "wingetid"},
		{"bad regex", "^App.*", "^App(", "registry_name_pattern"},
		{"unanchored pattern", "^App.*", "App.*", "start with ^"},
		{"no group", `(\\d+)`, `\\d+`, "exactly one"},
		{"bad cpe", "cpe:2.3:a:v:app", "cpe:/a:v:app", "cpe:2.3:a"},
		{"bad winget id", "V.App", "V App", "winget_id"},
		{"http link", "https://", "http://", "https"},
		{"bad scheme", "semver", "semverr", "version_normalize"},
	} {
		_, p := Check([]byte(strings.Replace(good, tc.old, tc.new, 1)))
		if len(p) != 1 || !strings.Contains(p[0], tc.want) {
			t.Errorf("%s: problems = %v, want one about %q", tc.name, p, tc.want)
		}
	}
	entry := strings.TrimPrefix(good, "mappings:\n")
	if _, p := Check([]byte(good + entry)); len(p) != 1 || !strings.Contains(p[0], "duplicate") {
		t.Errorf("duplicate: %v", p)
	}
}
