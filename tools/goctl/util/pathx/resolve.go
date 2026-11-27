package pathx

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// ResolvePath returns the absolute path of dir with symbolic links resolved,
// the same way ReadLink does.
//
// Directories that do not exist yet are resolved starting from their nearest
// existing parent, so the result does not change once the directory is created.
func ResolvePath(dir string) (string, error) {
	if len(dir) == 0 {
		return "", errors.New("the directory is empty")
	}

	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", err
	}

	var segments []string
	cur := abs
	for {
		if _, err := os.Lstat(cur); err == nil {
			resolved, err := ReadLink(cur)
			if err != nil {
				return "", err
			}

			// segments were collected from the deepest directory up, append them in reverse.
			for _, segment := range slices.Backward(segments) {
				resolved = filepath.Join(resolved, segment)
			}

			return resolved, nil
		}

		parent := filepath.Dir(cur)
		if parent == cur {
			return abs, nil
		}

		segments = append(segments, filepath.Base(cur))
		cur = parent
	}
}
