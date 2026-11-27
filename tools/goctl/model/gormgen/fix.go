package gormgen

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

const (
	// genSuffix is the suffix of the files gorm gen writes for each table,
	// in the directory of the models as well as in the one of the queries.
	genSuffix = ".gen.go"
	// queryEntryFile is the entry file of the query package, it is not written per table.
	queryEntryFile = "gen.go"
)

// FixModelImport makes every query file using the model package import it by want,
// the import path of the model package.
//
// gorm gen relies on go list for this import path: when it finds another path
// the import is wrong, when it cannot find it, for example because the module is
// not in the go workspace, the import is missing while the code uses the package.
// The import path is enforced from the module path instead.
// It returns how many wrong imports were corrected and how many were added.
func FixModelImport(queryDir, modelPkg, want string) (fixed, inserted int, err error) {
	entries, err := os.ReadDir(queryDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, 0, nil
		}
		return 0, 0, fmt.Errorf("reading %s: %w", queryDir, err)
	}

	refs := regexp.MustCompile(`\b` + regexp.QuoteMeta(modelPkg) + `\.`)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") {
			continue
		}

		path := filepath.Join(queryDir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			return fixed, inserted, err
		}
		// the entry file of the query package does not use the model package
		if !refs.Match(data) {
			continue
		}

		lines := strings.Split(string(data), "\n")
		// lastImport is the line of the last import, found tells whether one of them is the model package
		lastImport, found := -1, false
		changed := false
		for i, line := range lines {
			p := strings.TrimSpace(line)
			if !strings.HasPrefix(p, `"`) {
				continue
			}

			lastImport = i
			p = strings.Trim(p, `"`)
			if p != modelPkg && !strings.HasSuffix(p, "/"+modelPkg) {
				continue
			}

			found = true
			if p != want {
				lines[i] = "\t\"" + want + "\""
				changed = true
				fixed++
			}
		}
		if !found {
			if lastImport < 0 {
				return fixed, inserted, fmt.Errorf(
					"%s has no import block, the import of the %s package cannot be added", path, modelPkg)
			}

			// after the existing imports, an empty line makes it a group of its own
			lines = append(lines[:lastImport+1],
				append([]string{"", "\t\"" + want + "\""}, lines[lastImport+1:]...)...)
			changed = true
			inserted++
		}

		if changed {
			if err := os.WriteFile(path, []byte(strings.Join(lines, "\n")), entry.Type().Perm()); err != nil {
				return fixed, inserted, err
			}
		}
	}

	return fixed, inserted, nil
}

// StaleFiles returns the generated files of dir whose table is not in keep,
// the files of tables that were renamed or dropped. The entry file of the
// query package is never stale. keep holds the lower-cased names of the
// generated tables.
func StaleFiles(dir string, keep map[string]bool) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}

	var stale []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, genSuffix) || name == queryEntryFile {
			continue
		}
		if !keep[strings.ToLower(strings.TrimSuffix(name, genSuffix))] {
			stale = append(stale, filepath.Join(dir, name))
		}
	}
	return stale
}

// MissingRequires returns the modules the generated code needs and that the
// go.mod of dir does not declare. Nothing is returned when there is no go.mod.
func MissingRequires(dir string) []string {
	data, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if err != nil {
		return nil
	}

	var missing []string
	for _, module := range requiredModules {
		declared := regexp.MustCompile(`(?m)^\s*` + regexp.QuoteMeta(module) + `\s+v`)
		if !declared.Match(data) {
			missing = append(missing, module)
		}
	}
	return missing
}
