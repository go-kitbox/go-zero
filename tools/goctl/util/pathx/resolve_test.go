package pathx

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestResolvePath(t *testing.T) {
	t.Run("existing dir", func(t *testing.T) {
		dir := t.TempDir()

		got, err := ResolvePath(dir)

		assert.NoError(t, err)
		want, err := ReadLink(dir)
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("missing dirs keep their order", func(t *testing.T) {
		root := t.TempDir()
		dir := filepath.Join(root, "api", "api-app", "greet")

		got, err := ResolvePath(dir)

		if !assert.NoError(t, err) {
			return
		}
		// resolved from the nearest existing parent, the temp dir itself.
		parent, err := ReadLink(root)
		assert.NoError(t, err)
		assert.Equal(t, filepath.Join(parent, "api", "api-app", "greet"), got)
		assert.DirExists(t, parent)
	})

	t.Run("relative dir", func(t *testing.T) {
		got, err := ResolvePath(".")

		assert.NoError(t, err)
		wd, err := os.Getwd()
		assert.NoError(t, err)
		want, err := ReadLink(wd)
		assert.NoError(t, err)
		assert.Equal(t, want, got)
	})

	t.Run("empty dir", func(t *testing.T) {
		_, err := ResolvePath("")

		assert.Error(t, err)
	})
}
