package changelog

import "fmt"

const (
	// LayoutRelease generates one file per release plus an index file.
	LayoutRelease = "release"
	// LayoutChangelog generates a single file containing every release, such as CHANGELOG.md.
	LayoutChangelog = "changelog"

	// defaultChangelogFileName is the default file name, without extension, used by the changelog layout.
	defaultChangelogFileName = "CHANGELOG"
)

var (
	// defaultFormats is the default format used to generate changelog files
	defaultFormats = []ConfigFormat{
		{
			Extension:     "markdown",
			IndexFileName: "index",
		},
	}
)

type ConfigFormat struct {
	//
	// Extension is the file extension used for the changelog file.
	//
	// accepted values:
	//    * markdown
	//    * json
	//    * asciidoc
	//
	//  default: markdown
	//
	Extension string
	// FileTemplate is the template used to generate the changelog file
	//
	// default: depends on the extension
	//
	// remark: This setting is useless for json files
	//
	FileTemplate string
	// indexFileName is the name of the index file name without the extension.
	//
	// default: '_index'
	//
	IndexFileName string
	// IndexFileTemplate is the template used to generate the index file
	//
	// default: depends on the extension
	//
	// remark: This setting is useless for json files
	//
	IndexFileTemplate string
	// indexFrontMatters is the front matters using yaml syntax to add to the index file.
	//
	// default: empty
	//
	IndexFrontMatters string
	// frontmatters is the front matters using yaml syntax to add to the changelog file.
	//
	// default: empty
	//
	FrontMatters string
	// Layout defines which files are generated.
	//
	// accepted values:
	//    * release: one file per release in the "changelogs" directory, plus an index file
	//    * changelog: a single file containing every release, newest first, such as CHANGELOG.md.
	//      No per-release file is generated and the index file name defaults to "CHANGELOG".
	//
	// default: release
	//
	Layout string
}

func (c *ConfigFormat) Sanitize() error {

	if c.Extension == "" {
		c.Extension = "markdown"
	}

	switch c.Layout {
	case "", LayoutRelease:
	case LayoutChangelog:
		if c.IndexFileName == "" {
			c.IndexFileName = defaultChangelogFileName
		}
	default:
		return fmt.Errorf("unknown layout %q, accepted values are %q and %q", c.Layout, LayoutRelease, LayoutChangelog)
	}

	if c.IndexFileName == "" {
		c.IndexFileName = "index"
	}

	if c.IndexFrontMatters == "" {
		c.IndexFrontMatters = defaultIndexFrontMatters
	}

	if c.FrontMatters == "" {
		c.FrontMatters = defaultFrontMatters
	}

	return nil
}

// isChangelogLayout returns true when the format generates a single changelog file.
func (c ConfigFormat) isChangelogLayout() bool {
	return c.Layout == LayoutChangelog
}

// indexTemplate returns the template used to generate the index file:
// the user template if any, otherwise the default one for the format layout.
func (c ConfigFormat) indexTemplate(releaseTemplate, changelogTemplate string) string {
	switch {
	case c.IndexFileTemplate != "":
		return c.IndexFileTemplate
	case c.isChangelogLayout():
		return changelogTemplate
	default:
		return releaseTemplate
	}
}
