package github

import (
	"context"
	"fmt"
	"net/url"
	"time"

	"github.com/shurcooL/githubv4"

	"github.com/updatecli/releasepost/internal/core/changelog"
	"github.com/updatecli/releasepost/internal/plugins/release"
)

/*
	changelogQuery defines a github v4 API query to retrieve the changelog of a given release
	https://docs.github.com/en/graphql/reference/objects#release

	The release is retrieved by its node ID, as draft releases can't be retrieved by tag name.

	https://developer.github.com/v4/explorer/

# Query

	query getRelease($id: ID!){
		node(id: $id){
			... on Release {
				description
				publishedAt
				tagName
				url
			}
		}
	}

# Variables

	{
		"id": "RE_kwDOxxxxxxxx"
	}
*/
type changelogQuery struct {
	RateLimit RateLimit
	Node      struct {
		Release queriedRelease `graphql:"... on Release"`
	} `graphql:"node(id: $id)"`
}

type queriedRelease struct {
	Author          user
	Description     string
	DescriptionHTML string `graphql:"descriptionHTML"`
	PublishedAt     time.Time
	Name            string
	// TagName is always set, while the tag itself may not exist yet for a draft release.
	TagName   string
	Url       string
	UpdatedAt time.Time
}

type user struct {
	Name  string
	Login string
}

/*
changelog returns the changelog of a release found by searchReleases
*/
func (g *Github) changelog(node releaseNode) (*changelog.Spec, error) {

	versionName := node.TagName

	fmt.Printf("Looking for release information related to version %s from %s/%s\n", versionName, g.Spec.Owner, g.Spec.Repository)
	var query changelogQuery

	variables := map[string]interface{}{
		varID: githubv4.ID(node.ID),
	}

	err := g.client.Query(context.Background(), &query, variables)
	if err != nil {
		return nil, err
	}

	g.rateLimit.add(query.RateLimit)

	URL, err := url.JoinPath(g.Spec.URL, g.Spec.Owner, g.Spec.Repository)

	if err != nil {
		return nil, err
	}

	if len(query.Node.Release.Url) == 0 {
		return nil, fmt.Errorf("no GitHub Release found for %s on %q", versionName, URL)
	}

	assets, err := g.getReleaseAssets(node)
	if err != nil {
		return nil, fmt.Errorf("unable to retrieve assets for %s on %q: %w", versionName, URL, err)
	}

	releaseAssets := make([]changelog.AssetSpec, len(assets))
	for i := range assets {
		releaseAssets[i].CreatedAt = assets[i].CreatedAt
		releaseAssets[i].ContentType = assets[i].ContentType
		releaseAssets[i].DownloadURL = assets[i].DownloadURL
		releaseAssets[i].Name = assets[i].Name
		releaseAssets[i].UpdatedAt = assets[i].UpdatedAt
		releaseAssets[i].Size = assets[i].Size
	}

	return &changelog.Spec{
		Author:          release.Author(query.Node.Release.Author.Name, query.Node.Release.Author.Login),
		Assets:          releaseAssets,
		Description:     query.Node.Release.Description,
		DescriptionHTML: query.Node.Release.DescriptionHTML,
		PublishedAt:     query.Node.Release.PublishedAt.String(),
		Name:            query.Node.Release.Name,
		Tag:             query.Node.Release.TagName,
		UpdatedAt:       query.Node.Release.UpdatedAt.String(),
		URL:             query.Node.Release.Url,
	}, nil
}
