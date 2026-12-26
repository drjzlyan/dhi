package sandbox

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrMoved says a checked path changed before it was opened.
var ErrMoved = errors.New("the path changed after it was checked; try again")

// A Spot is a checked place: Rel holds no links and lies in Root. Its
// methods walk to it one folder at a time and refuse a link anywhere, so an
// agent that swaps a folder while DHI works cannot send it elsewhere
// (ADR-0056).
type Spot struct{ Root, Rel string }

// Abs is the spot's absolute path.
func (s Spot) Abs() string { return filepath.Join(s.Root, s.Rel) }

// parent opens the folder holding the spot. mk makes missing folders.
func (s Spot) parent(mk bool) (*os.Root, string, error) {
	dir, name := filepath.Split(filepath.Clean(s.Rel))
	r, err := os.OpenRoot(s.Root)
	if err != nil {
		return nil, "", err
	}
	for _, c := range strings.Split(filepath.Clean(dir), string(filepath.Separator)) {
		if c == "" || c == "." {
			continue
		}
		next, err := step(r, c, mk)
		_ = r.Close()
		if err != nil {
			return nil, "", err
		}
		r = next
	}
	return r, name, nil
}

// step opens the folder c in r, and proves it is the one Lstat saw.
func step(r *os.Root, c string, mk bool) (*os.Root, error) {
	fi, err := r.Lstat(c)
	if errors.Is(err, fs.ErrNotExist) && mk {
		if err := r.Mkdir(c, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, err
		}
		fi, err = r.Lstat(c)
	}
	if err != nil {
		return nil, err
	}
	if fi.Mode()&os.ModeSymlink != 0 {
		return nil, ErrMoved
	}
	next, err := r.OpenRoot(c)
	if err != nil {
		return nil, err
	}
	if got, err := next.Stat("."); err != nil || !os.SameFile(fi, got) {
		_ = next.Close()
		return nil, ErrMoved
	}
	return next, nil
}

// open opens the regular file at the spot.
func (s Spot) open(flag int) (*os.File, os.FileInfo, error) {
	r, name, err := s.parent(false)
	if err != nil {
		return nil, nil, err
	}
	defer func() { _ = r.Close() }()
	fi, err := r.Lstat(name)
	switch {
	case err != nil:
		return nil, nil, err
	case fi.Mode()&os.ModeSymlink != 0:
		return nil, nil, ErrMoved
	case fi.IsDir():
		return nil, nil, fmt.Errorf("%s is a directory", name)
	case !fi.Mode().IsRegular():
		return nil, nil, fmt.Errorf("%s is not a regular file", name)
	}
	f, err := r.OpenFile(name, flag, 0)
	if err != nil {
		return nil, nil, err
	}
	got, err := f.Stat()
	if err != nil || !os.SameFile(fi, got) {
		_ = f.Close()
		return nil, nil, ErrMoved
	}
	return f, got, nil
}

// ReadFile reads the file, refusing one over limit bytes.
func (s Spot) ReadFile(limit int64) ([]byte, error) {
	f, fi, err := s.open(os.O_RDONLY)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	if fi.Size() > limit {
		return nil, fmt.Errorf("%d bytes is over the %d-byte read cap; use workspace_search", fi.Size(), limit)
	}
	return io.ReadAll(io.LimitReader(f, limit+1))
}

// WriteFile replaces the file's content, or makes the file and its folders.
func (s Spot) WriteFile(data []byte, perm os.FileMode) error {
	f, _, err := s.open(os.O_WRONLY)
	if errors.Is(err, fs.ErrNotExist) {
		var r *os.Root
		var name string
		if r, name, err = s.parent(true); err != nil {
			return err
		}
		defer func() { _ = r.Close() }()
		// O_EXCL: a link that appeared meanwhile is an error, not a target.
		f, err = r.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	}
	if err != nil {
		return err
	}
	if err = f.Truncate(0); err == nil {
		_, err = f.Write(data)
	}
	return errors.Join(err, f.Close())
}

// ReadDir lists the folder.
func (s Spot) ReadDir() ([]os.DirEntry, error) {
	r, err := os.OpenRoot(s.Root)
	if err == nil && filepath.Clean(s.Rel) != "." {
		_ = r.Close()
		var name string
		if r, name, err = s.parent(false); err == nil {
			up := r
			r, err = step(up, name, false)
			_ = up.Close()
		}
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = r.Close() }()
	return fs.ReadDir(r.FS(), ".")
}
