//go:build integration

package main

import (
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/louloulibs/pipelink/internal/config"
)

func TestIntegration_LinkCommand(t *testing.T) {
	// Build the binary
	binPath := filepath.Join(t.TempDir(), "pipelink")
	build := exec.Command("go", "build", "-o", binPath, ".")
	build.Dir = "."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %s\n%s", err, out)
	}

	// Set up temp directories
	tmpDir := t.TempDir()
	srcDir := filepath.Join(tmpDir, "src")
	tgtDir := filepath.Join(tmpDir, "tgt")
	os.MkdirAll(srcDir, 0755)
	os.MkdirAll(filepath.Join(srcDir, "subdir"), 0755)

	// Create source files
	os.WriteFile(filepath.Join(srcDir, "data.csv"), []byte("single"), 0644)
	os.WriteFile(filepath.Join(srcDir, "a.csv"), []byte("multi-a"), 0644)
	os.WriteFile(filepath.Join(srcDir, "b.csv"), []byte("multi-b"), 0644)
	os.WriteFile(filepath.Join(srcDir, "subdir", "inside.txt"), []byte("dir"), 0644)

	// Read and rewrite the test TOML with actual paths
	tomlBytes, _ := os.ReadFile("testdata/basic.toml")
	tomlStr := string(tomlBytes)
	tomlStr = strings.ReplaceAll(tomlStr, "SRCDIR", srcDir)
	tomlStr = strings.ReplaceAll(tomlStr, "TGTDIR", tgtDir)

	configPath := filepath.Join(tmpDir, "test.toml")
	os.WriteFile(configPath, []byte(tomlStr), 0644)

	// Run pipelink link
	cmd := exec.Command(binPath, "link", configPath)
	cmd.Dir = tmpDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("pipelink link failed: %s\n%s", err, out)
	}

	// Verify symlinks were created
	checks := []struct {
		path  string
		isDir bool
	}{
		{filepath.Join(tgtDir, "data.csv"), false},
		{filepath.Join(tgtDir, "a.csv"), false},
		{filepath.Join(tgtDir, "b.csv"), false},
		{filepath.Join(tgtDir, "subdir"), true},
	}

	for _, c := range checks {
		info, err := os.Lstat(c.path)
		if err != nil {
			t.Errorf("expected symlink at %s, got error: %v", c.path, err)
			continue
		}
		if info.Mode()&os.ModeSymlink == 0 {
			t.Errorf("%s is not a symlink", c.path)
		}
	}
}

func TestIntegration_ValidateCommand(t *testing.T) {
	binPath := filepath.Join(t.TempDir(), "pipelink")
	build := exec.Command("go", "build", "-o", binPath, ".")
	build.Dir = "."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %s\n%s", err, out)
	}

	tmpDir := t.TempDir()
	srcDir := filepath.Join(tmpDir, "src")
	os.MkdirAll(srcDir, 0755)
	os.MkdirAll(filepath.Join(srcDir, "subdir"), 0755)
	os.WriteFile(filepath.Join(srcDir, "data.csv"), []byte("data"), 0644)
	os.WriteFile(filepath.Join(srcDir, "a.csv"), []byte("a"), 0644)
	os.WriteFile(filepath.Join(srcDir, "b.csv"), []byte("b"), 0644)

	tomlBytes, _ := os.ReadFile("testdata/basic.toml")
	tomlStr := strings.ReplaceAll(string(tomlBytes), "SRCDIR", srcDir)
	tomlStr = strings.ReplaceAll(tomlStr, "TGTDIR", filepath.Join(tmpDir, "tgt"))
	configPath := filepath.Join(tmpDir, "test.toml")
	os.WriteFile(configPath, []byte(tomlStr), 0644)

	cmd := exec.Command(binPath, "validate", configPath)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("validate failed: %s\n%s", err, out)
	}
	if !strings.Contains(string(out), "All sources present") {
		t.Errorf("expected success message, got: %s", out)
	}
}

