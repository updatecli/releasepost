package engine

import (
	"fmt"

	"github.com/updatecli/releasepost/internal/core/changelog"
	"github.com/updatecli/releasepost/internal/core/config"
	"github.com/updatecli/releasepost/internal/core/result"
	"github.com/updatecli/releasepost/internal/core/runner"
)

/*
Engine is the main structure of the application
*/
type Engine struct {
	config config.Config
	// jobs holds one job per changelog configuration, in the configuration order.
	jobs   []job
	result result.Result
}

/*
job pairs a changelog configuration with the runner retrieving its changelogs,
so a changelog is always written with its own configuration.
*/
type job struct {
	// config points to the changelog configuration in Engine.config.
	config *changelog.Config
	// position is the 1-based position of the changelog in the configuration file.
	position int
	// runner is nil when it couldn't be created, see err.
	runner runner.Runner
	// err records why the changelog failed, if it did.
	err error
}

/*
label identifies the changelog of a job in messages.
*/
func (j job) label() string {
	if j.config.Name != "" {
		return fmt.Sprintf("%q", j.config.Name)
	}
	return fmt.Sprintf("#%d (kind %q, dir %q)", j.position, j.config.Kind, j.config.Dir)
}
