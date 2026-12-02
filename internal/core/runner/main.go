package runner

import (
	"fmt"

	"github.com/updatecli/releasepost/internal/core/changelog"
	"github.com/updatecli/releasepost/internal/plugins/gitea"
	"github.com/updatecli/releasepost/internal/plugins/github"
	"github.com/updatecli/releasepost/internal/plugins/gitlab"
)

/*
Runner is the interface that wraps the Run method.
*/
type Runner interface {
	Run() ([]changelog.Spec, error)
}

/*
New returns a new Runner based on the configuration.
*/
func New(s changelog.Config) (Runner, error) {
	switch s.Kind {
	case "github":
		return github.New(s.Spec)
	case "gitlab":
		return gitlab.New(s.Spec)
	case "gitea":
		return gitea.New(s.Spec)
	default:
		return nil, fmt.Errorf("unknown changelog kind %q", s.Kind)
	}
}
