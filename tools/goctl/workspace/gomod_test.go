package workspace

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGoModRewrite(t *testing.T) {
	const module = "example.com/api-main"

	t.Run("plain module line", func(t *testing.T) {
		dir := writeGoMod(t, "module old.example.com/api\n\ngo 1.25\n\nrequire github.com/zeromicro/go-zero v1.11.0\n")

		assertRewritten(t, dir, module,
			"module "+module+"\n\ngo 1.25\n\nrequire github.com/zeromicro/go-zero v1.11.0\n")
	})

	t.Run("quoted module path with a comment", func(t *testing.T) {
		dir := writeGoMod(t, "module \"old.example.com/api\" // keep the comment\n\ngo 1.25\n")

		assertRewritten(t, dir, module,
			"module \""+module+"\" // keep the comment\n\ngo 1.25\n")
	})

	t.Run("the module path is not the first line", func(t *testing.T) {
		dir := writeGoMod(t, "// a comment mentioning module old\n\nmodule old.example.com/api\n")

		assertRewritten(t, dir, module, "// a comment mentioning module old\n\nmodule "+module+"\n")
	})

	t.Run("the module path is already the wanted one", func(t *testing.T) {
		dir := writeGoMod(t, "module "+module+"\n\ngo 1.25 // keep\n")

		goMod, err := loadGoMod(dir)

		if assert.NoError(t, err) {
			assert.Equal(t, module, goMod.Old)
			// nothing to do, so the file is not touched at all.
			assert.False(t, goMod.changed(module))
		}
		content, err := os.ReadFile(filepath.Join(dir, "go.mod"))
		if assert.NoError(t, err) {
			assert.Equal(t, "module "+module+"\n\ngo 1.25 // keep\n", string(content))
		}
	})

	t.Run("the module path is the prefix of another one", func(t *testing.T) {
		dir := writeGoMod(t, "module "+module+"-other\n")

		assertRewritten(t, dir, module, "module "+module+"\n")
	})

	t.Run("the file mode is kept", func(t *testing.T) {
		dir := t.TempDir()
		path := filepath.Join(dir, "go.mod")
		require.NoError(t, os.WriteFile(path, []byte("module old\n"), 0o640))

		goMod, err := loadGoMod(dir)
		require.NoError(t, err)
		require.True(t, goMod.changed(module))
		require.NoError(t, goMod.rewrite(module))

		info, err := os.Stat(path)
		if assert.NoError(t, err) {
			assert.Equal(t, os.FileMode(0o640), info.Mode().Perm())
		}
	})
}

func TestGoModMissing(t *testing.T) {
	dir := t.TempDir()

	goMod, err := loadGoMod(dir)

	// go.mod is never created.
	assert.NoError(t, err)
	assert.Nil(t, goMod)
	assert.False(t, goMod.changed("example.com/api-main"))
	assert.NoFileExists(t, filepath.Join(dir, "go.mod"))
}

func TestGoModWithoutModuleLine(t *testing.T) {
	dir := writeGoMod(t, "// module commented out\n\ngo 1.25\n")

	_, err := loadGoMod(dir)

	assert.ErrorContains(t, err, "has no module line")
}

// writeGoMod writes a go.mod into a fresh directory and returns the directory.
func writeGoMod(t *testing.T, content string) string {
	t.Helper()

	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "go.mod"), []byte(content), 0o644))
	return dir
}

// assertRewritten checks that the module line of the go.mod in dir is rewritten
// to module, and that the file ends up with exactly the wanted content.
func assertRewritten(t *testing.T, dir, module, want string) {
	t.Helper()

	goMod, err := loadGoMod(dir)
	require.NoError(t, err)
	if !assert.True(t, goMod.changed(module), "the module line differs from %q", module) {
		return
	}

	require.NoError(t, goMod.rewrite(module))

	content, err := os.ReadFile(filepath.Join(dir, "go.mod"))
	if assert.NoError(t, err) {
		assert.Equal(t, want, string(content))
	}

	// once rewritten there is nothing left to do.
	goMod, err = loadGoMod(dir)
	assert.NoError(t, err)
	assert.False(t, goMod.changed(module))
}
