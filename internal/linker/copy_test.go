package linker

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func write(t *testing.T, p, content string, perm os.FileMode) {
	t.Helper()
	if err := os.WriteFile(p, []byte(content), perm); err != nil {
		t.Fatal(err)
	}
}

func TestSameContent(t *testing.T) {
	dir := t.TempDir()
	a := filepath.Join(dir, "a")
	write(t, a, "hello", 0644)

	tests := []struct {
		name, content string
		want          bool
	}{
		{"equal", "hello", true},
		{"different size", "hello world", false},
		{"same size, different hash", "jello", false},
	}
	for _, tt := range tests {
		b := filepath.Join(dir, tt.name)
		write(t, b, tt.content, 0644)
		got, err := SameContent(a, b)
		if err != nil {
			t.Fatalf("%s: %v", tt.name, err)
		}
		if got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestCheckCopy(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.pdf")
	write(t, src, "figure", 0644)

	tgt := filepath.Join(dir, "tgt.pdf")
	if s, err := CheckCopy(src, tgt); err != nil || s != CopyAbsent {
		t.Errorf("absent target: got %q, %v", s, err)
	}
	os.Symlink(src, tgt)
	if s, err := CheckCopy(src, tgt); err != nil || s != CopySymlink {
		t.Errorf("symlink target: got %q, %v", s, err)
	}
	os.Remove(tgt)
	write(t, tgt, "figure", 0644)
	if s, err := CheckCopy(src, tgt); err != nil || s != CopyCurrent {
		t.Errorf("identical target: got %q, %v", s, err)
	}
	write(t, tgt, "edited", 0644)
	if s, err := CheckCopy(src, tgt); err != nil || s != CopyStale {
		t.Errorf("edited target: got %q, %v", s, err)
	}

	d := filepath.Join(dir, "adir")
	os.Mkdir(d, 0755)
	if _, err := CheckCopy(src, d); err == nil {
		t.Error("expected an error when the target is a directory")
	}
}

func TestCopyFile(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.sh")
	tgt := filepath.Join(dir, "out", "tgt.sh")
	os.Mkdir(filepath.Dir(tgt), 0755)
	write(t, src, "v1", 0755)

	copied, err := CopyFile(src, tgt)
	if err != nil || !copied {
		t.Fatalf("first copy: copied=%v err=%v", copied, err)
	}
	info, err := os.Lstat(tgt)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("target is not a regular file: %v", err)
	}
	if info.Mode().Perm() != 0755 {
		t.Errorf("mode = %v, want 0755", info.Mode().Perm())
	}
	if b, _ := os.ReadFile(tgt); string(b) != "v1" {
		t.Errorf("content = %q", b)
	}

	// identical content: untouched, mtime preserved
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	os.Chtimes(tgt, old, old)
	copied, err = CopyFile(src, tgt)
	if err != nil || copied {
		t.Fatalf("second copy: copied=%v err=%v", copied, err)
	}
	if info, _ := os.Stat(tgt); !info.ModTime().Equal(old) {
		t.Errorf("mtime changed: %v, want %v", info.ModTime(), old)
	}

	// changed source: target updated
	write(t, src, "v2 longer", 0755)
	if copied, err = CopyFile(src, tgt); err != nil || !copied {
		t.Fatalf("update: copied=%v err=%v", copied, err)
	}
	if b, _ := os.ReadFile(tgt); string(b) != "v2 longer" {
		t.Errorf("content after update = %q", b)
	}

	// no temporary files left behind
	if ents, _ := os.ReadDir(filepath.Dir(tgt)); len(ents) != 1 {
		t.Errorf("expected only the target in its directory, got %d entries", len(ents))
	}
}

func TestCopyFile_ReplacesSymlink(t *testing.T) {
	dir := t.TempDir()
	src := filepath.Join(dir, "src.txt")
	tgt := filepath.Join(dir, "tgt.txt")
	write(t, src, "data", 0644)
	os.Symlink(src, tgt)

	if copied, err := CopyFile(src, tgt); err != nil || !copied {
		t.Fatalf("copied=%v err=%v", copied, err)
	}
	info, _ := os.Lstat(tgt)
	if !info.Mode().IsRegular() {
		t.Error("symlink was not replaced by a regular file")
	}
	if b, _ := os.ReadFile(src); string(b) != "data" {
		t.Errorf("source was modified through the symlink: %q", b)
	}
}
