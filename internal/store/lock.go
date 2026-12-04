package store

import (
	"os"
	"path/filepath"

	"github.com/gofrs/flock"
)

// LockFile is the per-folder lock name (data-model.md RunFolder).
const LockFile = ".awxlog.lock"

// TryLock takes a non-blocking exclusive lock on dir. ok=false means another
// awxlog process holds it.
func TryLock(dir string) (unlock func(), ok bool, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, false, err
	}
	fl := flock.New(filepath.Join(dir, LockFile))
	ok, err = fl.TryLock()
	if err != nil || !ok {
		return nil, ok, err
	}
	return func() { _ = fl.Unlock() }, true, nil
}
