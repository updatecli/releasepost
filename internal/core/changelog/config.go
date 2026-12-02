package changelog

import (
	"errors"
	"fmt"
	"path/filepath"
)

type IndexData struct {
	Latest       Spec
	Changelogs   []Spec
	FrontMatters string
}

type ReleaseData struct {
	Changelog    Spec
	FrontMatters string
}

var (
	// DefaultChangelogDir is the directory, relative to Dir, where one file per release is generated.
	// releasepost owns this directory: the clean mode only removes files from it.
	DefaultChangelogDir = "changelogs"
	// defaultKind is the default kind of changelog to retrieve
	defaultKind = "github"
	// defaultDir is the default directory where changelog files will be repost
	defaultDir = "dist"

	nameMarkdown = "markdown"
	nameJson     = "json"
	nameAsciidoc = "asciidoc"
)

// Config contains various information used to configure the way changelogs are retrieved
type Config struct {
	// Name specifies the name of the changelog to retrieve. It is only used for identification purposes.
	Name string
	// dir specifies the directory where changelog files will be repost.
	Dir string
	// kind specifies the kind of changelog to retrieve.
	//
	// accepted values:
	//   * github
	//   * gitlab
	//   * gitea, which also supports Forgejo and Codeberg
	//
	Kind string
	// format specifies the format of the changelog to generate.
	Formats []ConfigFormat
	// spec specifies the configuration input for a specific kind of changelog.
	Spec interface{}
}

// Sanitize ensures that the configuration is valid and that all required fields are set.
func (c *Config) Sanitize(configFile string) error {

	if c.Name != "" {
		fmt.Printf("Changelog configuration: %q\n", c.Name)
	}

	if c.Dir == "" {
		fmt.Printf("No directory specified, using default directory %v\n", defaultDir)
		c.Dir = defaultDir
	}

	if c.Formats == nil {
		fmt.Printf("No format specified, using default format %v\n", defaultFormats)
		c.Formats = defaultFormats
	}

	if c.Kind == "" {
		fmt.Printf("No kind specified, using default kind %v\n", defaultKind)
		c.Kind = defaultKind
	}

	// Ensure that any relative file path is relative to the compose file
	sanitizePath := func(path string) string {
		if !filepath.IsAbs(path) {
			path = filepath.Join(filepath.Dir(configFile), path)
		}
		return path
	}

	for i := range c.Formats {
		if err := c.Formats[i].Sanitize(); err != nil {
			return fmt.Errorf("sanitizing format %d: %w", i, err)
		}
	}

	c.Dir = sanitizePath(c.Dir)

	return nil
}

// SaveToDisk saves one changelog per file per format to disk
func (c Config) SaveToDisk(changelogs []Spec) error {

	var formats []ConfigFormat
	for _, format := range c.Formats {
		if !format.isChangelogLayout() {
			formats = append(formats, format)
		}
	}

	// Formats using the changelog layout only generate the index file.
	if len(formats) == 0 {
		return nil
	}

	fmt.Printf("Generating changelogs in %s\n", filepath.Join(c.Dir, DefaultChangelogDir))

	err := initDir(filepath.Join(c.Dir, DefaultChangelogDir))
	if err != nil {
		return err
	}

	for i := range changelogs {
		data := ReleaseData{
			Changelog: changelogs[i],
		}

		frontMatters, err := renderFrontMatters(data, formats[0].FrontMatters)
		if err != nil {
			fmt.Printf("rendering front matters: %v\n", err)
			continue
		}

		data.FrontMatters = frontMatters

		for _, format := range formats {
			switch format.Extension {
			case nameAsciidoc:
				filename := filepath.Join(
					c.Dir,
					DefaultChangelogDir,
					changelogs[i].Tag+".adoc",
				)
				if err = toAsciidocFile(data, filename, format.FileTemplate); err != nil {
					fmt.Printf("creating asciidoc file %s: %v\n", filename, err)
					continue
				}

			case nameJson:
				filename := filepath.Join(
					c.Dir,
					DefaultChangelogDir,
					changelogs[i].Tag+".json",
				)
				if err = toJsonFile(data, filename); err != nil {
					fmt.Printf("creating json file %s: %v\n", filename, err)
					continue
				}

			case nameMarkdown:
				filename := filepath.Join(
					c.Dir,
					DefaultChangelogDir,
					changelogs[i].Tag+".md",
				)
				if err = toMarkdownFile(data, filename, format.FileTemplate); err != nil {
					fmt.Printf("creating markdown file %s: %v\n", filename, err)
					continue
				}
			default:
				fmt.Printf("unknown changelog format %q\n", format.Extension)
				continue
			}
		}
	}

	return nil
}

/*
SaveIndexToDisk saves an index file per format to disk
*/
func (c Config) SaveIndexToDisk(changelogs []Spec) error {

	if len(changelogs) == 0 {
		fmt.Printf("No changelog found for %s\n", c.Name)
		return nil
	}

	fmt.Printf("Generating index in %s\n", c.Dir)

	if err := initDir(c.Dir); err != nil {
		return err
	}

	// Errors are collected so a failing format doesn't prevent the other ones from being generated.
	var errs []error

	for _, format := range c.Formats {
		var err error

		// Each format gets its own data, so the json index shortening the changelogs
		// doesn't affect the formats generated after it.
		data := IndexData{
			Latest:     changelogs[0],
			Changelogs: changelogs,
		}

		data.FrontMatters, err = renderFrontMatters(data, format.IndexFrontMatters)
		if err != nil {
			errs = append(errs, fmt.Errorf("rendering %s index front matters: %w", format.Extension, err))
			continue
		}

		switch format.Extension {
		case nameAsciidoc:
			indexFileName := filepath.Join(c.Dir, format.IndexFileName+".adoc")
			indexTemplate := format.indexTemplate(indexAsciidocTemplate, changelogAsciidocTemplate)
			if err := toIndexAsciidocFile(data, indexFileName, indexTemplate); err != nil {
				errs = append(errs, fmt.Errorf("creating index asciidoc file %s: %w", indexFileName, err))
			}

		case nameJson:
			indexFileName := filepath.Join(c.Dir, format.IndexFileName+".json")

			/*
				With the release layout, the index only contains the bare minimum
				as each release has its own json file.
				With the changelog layout, the index is the only file so it contains everything.
			*/
			if !format.isChangelogLayout() {
				shortChangelogs := make([]Spec, len(changelogs))
				for j := range changelogs {
					shortChangelogs[j].Author = changelogs[j].Author
					shortChangelogs[j].Tag = changelogs[j].Tag
					shortChangelogs[j].PublishedAt = changelogs[j].PublishedAt
				}
				data.Changelogs = shortChangelogs
			}
			data.Latest = data.Changelogs[0]
			data.FrontMatters = ""

			if err := toJsonFile(data, indexFileName); err != nil {
				errs = append(errs, fmt.Errorf("creating index json file %s: %w", indexFileName, err))
			}

		case nameMarkdown:
			indexFileName := filepath.Join(c.Dir, format.IndexFileName+".md")
			indexTemplate := format.indexTemplate(indexMarkdownTemplate, changelogMarkdownTemplate)
			if err := toIndexMarkdownFile(data, indexFileName, indexTemplate); err != nil {
				errs = append(errs, fmt.Errorf("creating index markdown file %s: %w", indexFileName, err))
			}

		default:
			fmt.Printf("unknown changelog format %q\n", format.Extension)
		}
	}

	return errors.Join(errs...)
}
