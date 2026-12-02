package gitea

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
	// url specifies the url of the Gitea compatible forge, such as a Gitea or Forgejo instance, or codeberg.org.
	URL string `yaml:",omitempty" jsonschema:"required"`
	// owner specifies the name of a user or organization.
	Owner string `yaml:",omitempty" jsonschema:"required"`
	// repository specifies the name of a repository for a specific owner.
	Repository string `yaml:",omitempty" jsonschema:"required"`
	// TypeFilter specifies the release type to retrieve.
	TypeFilter *release.Type `yaml:",omitempty"`
	// token specifies the access token used to authenticate with the API.
	//
	// remark:
	//   a token is not needed to read the releases of a public repository.
	Token string `yaml:",omitempty"`
	// VersionFilter provides parameters to specify version pattern and its type like regex, semver, or just latest.
	VersionFilter version.Filter `yaml:",omitempty"`
}

/*
validate verifies that mandatory Gitea parameters are provided.
*/
func (s Spec) validate() error {
	required := []string{}

	if s.URL == "" {
		required = append(required, "url")
	}

	if s.Owner == "" {
		required = append(required, "owner")
	}

	if s.Repository == "" {
		required = append(required, "repository")
	}

	if len(required) > 0 {
		return fmt.Errorf("gitea parameter(s) required: [%v]", strings.Join(required, ","))
	}

	return nil
}

/*
mergeFromEnv sets the parameters left empty from environment variables.
*/
func (s *Spec) mergeFromEnv() {
	if s.Token == "" {
		s.Token = os.Getenv("GITEA_TOKEN")
	}

	if s.URL == "" {
		s.URL = os.Getenv("GITEA_URL")
	}
}

/*
sanitize normalizes the forge url.
*/
func (s *Spec) sanitize() {
	if !strings.HasPrefix(s.URL, "https://") && !strings.HasPrefix(s.URL, "http://") {
		s.URL = "https://" + s.URL
	}
	s.URL = strings.TrimSuffix(s.URL, "/")
}
