package matcher

import (
	"bytes"
	"fmt"
	"net/url"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

var (
	cpeRe    = regexp.MustCompile(`^cpe:2\.3:a:[^:\s]+:[^:\s]+$`)
	wingetRe = regexp.MustCompile(`^[^\s.]+(\.[^\s.]+)+$`)
)

// Check validates a mappings file. It returns the distinct CPEs in it and a
// description of every problem found.
func Check(data []byte) (cpes, problems []string) {
	var f mappingFile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true) // a misspelled field must not be ignored silently
	if err := dec.Decode(&f); err != nil {
		return nil, []string{err.Error()}
	}
	if len(f.Mappings) == 0 {
		return nil, []string{"no mappings found"}
	}
	seenCPE, seenName := map[string]bool{}, map[string]bool{}
	for i, e := range f.Mappings {
		name := e.RegistryName + e.RegistryNamePattern
		bad := func(format string, args ...any) {
			problems = append(problems, fmt.Sprintf("#%d %q: ", i+1, name)+fmt.Sprintf(format, args...))
		}
		if (e.RegistryName == "") == (e.RegistryNamePattern == "") {
			bad("set exactly one of registry_name and registry_name_pattern")
		}
		if k := strings.ToLower(name); seenName[k] {
			bad("duplicate name")
		} else {
			seenName[k] = true
		}
		if _, err := regexp.Compile(e.RegistryNamePattern); err != nil {
			bad("registry_name_pattern: %v", err)
		} else if p := e.RegistryNamePattern; p != "" && !strings.HasPrefix(p, "^") {
			bad("registry_name_pattern must start with ^")
		}
		if re, err := regexp.Compile(e.VersionFromName); err != nil {
			bad("version_from_name: %v", err)
		} else if e.VersionFromName != "" && re.NumSubexp() != 1 {
			bad("version_from_name needs exactly one ( ) group")
		}
		if e.Publisher == "" {
			bad("publisher is missing")
		}
		switch VersionScheme(e.VersionNormalize) {
		case SchemeSemver, SchemeFour, SchemeCalver:
		default:
			bad("version_normalize must be semver, fourpart or calver")
		}
		switch cpe := e.Identifier.Value; {
		case e.Identifier.Type != string(IdentifierTypeCPE):
			bad("identifier type must be cpe")
		case !cpeRe.MatchString(cpe):
			bad("identifier value must look like cpe:2.3:a:vendor:product, got %q", cpe)
		case !seenCPE[cpe]:
			seenCPE[cpe] = true
			cpes = append(cpes, cpe)
		}
		if e.WingetID != "" && !wingetRe.MatchString(e.WingetID) {
			bad("winget_id must look like Vendor.Product, got %q", e.WingetID)
		}
		if u, err := url.Parse(e.UpdateURL); e.UpdateURL != "" && (err != nil || u.Scheme != "https" || u.Host == "") {
			bad("update_url must be an https address")
		}
	}
	return cpes, problems
}
