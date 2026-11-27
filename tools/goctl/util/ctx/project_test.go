package ctx

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/zeromicro/go-zero/tools/goctl/util/pathx"
)

func TestNewProjectContext(t *testing.T) {
	const modulePath = "github.com/myorg/api-main"

	t.Run("work dir is the module dir", func(t *testing.T) {
		moduleDir := t.TempDir()

		projectCtx, err := NewProjectContext(moduleDir, moduleDir, modulePath)

		assert.NoError(t, err)
		assert.Equal(t, modulePath, projectCtx.Path)
		assert.Equal(t, filepath.Base(moduleDir), projectCtx.Name)
		assert.Equal(t, projectCtx.Dir, projectCtx.WorkDir)
	})

	t.Run("work dir is inside the module dir", func(t *testing.T) {
		moduleDir := t.TempDir()

		projectCtx, err := NewProjectContext(filepath.Join(moduleDir, "greet"), moduleDir, modulePath)

		assert.NoError(t, err)
		rel, err := filepath.Rel(projectCtx.Dir, projectCtx.WorkDir)
		assert.NoError(t, err)
		assert.Equal(t, "greet", rel)
	})

	t.Run("symbolic links are resolved even if the dirs do not exist", func(t *testing.T) {
		moduleDir := filepath.Join(t.TempDir(), "api", "api-app")

		projectCtx, err := NewProjectContext(filepath.Join(moduleDir, "main"), moduleDir, modulePath)

		if !assert.NoError(t, err) {
			return
		}
		// package paths are computed by trimming ctx.Dir and ctx.WorkDir as strings,
		// so they must match what pathx.ReadLink returns once the dirs exist.
		parent, err := pathx.ReadLink(filepath.Dir(moduleDir))
		assert.NoError(t, err)
		assert.Equal(t, filepath.Join(parent, "api-app"), projectCtx.Dir)
		assert.Equal(t, filepath.Join(projectCtx.Dir, "main"), projectCtx.WorkDir)
	})

	t.Run("work dir is outside the module dir", func(t *testing.T) {
		_, err := NewProjectContext(t.TempDir(), t.TempDir(), modulePath)

		assert.Error(t, err)
	})

	t.Run("module dir with the same prefix only", func(t *testing.T) {
		root := t.TempDir()

		_, err := NewProjectContext(filepath.Join(root, "api-other"), filepath.Join(root, "api"), modulePath)

		assert.Error(t, err)
	})

	t.Run("empty module path", func(t *testing.T) {
		_, err := NewProjectContext(t.TempDir(), t.TempDir(), "")

		assert.Error(t, err)
	})

	t.Run("empty module dir", func(t *testing.T) {
		_, err := NewProjectContext(t.TempDir(), "", modulePath)

		assert.Error(t, err)
	})

	t.Run("empty work dir", func(t *testing.T) {
		_, err := NewProjectContext("", t.TempDir(), modulePath)

		assert.Error(t, err)
	})
}
