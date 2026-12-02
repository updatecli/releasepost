/*
Package release contains the logic shared by every release provider,
such as GitHub, GitLab or Gitea, to decide which releases to retrieve.
*/
package release

import (
	"fmt"

	"github.com/updatecli/updatecli/pkg/plugins/utils/version"
)

/*
Type specifies the accepted release types
*/
type Type struct {
	/*
		"Draft" enable/disable draft releases
	*/
	Draft bool
	/*
		"PreRelease" enable/disable pre-releases
	*/
	PreRelease bool
	/*
		"Release" enable/disable stable releases
	*/
	Release bool
	/*
		"Latest" if set to true will only retrieve the release flagged as latest.
	*/
	Latest bool
}

/*
Init will set default value if none are set
*/
func (r *Type) Init() {
	// If all release type are disable then fallback to stable one only
	if r.isZero() {
		r.Release = true
	}
}

/*
isZero checks if all release type are set to disable
*/
func (r Type) isZero() bool {
	var empty Type
	return empty == r
}

/*
Filter decides which releases are retrieved, based on their type and version.
*/
type Filter struct {
	Type    Type
	Version version.Filter
}

/*
NewFilter returns an initialized Filter.
A nil release type accepts stable releases only.
*/
func NewFilter(releaseType *Type, versionFilter version.Filter) (Filter, error) {
	f := Filter{}

	if releaseType != nil {
		f.Type = *releaseType
	}
	f.Type.Init()

	v, err := versionFilter.Init()
	if err != nil {
		return Filter{}, fmt.Errorf("initializing version filter: %w", err)
	}
	f.Version = v

	return f, nil
}

/*
Match reports whether a release must be retrieved.
latest is true when the provider flags the release as the latest one.
*/
func (f Filter) Match(tag string, draft, prerelease, latest bool) bool {
	// Search returns the last matching item from the version list.
	// Since only one element is provided, no element is returned
	// if the version doesn't match the pattern.
	foundVersion, err := f.Version.Search([]string{tag})
	if err != nil || foundVersion.ParsedVersion == "" {
		return false
	}

	if f.Type.Latest {
		return latest
	}

	switch {
	case draft:
		return f.Type.Draft
	case prerelease:
		return f.Type.PreRelease
	default:
		return f.Type.Release
	}
}
