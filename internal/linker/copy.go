package linker

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/louloulibs/pipelink/internal/remote"
)

// CopyState describes a copy-mode target relative to its source.
type CopyState string

const (
	CopyAbsent  CopyState = "absent"    // no target yet
	CopySymlink CopyState = "symlink"   // target is a symlink (e.g. from an earlier symlink-mode link)
	CopyStale   CopyState = "stale"     // target is a regular file whose content differs
	CopyCurrent CopyState = "unchanged" // target is a regular file with the source's content
)

// SameContent reports whether two files have the same content: sizes first,
// then sha256.
func SameContent(a, b string) (bool, error) {
	ia, err := os.Stat(a)
	if err != nil {
		return false, err
	}
	ib, err := os.Stat(b)
	if err != nil {
		return false, err
	}
	if ia.Size() != ib.Size() {
		return false, nil
	}
	ha, err := remote.HashFile(a)
	if err != nil {
		return false, err
	}
	hb, err := remote.HashFile(b)
	if err != nil {
		return false, err
	}
	return ha == hb, nil
}

// CheckCopy says what state target is in relative to source, without
// changing anything. A target that is a directory or another non-regular
// file is an error: copy mode does not remove it.
func CheckCopy(source, target string) (CopyState, error) {
	info, err := os.Lstat(target)
	if os.IsNotExist(err) {
		return CopyAbsent, nil
	}
	if err != nil {
		return "", err
	}
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		return CopySymlink, nil
	case !info.Mode().IsRegular():
		return "", fmt.Errorf("target %s exists and is not a regular file", target)
	}
	same, err := SameContent(source, target)
	if err != nil {
		return "", err
	}
	if same {
		return CopyCurrent, nil
	}
	return CopyStale, nil
}

// CopyFile makes target a regular file with source's content and permission
// bits. If target already has that content it is left untouched (its mtime
// does not change) and copied is false. Otherwise source is written to a
// temporary file in target's directory and renamed over target, so readers
// never see a partial file; a symlink at target is replaced, not followed.
func CopyFile(source, target string) (copied bool, err error) {
	state, err := CheckCopy(source, target)
	if err != nil {
		return false, err
	}
	srcInfo, err := os.Stat(source)
	if err != nil {
		return false, err
	}
	if state == CopyCurrent {
		if info, err := os.Stat(target); err == nil && info.Mode().Perm() != srcInfo.Mode().Perm() {
			return false, os.Chmod(target, srcInfo.Mode().Perm()) // leaves mtime alone
		}
		return false, nil
	}

	in, err := os.Open(source)
	if err != nil {
		return false, err
	}
	defer in.Close()

	tmpf, err := os.CreateTemp(filepath.Dir(target), "."+filepath.Base(target)+".pipelink-*")
	if err != nil {
		return false, err
	}
	tmp := tmpf.Name()
	defer os.Remove(tmp) // no-op once renamed

	if _, err := io.Copy(tmpf, in); err != nil {
		tmpf.Close()
		return false, fmt.Errorf("copying %s: %w", source, err)
	}
	if err := tmpf.Chmod(srcInfo.Mode().Perm()); err != nil {
		tmpf.Close()
		return false, err
	}
	if err := tmpf.Close(); err != nil {
		return false, err
	}
	if err := os.Rename(tmp, target); err != nil {
		return false, fmt.Errorf("copying %s -> %s: %w", source, target, err)
	}
	return true, nil
}
