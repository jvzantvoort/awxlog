package layout

import (
	"os"
	"path/filepath"
	"strconv"
)

// Placeholder folder names (FR-012a, spec edge cases).
const (
	NoOrganisation = "_no_organisation"
	NoProject      = "_no_project"
	Workflows      = "_workflows"
)

// OrgDir returns the folder name for an organisation ("" = none).
func OrgDir(org string) string {
	if org == "" {
		return NoOrganisation
	}
	return Sanitize(org)
}

// ProjectDir returns the folder name for the project level of a top-level run.
func ProjectDir(isWorkflow bool, project string) string {
	if isWorkflow {
		return Workflows
	}
	if project == "" {
		return NoProject
	}
	return Sanitize(project)
}

// TopDir is <root>/<server>/<org>/<project>/<topID>.
func TopDir(root, server, orgDir, projectDir string, topID int) string {
	return filepath.Join(root, server, orgDir, projectDir, strconv.Itoa(topID))
}

// RunDir is <top>/<id>.
func RunDir(top string, id int) string {
	return filepath.Join(top, strconv.Itoa(id))
}

// FindExisting returns the existing top folder of topID on server, so a
// renamed organisation/project never moves or duplicates data (R8).
func FindExisting(root, server string, topID int) (string, bool) {
	matches, _ := filepath.Glob(filepath.Join(globEscape(root), globEscape(server), "*", "*", strconv.Itoa(topID)))
	for _, m := range matches {
		if fi, err := os.Stat(m); err == nil && fi.IsDir() {
			return m, true
		}
	}
	return "", false
}

func globEscape(s string) string {
	out := make([]rune, 0, len(s))
	for _, r := range s {
		switch r {
		case '*', '?', '[', ']':
			out = append(out, '\\')
		}
		out = append(out, r)
	}
	return string(out)
}