func TestIntegration_DryRun(t *testing.T) {
	binPath := filepath.Join(t.TempDir(), "pipelink")
	build := exec.Command("go", "build", "-o", binPath, ".")
	build.Dir = "."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %s\n%s", err, out)
	}

	tmpDir := t.TempDir()
	srcDir := filepath.Join(tmpDir, "src")
	tgtDir := filepath.Join(tmpDir, "tgt")
	os.MkdirAll(srcDir, 0755)
	os.WriteFile(filepath.Join(srcDir, "data.csv"), []byte("data"), 0644)

	toml := `
[ITEM.metadata]
type = "file"
[ITEM.source]
directory = "` + srcDir + `"
file = "data.csv"
[ITEM.target]
directory = "` + tgtDir + `"
file = "data.csv"
`
	configPath := filepath.Join(tmpDir, "test.toml")
	os.WriteFile(configPath, []byte(toml), 0644)

	cmd := exec.Command(binPath, "link", "--dry-run", configPath)
	cmd.Dir = tmpDir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("dry-run failed: %s\n%s", err, out)
	}

	// Target should NOT exist after dry run
	if _, err := os.Lstat(filepath.Join(tgtDir, "data.csv")); err == nil {
		t.Error("dry-run should not create symlinks")
	}
}

func TestIntegration_RemotePullLink(t *testing.T) {
	binPath := filepath.Join(t.TempDir(), "pipelink")
	build := exec.Command("go", "build", "-o", binPath, ".")
	build.Dir = "."
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %s\n%s", err, out)
	}

	payload := []byte("shared 13F panel stand-in")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/data/holdings.parquet" {
			http.NotFound(w, r)
			return
		}
		w.Write(payload)
	}))
	defer srv.Close()
	sum := sha256.Sum256(payload)

	tmpDir := t.TempDir()
	cacheDir := filepath.Join(tmpDir, "cache")
	toml := `
[PANEL.metadata]
type = "remote"
description = "panel"
[PANEL.source]
uri = "` + srv.URL + `/data/holdings.parquet"
sha256 = "` + hex.EncodeToString(sum[:]) + `"
[PANEL.target]
directory = "input/13F"
`
	configPath := filepath.Join(tmpDir, "input.toml")
	os.WriteFile(configPath, []byte(toml), 0644)

	run := func(args ...string) (string, error) {
		cmd := exec.Command(binPath, args...)
		cmd.Dir = tmpDir
		cmd.Env = append(os.Environ(), "PIPELINK_CACHE="+cacheDir)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	// before pull: validate fails, link reports the entry as missing
	if out, err := run("validate", configPath); err == nil {
		t.Fatalf("validate should fail before pull: %s", out)
	}
	if out, _ := run("link", configPath); !strings.Contains(out, "run pipelink pull") {
		t.Errorf("link should hint at pull, got: %s", out)
	}

	out, err := run("pull", configPath)
	if err != nil || !strings.Contains(out, "downloaded") {
		t.Fatalf("pull failed: %v\n%s", err, out)
	}
	if out, err := run("pull", configPath); err != nil || !strings.Contains(out, "cached") {
		t.Fatalf("second pull should be a no-op: %v\n%s", err, out)
	}
	if out, err := run("validate", configPath); err != nil {
		t.Fatalf("validate after pull: %v\n%s", err, out)
	}
	if out, err := run("link", configPath); err != nil {
		t.Fatalf("link failed: %v\n%s", err, out)
	}

	link := filepath.Join(tmpDir, "input", "13F", "holdings.parquet")
	info, err := os.Lstat(link)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("expected symlink at %s", link)
	}
	if b, _ := os.ReadFile(link); string(b) != string(payload) {
		t.Errorf("symlink content = %q", b)
	}

	// a wrong pin is an error and leaves the cache untouched
	bad := strings.Replace(toml, hex.EncodeToString(sum[:]), strings.Repeat("0", 64), 1)
	os.WriteFile(configPath, []byte(bad), 0644)
	if out, err := run("pull", configPath); err == nil || !strings.Contains(out, "sha256 mismatch") {
		t.Errorf("expected mismatch error, got %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(link); string(b) != string(payload) {
		t.Errorf("cache corrupted by failed pull: %q", b)
	}
}

func buildBinary(t *testing.T) string {
	t.Helper()
	binPath := filepath.Join(t.TempDir(), "pipelink")
	build := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %s\n%s", err, out)
	}
	return binPath
}

