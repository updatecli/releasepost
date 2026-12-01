package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/updatecli/releasepost/internal/core/changelog"
	"github.com/updatecli/releasepost/internal/core/dryrun"
	"github.com/updatecli/releasepost/internal/core/result"
)

// Clean analyze changelog monitored directories and remove any changelog that
// weren't created or modified by releasepost.
//
// Only the directories owned by releasepost are analyzed, see ownedDirs.
func (e *Engine) Clean(clean bool) error {

	owned := e.ownedDirs()

	var untracked []string
	for dirpath, dir := range e.result.Dir {
		if !owned[filepath.Clean(dirpath)] {
			continue
		}

		files, err := filepath.Glob(filepath.Join(dirpath, "*"))
		if err != nil {
			return err
		}

		for _, f := range files {
			info, err := os.Stat(f)
			if err != nil {
				fmt.Printf("unable to get file info: %v\n", err.Error())
				continue
			}

			if info.IsDir() {
				continue
			}

			if !dir.IsFileExist(f) {
				untracked = append(untracked, f)
			}
		}
	}

	if len(untracked) == 0 {
		return nil
	}

	sort.Strings(untracked)
	result.ChangelogResult.UnTracked = append(result.ChangelogResult.UnTracked, untracked...)

	if !clean {
		fmt.Printf("\nUntracked files detected, use --clean to remove them:\n")
		for _, f := range untracked {
			fmt.Printf("\t* %s\n", f)
		}
		return nil
	}

	// Dry run mode must not change anything on disk.
	if dryrun.Enabled {
		fmt.Printf("\nUntracked files that would be removed:\n")
		for _, f := range untracked {
			fmt.Printf("\t* %s\n", f)
		}
		return nil
	}

	fmt.Printf("\nRemoving untracked files:\n")
	for _, f := range untracked {
		fmt.Printf("\t* %s\n", f)
		if err := os.Remove(f); err != nil {
			return err
		}
	}

	return nil
}

// ownedDirs returns the directories that releasepost owns: the per-release
// directory (changelog.DefaultChangelogDir) of each configured changelog.
//
// A directory used as the output directory of a changelog is never owned,
// even when it is named like a per-release directory, because index files,
// such as CHANGELOG.md, can live next to files that releasepost didn't
// generate, like in a repository root.
func (e *Engine) ownedDirs() map[string]bool {
	outputDirs := map[string]bool{}
	for _, c := range e.config.Changelogs {
		outputDirs[filepath.Clean(c.Dir)] = true
	}

	owned := map[string]bool{}
	for _, c := range e.config.Changelogs {
		dir := filepath.Clean(filepath.Join(c.Dir, changelog.DefaultChangelogDir))
		if !outputDirs[dir] {
			owned[dir] = true
		}
	}

	return owned
}
