package engine

import (
	"fmt"

	"github.com/updatecli/releasepost/internal/core/runner"
)

/*
Init initializes the releasepost engine.

A changelog whose runner can't be created is kept with its error,
so the other changelogs still run and Run reports the failure.
*/
func (e *Engine) Init() error {

	// Load configuration
	err := e.config.Load()
	if err != nil {
		return fmt.Errorf("loading configuration: %v", err.Error())
	}

	if len(e.config.Changelogs) == 0 {
		return fmt.Errorf("no changelog found in configuration file")
	}

	// Init Changelog runners
	for i := range e.config.Changelogs {
		j := job{config: &e.config.Changelogs[i], position: i + 1}

		j.runner, j.err = runner.New(e.config.Changelogs[i])
		if j.err != nil {
			// Some plugins return an empty runner with their error.
			j.runner = nil
			j.err = fmt.Errorf("unable to create runner: %w", j.err)
			fmt.Printf("changelog %s: %v\n", j.label(), j.err)
		}

		e.jobs = append(e.jobs, j)
	}

	return nil
}
