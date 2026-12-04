// Package store writes run folders safely: atomic files, the awxlog.pending
// token and per-folder locks (R9, R10).
package store

import (
	"bytes"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
)

// WriteStreamAtomic copies r into path via <path>.tmp + fsync + rename, so a
// partially written file is never visible under its final name.
func WriteStreamAtomic(path string, r io.Reader) (int64, error) {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return 0, err
	}
	tmp := path + ".tmp"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
	if err != nil {
		return 0, err
	}
	n, err := io.Copy(f, r)
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err == nil {
		err = os.Rename(tmp, path)
	}
	if err != nil {
		_ = os.Remove(tmp)
		return n, err
	}
	return n, nil
}

// WriteFileAtomic writes data atomically.
func WriteFileAtomic(path string, data []byte) error {
	_, err := WriteStreamAtomic(path, bytes.NewReader(data))
	return err
}

// WriteJSONAtomic writes v as indented JSON atomically.
func WriteJSONAtomic(path string, v any) error {
	var b []byte
	var err error
	if raw, ok := v.(json.RawMessage); ok {
		var buf bytes.Buffer
		if err = json.Indent(&buf, raw, "", "  "); err != nil {
			return err
		}
		b = buf.Bytes()
	} else if b, err = json.MarshalIndent(v, "", "  "); err != nil {
		return err
	}
	return WriteFileAtomic(path, append(b, '\n'))
}

// Exists reports whether path exists.
func Exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
