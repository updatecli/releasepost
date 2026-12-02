package github

import (
	"context"
	"fmt"
	"time"

	"github.com/shurcooL/githubv4"
)

type releaseAssetsQuery struct {
	RateLimit RateLimit
	Node      struct {
		Release queriedReleaseAsset `graphql:"... on Release"`
	} `graphql:"node(id: $id)"`
}

type releaseAssetNode struct {
	CreatedAt   time.Time
	ContentType string
	DownloadURL string
	Name        string
	UpdatedAt   string
	Size        int
}

type releaseAssetsConnection struct {
	Edges      []releaseAssetEdge
	TotalCount int
	PageInfo   PageInfo
}

type releaseAssetEdge struct {
	Cursor string
	Node   releaseAssetNode
}

type queriedReleaseAsset struct {
	ReleaseAssets releaseAssetsConnection `graphql:"releaseAssets(last: 100, before: $before)"`
	Name          string
	Url           string
}

/*
getReleaseAssets returns a list of assets for a given release
*/
func (g *Github) getReleaseAssets(release releaseNode) ([]releaseAssetNode, error) {

	versionName := release.TagName

	results := []releaseAssetNode{}

	fmt.Printf("Looking for release assets related to version %s from %s/%s\n", versionName, g.Spec.Owner, g.Spec.Repository)
	var query releaseAssetsQuery

	variables := map[string]interface{}{
		varID:     githubv4.ID(release.ID),
		varBefore: (*githubv4.String)(nil),
	}

	for {
		err := g.client.Query(context.Background(), &query, variables)
		if err != nil {
			return nil, err
		}

		g.rateLimit.add(query.RateLimit)

		for i := len(query.Node.Release.ReleaseAssets.Edges) - 1; i >= 0; i-- {
			node := query.Node.Release.ReleaseAssets.Edges[i]

			results = append(results, node.Node)
		}

		if !query.Node.Release.ReleaseAssets.PageInfo.HasPreviousPage {
			break
		}
		variables[varBefore] = githubv4.NewString(githubv4.String(query.Node.Release.ReleaseAssets.PageInfo.StartCursor))
	}

	fmt.Printf("\t=> found %d assets\n", len(results))

	return results, nil

}
