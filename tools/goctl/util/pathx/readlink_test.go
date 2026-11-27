//go:build linux || darwin || freebsd

package pathx

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestReadLinkRelativeTarget(t *testing.T) {
	root := t.TempDir()
	target := filepath.Join(root, "real", "project")
	if !assert.NoError(t, os.MkdirAll(target, 0o755)) {
		return
	}

	// the link points to a relative path, like /tmp -> private/tmp on macOS.
	link := filepath.Join(root, "link")
	if !assert.NoError(t, os.Symlink(filepath.Join("real", "project"), link)) {
		return
	}

	got, err := ReadLink(link)

	if !assert.NoError(t, err) {
		return
	}

	want, err := ReadLink(target)
	assert.NoError(t, err)
	assert.Equal(t, want, got)
	// the result must be a real directory, not a path relative to the working directory.
	_, err = os.Stat(got)
	assert.NoError(t, err)
}

func TestReadLinkMissingPathKeepsName(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "not", "created", "yet")

	got, err := ReadLink(missing)

	assert.NoError(t, err)
	abs, err := filepath.Abs(missing)
	assert.NoError(t, err)
	assert.Equal(t, abs, got)
}
