package github

import (
	"context"
	"fmt"

	"github.com/shurcooL/githubv4"
)

// releasesQuery defines a github v4 API query to retrieve a list of releases sorted by reverse order of created time.
/*
https://developer.github.com/v4/explorer/
# Query
query getLatestRelease($owner: String!, $repository: String!){
	rateLimit {
		cost
		remaining
		resetAt
	}
	repository(owner: $owner, name: $repository){
		releases(last:100, before: $before, orderBy:$orderBy){
			totalCount
			pageInfo {
				hasNextPage
				endCursor
			}
			edges {
				node {
							name
					tagName
				isDraft
				isPrerelease
				}
				cursor
			}
		}
	}
}
# Variables
{
	"owner": "updatecli",
	"repository": "updatecli"
}
*/
type releasesQuery struct {
	RateLimit  RateLimit
	Repository struct {
		Releases repositoryRelease `graphql:"releases(last: 100, before: $before, orderBy: $orderBy)"`
	} `graphql:"repository(owner: $owner, name: $repository)"`
}
type releaseNode struct {
	// ID is the GitHub node ID of the release, used to retrieve it,
	// as draft releases can't be retrieved by tag name.
	ID           string
	Name         string
	TagName      string
	IsDraft      bool
	IsLatest     bool
	IsPrerelease bool
}
type releaseEdge struct {
	Cursor string
	Node   releaseNode
}
type repositoryRelease struct {
	TotalCount int
	PageInfo   PageInfo
	Edges      []releaseEdge
}

/*
searchReleases return every releases from the github api
ordered by reverse order of created time.
Draft and pre-releases are filtered out.
*/
func (g *Github) searchReleases() (releases []releaseNode, err error) {

	fmt.Println("Searching releases")

	var query releasesQuery

	variables := map[string]interface{}{
		varOwner:      githubv4.String(g.Spec.Owner),
		varRepository: githubv4.String(g.Spec.Repository),
		varBefore:     (*githubv4.String)(nil),
		"orderBy": githubv4.ReleaseOrder{
			Field:     "CREATED_AT",
			Direction: "ASC",
		},
	}

pages:
	for {
		err := g.client.Query(context.Background(), &query, variables)
		if err != nil {
			return releases, err
		}

		g.rateLimit.add(query.RateLimit)

		for i := len(query.Repository.Releases.Edges) - 1; i >= 0; i-- {
			node := query.Repository.Releases.Edges[i]

			if !g.filter.Match(node.Node.TagName, node.Node.IsDraft, node.Node.IsPrerelease, node.Node.IsLatest) {
				continue
			}

			releases = append(releases, node.Node)

			// Only one release is flagged as latest, so older pages don't need to be retrieved.
			if g.filter.Type.Latest {
				break pages
			}
		}

		if !query.Repository.Releases.PageInfo.HasPreviousPage {
			break
		}

		variables[varBefore] = githubv4.NewString(githubv4.String(query.Repository.Releases.PageInfo.StartCursor))
	}

	fmt.Printf("%d releases found\n", len(releases))
	return releases, nil
}
