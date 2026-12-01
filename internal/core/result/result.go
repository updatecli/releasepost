package result

import (
	"fmt"
	"sort"
)

type FileResult struct {
	State string
	Path  string
}

type FileResults []FileResult

type Result struct {
	Dir map[string]FileResults
}

func (f FileResults) IsFileExist(file string) bool {
	for _, f := range f {
		if f.Path == file {
			return true
		}
	}
	return false
}

// String lists every file with its state, sorted by path so the output is stable between runs.
func (f Result) String() string {
	var files FileResults
	for _, dirFiles := range f.Dir {
		files = append(files, dirFiles...)
	}

	sort.Slice(files, func(i, j int) bool {
		return files[i].Path < files[j].Path
	})

	s := "Result\n"
	for _, f := range files {
		s = fmt.Sprintf("%s\t* %s (%s)\n", s, f.Path, f.State)
	}
	return s
}
