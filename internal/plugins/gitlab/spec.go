package gitlab

import (
	"fmt"
	"os"
	"strings"

	"github.com/updatecli/releasepost/internal/plugins/release"
	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

/*
Spec represents the configuration input
*/
type Spec struct {
	// owner specifies the GitLab user, group or subgroup owning the project, such as "group/subgroup".
	Owner string `yaml:",omitempty" jsonschema:"required"`
	// repository specifies the name of the GitLab project.
	Repository string `yaml:",omitempty" jsonschema:"required"`
	// TypeFilter specifies the release type to retrieve.
	// GitLab has no draft release, and an upcoming release is considered as a pre-release.
	TypeFilter *release.Type `yaml:",omitempty"`
	// token specifies the personal, project or group access token used to authenticate with the GitLab API.
	//
	// remark:
	//   a token is not needed to read the releases of a public project.
	Token string `yaml:",omitempty"`
	// url specifies the GitLab url, for a self-managed GitLab instance.
	//
	// default:
	// 	gitlab.com
	URL string `yaml:",omitempty"`
	// VersionFilter provides parameters to specify version pattern and its type like regex, semver, or just latest.
	VersionFilter version.Filter `yaml:",omitempty"`
}

/*
validate verifies that mandatory GitLab parameters are provided.
*/
func (s Spec) validate() error {
	required := []string{}

	if s.Owner == "" {
		required = append(required, "owner")
	}

	if s.Repository == "" {
		required = append(required, "repository")
	}

	if len(required) > 0 {
		return fmt.Errorf("gitlab parameter(s) required: [%v]", strings.Join(required, ","))
	}

	return nil
}

/*
mergeFromEnv sets the parameters left empty from environment variables,
including the ones defined by GitLab CI.
*/
func (s *Spec) mergeFromEnv() {
	if s.Token == "" {
		s.Token = os.Getenv("GITLAB_TOKEN")
	}

	if s.URL == "" {
		s.URL = os.Getenv("CI_SERVER_URL")
	}

	// CI_PROJECT_PATH is the project path including its namespace, such as "group/subgroup/project".
	if s.Owner == "" && s.Repository == "" {
		if i := strings.LastIndex(os.Getenv("CI_PROJECT_PATH"), "/"); i > 0 {
			projectPath := os.Getenv("CI_PROJECT_PATH")
			s.Owner = projectPath[:i]
			s.Repository = projectPath[i+1:]
		}
	}
}
