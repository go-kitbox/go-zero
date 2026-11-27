package workspace

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// moduleLineRegexp matches the module line of go.mod:
// the prefix, the module path, which may be quoted, and the rest of the line.
var moduleLineRegexp = regexp.MustCompile(`^(\s*module\s+)("[^"]*"|\S+)(.*)$`)

// goMod is the go.mod of a module root directory.
type goMod struct {
	// Path is the location of the file, for messages.
	Path string
	// Old is the module path the file declares.
	Old string
	// lines is the content of the file, moduleLine the index of the module line.
	lines      []string
	moduleLine int
}

// loadGoMod reads the go.mod of dir. It returns nil when there is no go.mod:
// go.mod is never created.
func loadGoMod(dir string) (*goMod, error) {
	path := filepath.Join(dir, "go.mod")
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}

	gm := &goMod{
		Path:       path,
		lines:      strings.Split(string(content), "\n"),
		moduleLine: -1,
	}
	for i, line := range gm.lines {
		m := moduleLineRegexp.FindStringSubmatchIndex(line)
		if m == nil {
			continue
		}
		gm.moduleLine = i
		gm.Old = strings.Trim(line[m[4]:m[5]], `"`)
		return gm, nil
	}

	return nil, fmt.Errorf("%s has no module line", path)
}

// changed reports whether the module line has to be rewritten.
func (g *goMod) changed(modulePath string) bool {
	return g != nil && g.Old != modulePath
}

// rewrite replaces the module path of the module line, the rest of the file is kept.
func (g *goMod) rewrite(modulePath string) error {
	line := g.lines[g.moduleLine]
	m := moduleLineRegexp.FindStringSubmatchIndex(line)
	if m == nil {
		return fmt.Errorf("%s has no module line", g.Path)
	}

	// m[4]:m[5] is the module path, m[2]:m[3] is the "module" keyword and the
	// spaces after it. A quoted module path stays quoted.
	value := modulePath
	if strings.HasPrefix(line[m[4]:m[5]], `"`) {
		value = `"` + modulePath + `"`
	}

	info, err := os.Stat(g.Path)
	if err != nil {
		return err
	}
	g.lines[g.moduleLine] = line[:m[4]] + value + line[m[5]:]
	return os.WriteFile(g.Path, []byte(strings.Join(g.lines, "\n")), info.Mode().Perm())
}
