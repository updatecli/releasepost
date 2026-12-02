package gitea

import (
	"context"
	"fmt"

	gitea "gitea.dev/sdk"
	"github.com/mitchellh/mapstructure"
	"github.com/updatecli/releasepost/internal/core/version"
	"github.com/updatecli/releasepost/internal/plugins/release"
	giteaclient "github.com/updatecli/updatecli/pkg/plugins/resources/gitea/client"
)

/*
Gitea retrieves changelogs from the releases of a Gitea compatible forge,
such as Gitea, Forgejo or Codeberg.
*/
type Gitea struct {
	// Spec contains inputs coming from releasepost configuration
	Spec   Spec
	client releaseLister
	filter release.Filter
}

/*
releaseLister must be implemented by any Gitea release client
*/
type releaseLister interface {
	ListReleases(ctx context.Context, owner, repo string, opt gitea.ListReleasesOptions) ([]*gitea.Release, *gitea.Response, error)
}

/*
New returns a new valid Gitea object.
*/
func New(s any) (*Gitea, error) {
	newSpec := Spec{}

	if err := mapstructure.Decode(s, &newSpec); err != nil {
		return nil, err
	}

	newSpec.mergeFromEnv()

	if err := newSpec.validate(); err != nil {
		return nil, err
	}

	newSpec.sanitize()

	filter, err := release.NewFilter(newSpec.TypeFilter, newSpec.VersionFilter)
	if err != nil {
		return nil, err
	}

	client, err := giteaclient.NewSDKClient(giteaclient.Spec{
		URL:   newSpec.URL,
		Token: newSpec.Token,
	})
	if err != nil {
		return nil, fmt.Errorf("creating Gitea client: %w", err)
	}
	client.SetUserAgent(version.UserAgent())

	return &Gitea{
		Spec:   newSpec,
		client: client,
		filter: filter,
	}, nil
}