func TestIntegration_CopyMode(t *testing.T) {
	binPath := buildBinary(t)

	tmpDir := t.TempDir()
	srcDir := filepath.Join(tmpDir, "img")
	os.MkdirAll(srcDir, 0755)
	os.WriteFile(filepath.Join(srcDir, "fig.pdf"), []byte("figure v1"), 0644)
	os.WriteFile(filepath.Join(srcDir, "a.tex"), []byte("table a"), 0644)
	os.WriteFile(filepath.Join(srcDir, "b.tex"), []byte("table b"), 0644)

	toml := `
[FIG.metadata]
type = "file"
[FIG.source]
directory = "` + srcDir + `"
file = "fig.pdf"
[FIG.target]
directory = "writing/img"
mode = "copy"

[TABLES.metadata]
type = "files"
[TABLES.source]
directory = "` + srcDir + `"
file = ["a.tex", "b.tex"]
[TABLES.target]
directory = "writing/tables"
file = ["a.tex", "b.tex"]
mode = "copy"
`
	configPath := filepath.Join(tmpDir, "output.toml")
	os.WriteFile(configPath, []byte(toml), 0644)

	run := func(args ...string) (string, error) {
		cmd := exec.Command(binPath, args...)
		cmd.Dir = tmpDir
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	fig := filepath.Join(tmpDir, "writing", "img", "fig.pdf")
	targets := []string{fig,
		filepath.Join(tmpDir, "writing", "tables", "a.tex"),
		filepath.Join(tmpDir, "writing", "tables", "b.tex")}

	// dry run: shows copy mode, creates nothing
	out, err := run("link", "--dry-run", configPath)
	if err != nil || !strings.Contains(out, "copy: would copy") {
		t.Fatalf("dry-run: %v\n%s", err, out)
	}
	if _, err := os.Lstat(fig); err == nil {
		t.Fatal("dry-run created a target")
	}

	// first link: regular files with the source content
	if out, err := run("link", configPath); err != nil || !strings.Contains(out, "copied") {
		t.Fatalf("link: %v\n%s", err, out)
	}
	for _, p := range targets {
		info, err := os.Lstat(p)
		if err != nil || !info.Mode().IsRegular() {
			t.Fatalf("expected a regular file at %s (err %v)", p, err)
		}
	}
	if b, _ := os.ReadFile(fig); string(b) != "figure v1" {
		t.Errorf("copy content = %q", b)
	}
	if out, err := run("validate", configPath); err != nil {
		t.Fatalf("validate after link: %v\n%s", err, out)
	}

	// second link: unchanged, mtime preserved
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	os.Chtimes(fig, old, old)
	out, err = run("link", configPath)
	if err != nil || !strings.Contains(out, "unchanged") {
		t.Fatalf("second link: %v\n%s", err, out)
	}
	if info, _ := os.Stat(fig); !info.ModTime().Equal(old) {
		t.Errorf("second link changed mtime: %v, want %v", info.ModTime(), old)
	}

	// edit the source: validate reports stale, dry-run says it would update, link updates
	os.WriteFile(filepath.Join(srcDir, "fig.pdf"), []byte("figure v2"), 0644)
	out, err = run("validate", configPath)
	if err == nil || !strings.Contains(out, "stale") {
		t.Fatalf("validate should report a stale copy: %v\n%s", err, out)
	}
	if out, _ := run("link", "--dry-run", configPath); !strings.Contains(out, "copy: would update") {
		t.Errorf("dry-run should say the copy would change:\n%s", out)
	}
	if b, _ := os.ReadFile(fig); string(b) != "figure v1" {
		t.Errorf("dry-run modified the copy: %q", b)
	}
	if out, err := run("link", configPath); err != nil {
		t.Fatalf("relink: %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(fig); string(b) != "figure v2" {
		t.Errorf("copy not updated: %q", b)
	}
	if out, err := run("validate", configPath); err != nil {
		t.Fatalf("validate after relink: %v\n%s", err, out)
	}

	// an edited copy is stale too, and link overwrites it
	os.WriteFile(fig, []byte("edited by hand"), 0644)
	if out, err := run("validate", configPath); err == nil || !strings.Contains(out, "stale") {
		t.Fatalf("validate should report an edited copy: %v\n%s", err, out)
	}
	if out, err := run("link", configPath); err != nil {
		t.Fatalf("relink after edit: %v\n%s", err, out)
	}
	if b, _ := os.ReadFile(fig); string(b) != "figure v2" {
		t.Errorf("edited copy not overwritten: %q", b)
	}
}

func TestIntegration_CopyReplacesSymlink(t *testing.T) {
	binPath := buildBinary(t)

	tmpDir := t.TempDir()
	srcDir := filepath.Join(tmpDir, "src")
	os.MkdirAll(srcDir, 0755)
	os.WriteFile(filepath.Join(srcDir, "data.csv"), []byte("data"), 0644)

	entry := func(mode string) string {
		return `
[ITEM.metadata]
type = "file"
[ITEM.source]
directory = "` + srcDir + `"
file = "data.csv"
[ITEM.target]
directory = "tgt"
mode = "` + mode + `"
`
	}
	configPath := filepath.Join(tmpDir, "input.toml")
	tgt := filepath.Join(tmpDir, "tgt", "data.csv")
	run := func(args ...string) (string, error) {
		cmd := exec.Command(binPath, args...)
		cmd.Dir = tmpDir
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	os.WriteFile(configPath, []byte(entry("symlink")), 0644)
	if out, err := run("link", configPath); err != nil {
		t.Fatalf("symlink link: %v\n%s", err, out)
	}
	if info, _ := os.Lstat(tgt); info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("expected a symlink first")
	}

	os.WriteFile(configPath, []byte(entry("copy")), 0644)
	if out, err := run("validate", configPath); err == nil || !strings.Contains(out, "stale") {
		t.Errorf("validate should flag a symlink where a copy is expected: %v\n%s", err, out)
	}
	if out, _ := run("link", "--dry-run", configPath); !strings.Contains(out, "would replace symlink") {
		t.Errorf("dry-run should say the symlink would be replaced:\n%s", out)
	}
	if out, err := run("link", configPath); err != nil {
		t.Fatalf("copy link: %v\n%s", err, out)
	}
	info, _ := os.Lstat(tgt)
	if !info.Mode().IsRegular() {
		t.Fatal("symlink was not replaced by a regular file")
	}
	if b, _ := os.ReadFile(filepath.Join(srcDir, "data.csv")); string(b) != "data" {
		t.Errorf("source modified: %q", b)
	}
}

func TestIntegration_CopyRemoteFromCache(t *testing.T) {
	binPath := buildBinary(t)

	payload := []byte("shared panel stand-in")
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write(payload)
	}))
	defer srv.Close()
	sum := sha256.Sum256(payload)

	tmpDir := t.TempDir()
	cacheDir := filepath.Join(tmpDir, "cache")
	toml := `
[PANEL.metadata]
type = "remote"
[PANEL.source]
uri = "` + srv.URL + `/data/panel.parquet"
sha256 = "` + hex.EncodeToString(sum[:]) + `"
[PANEL.target]
directory = "share"
mode = "copy"
`
	configPath := filepath.Join(tmpDir, "input.toml")
	os.WriteFile(configPath, []byte(toml), 0644)
	run := func(args ...string) (string, error) {
		cmd := exec.Command(binPath, args...)
		cmd.Dir = tmpDir
		cmd.Env = append(os.Environ(), "PIPELINK_CACHE="+cacheDir)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	if out, err := run("pull", configPath); err != nil {
		t.Fatalf("pull: %v\n%s", err, out)
	}
	srv.Close() // link must not touch the network
	if out, err := run("link", configPath); err != nil || !strings.Contains(out, "copied") {
		t.Fatalf("link: %v\n%s", err, out)
	}
	tgt := filepath.Join(tmpDir, "share", "panel.parquet")
	info, err := os.Lstat(tgt)
	if err != nil || !info.Mode().IsRegular() {
		t.Fatalf("expected a regular file at %s (err %v)", tgt, err)
	}
	if b, _ := os.ReadFile(tgt); string(b) != string(payload) {
		t.Errorf("copy content = %q", b)
	}
	if out, err := run("validate", configPath); err != nil {
		t.Fatalf("validate: %v\n%s", err, out)
	}
}

// The Nickel contract shipped in nickel/ must export TOML that pipelink loads.
func TestIntegration_NickelContract(t *testing.T) {
	if _, err := exec.LookPath("nickel"); err != nil {
		t.Skip("nickel not on PATH")
	}
	out, err := exec.Command("nickel", "export", "nickel/example.ncl", "--format", "toml").Output()
	if err != nil {
		t.Fatalf("nickel export: %v", err)
	}
	path := filepath.Join(t.TempDir(), "input.toml")
	os.WriteFile(path, out, 0644)
	entries, err := config.LoadConfig(path)
	if err != nil {
		t.Fatalf("pipelink cannot load the exported config: %v\n%s", err, out)
	}
	want := map[string]string{
		"STATION_TEMPS": config.ModeSymlink,
		"POPULATION":    config.ModeSymlink,
		"MAIN_FIGURE":   config.ModeCopy,
		"HOLDINGS":      config.ModeSymlink,
		"SHAPEFILES":    config.ModeSymlink,
	}
	for name, mode := range want {
		e, ok := entries[name]
		if !ok {
			t.Errorf("missing entry %s", name)
		} else if e.Target.Mode != mode {
			t.Errorf("%s: mode %q, want %q", name, e.Target.Mode, mode)
		}
	}
}
