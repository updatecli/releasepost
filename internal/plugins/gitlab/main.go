package gitlab

import (
	"fmt"
	"time"

	"github.com/mitchellh/mapstructure"
	"github.com/updatecli/releasepost/internal/plugins/release"
	glclient "github.com/updatecli/updatecli/pkg/plugins/resources/gitlab/client"
	gitlab "gitlab.com/gitlab-org/api/client-go"
)

/*
Gitlab retrieves changelogs from GitLab releases
*/
type Gitlab struct {
	// Spec contains inputs coming from releasepost configuration
	Spec   Spec
	client releaseLister
	filter release.Filter
	// timeout bounds each GitLab API request
	timeout time.Duration
}

/*
releaseLister must be implemented by any GitLab release client
*/
type releaseLister interface {
	ListReleases(pid any, opt *gitlab.ListReleasesOptions, options ...gitlab.RequestOptionFunc) ([]*gitlab.Release, *gitlab.Response, error)
}

/*
New returns a new valid GitLab object.
*/
func New(s any) (*Gitlab, error) {
	newSpec := Spec{}

	if err := mapstructure.Decode(s, &newSpec); err != nil {
		return nil, err
	}

	newSpec.mergeFromEnv()

	if err := newSpec.validate(); err != nil {
		return nil, err
	}

	newSpec.URL = glclient.EnsureValidURL(newSpec.URL)

	filter, err := release.NewFilter(newSpec.TypeFilter, newSpec.VersionFilter)
	if err != nil {
		return nil, err
	}

	client, err := glclient.New(glclient.Spec{
		URL:   newSpec.URL,
		Token: newSpec.Token,
	})
	if err != nil {
		return nil, fmt.Errorf("creating GitLab client: %w", err)
	}

	return &Gitlab{
		Spec:    newSpec,
		client:  (*gitlab.Client)(client).Releases,
		filter:  filter,
		timeout: requestTimeout,
	}, nil
}
