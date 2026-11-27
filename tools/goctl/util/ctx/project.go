package ctx

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

// NewProjectContext returns a ProjectContext described by the caller.
//
// Unlike Prepare, it neither reads go.mod nor creates one: the module is fully
// defined by moduleDir (its root directory) and modulePath (its import path).
// workDir is the directory the code is generated into, it must be moduleDir
// itself or a directory inside it.
func NewProjectContext(workDir, moduleDir, modulePath string) (*ProjectContext, error) {
	if len(modulePath) == 0 {
		return nil, errors.New("the module path is empty")
	}

	dir, err := pathx.ResolvePath(moduleDir)
	if err != nil {
		return nil, err
	}

	wd, err := pathx.ResolvePath(workDir)
	if err != nil {
		return nil, err
	}

	if wd != dir && !strings.HasPrefix(wd, dir+string(filepath.Separator)) {
		return nil, fmt.Errorf("the work directory %s is not inside the module directory %s",
			workDir, moduleDir)
	}

	return &ProjectContext{
		WorkDir: wd,
		Name:    filepath.Base(dir),
		Path:    modulePath,
		Dir:     dir,
	}, nil
}
