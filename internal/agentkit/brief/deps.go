package brief

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var (
	goRequire = regexp.MustCompile(`(?m)^\s*(?:require\s+)?([a-z0-9.-]+\.[a-z]+/\S+)\s+v\S+(.*)$`)
	pyRequire = regexp.MustCompile(`(?m)^[A-Za-z][A-Za-z0-9._-]*`)
)

// Dependencies lists the direct dependencies the manifest files in dirs
// name, sorted. Pure file reads.
func Dependencies(dirs []string) []string {
	seen := map[string]bool{}
	for _, d := range dirs {
		if data, err := os.ReadFile(filepath.Join(d, "go.mod")); err == nil {
			for _, m := range goRequire.FindAllStringSubmatch(string(data), -1) {
				if !strings.Contains(m[2], "// indirect") {
					seen[m[1]] = true
				}
			}
		}
		if data, err := os.ReadFile(filepath.Join(d, "package.json")); err == nil {
			var pj struct {
				Deps    map[string]string `json:"dependencies"`
				DevDeps map[string]string `json:"devDependencies"`
			}
			if json.Unmarshal(data, &pj) == nil {
				for n := range pj.Deps {
					seen[n] = true
				}
				for n := range pj.DevDeps {
					seen[n] = true
				}
			}
		}
		if data, err := os.ReadFile(filepath.Join(d, "requirements.txt")); err == nil {
			for _, m := range pyRequire.FindAllString(string(data), -1) {
				seen[m] = true
			}
		}
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}
