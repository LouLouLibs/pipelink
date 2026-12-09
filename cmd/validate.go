package cmd

import (
	"fmt"
	"os"
	"path/filepath"

	"github.com/fatih/color"
	"github.com/louloulibs/pipelink/internal/config"
	"github.com/louloulibs/pipelink/internal/display"
	"github.com/louloulibs/pipelink/internal/linker"
	"github.com/spf13/cobra"
)

var validateCmd = &cobra.Command{
	Use:   "validate <config.toml>",
	Short: "Check that all source paths in a config exist",
	Long:  "Reads a TOML configuration and verifies that every source file and directory exists, without creating any symlinks. For entries with target.mode = \"copy\", it also reports targets that differ from their source (stale copies).",
	Args:  cobra.ExactArgs(1),
	RunE:  runValidate,
}

func init() {
	rootCmd.AddCommand(validateCmd)
}

// staleCopies returns the targets of a copy-mode entry (file or files, with
// remote entries already resolved to the cache) that exist but differ from
// their source, or are symlinks. Targets not created yet are not stale.
func staleCopies(e config.Entry, cwd string) []string {
	src := e.Source.File.Strings()
	tgt := e.Target.File.Strings()
	if len(src) != len(tgt) {
		return nil // link reports the length mismatch
	}
	var stale []string
	for i := range src {
		srcPath := filepath.Join(e.Source.Task, e.Source.Directory, src[i])
		tgtPath := filepath.Join(resolveDir(cwd, e.Target.Directory), tgt[i])
		state, err := linker.CheckCopy(srcPath, tgtPath)
		switch {
		case err != nil:
			stale = append(stale, tgtPath+": "+err.Error())
		case state == linker.CopyStale:
			stale = append(stale, tgtPath)
		case state == linker.CopySymlink:
			stale = append(stale, tgtPath+" (a symlink, not a copy)")
		}
	}
	return stale
}

func runValidate(cmd *cobra.Command, args []string) error {
	configPath := args[0]
	cwd, _ := os.Getwd()

	entries, err := config.LoadConfig(configPath)
	if err != nil {
		display.ErrorMsg(fmt.Sprintf("Failed to load config: %v", err))
		return err
	}

	green := color.New(color.FgGreen)
	red := color.New(color.FgRed)

	yellow := color.New(color.FgYellow)

	anyMissing, anyStale := false, false
	for name, e := range entries {
		var ok bool
		if e.Metadata.Type == "remote" {
			resolved, err := resolveRemote(e)
			ok = err == nil && linker.CheckPath("file", resolved.Source.Directory, resolved.Source.File.Strings(), "")
			if ok {
				e = resolved
			}
		} else {
			ok = linker.CheckPath(e.Metadata.Type, e.Source.Directory, e.Source.File.Strings(), e.Source.Task)
		}

		if ok {
			green.Fprintf(os.Stderr, "  ✓ ")
		} else {
			red.Fprintf(os.Stderr, "  ✗ ")
			anyMissing = true
		}
		fmt.Fprintf(os.Stderr, "%s", name)

		srcDir := filepath.Join(e.Source.Task, e.Source.Directory)
		if e.Metadata.Type == "remote" {
			srcDir = e.Source.URI + ", not cached: run pipelink pull"
		}
		fmt.Fprintf(os.Stderr, "  (%s)\n", srcDir)

		if ok && e.Target.Mode == config.ModeCopy {
			for _, s := range staleCopies(e, cwd) {
				yellow.Fprintf(os.Stderr, "      stale copy: ")
				fmt.Fprintln(os.Stderr, s)
				anyStale = true
			}
		}
	}

	fmt.Fprintln(os.Stderr)
	if anyMissing {
		red.Fprintln(os.Stderr, "Some sources are missing.")
	}
	if anyStale {
		yellow.Fprintln(os.Stderr, "Some copies are stale: run pipelink link to update them.")
	}
	if anyMissing || anyStale {
		return fmt.Errorf("validation failed")
	}
	green.Fprintln(os.Stderr, "All sources present.")
	return nil
}
