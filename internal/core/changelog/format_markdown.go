package changelog

import (
	"bytes"
	"fmt"
	"text/template"

	"github.com/Masterminds/sprig/v3"
)

var (
	// markdownTemplate is the template used to generate markdown files
	markdownTemplate = `{{ .FrontMatters }}
{{ if .Changelog.Author }}
*{{ .Changelog.Author }} released this {{ .Changelog.PublishedAt }}*
{{ end }}


## Description

{{ if .Changelog.DescriptionHTML }}
{{ .Changelog.DescriptionHTML }}
{{ else if .Changelog.Description}}
{{ .Changelog.Description }}
{{ end}}

{{ if .Changelog.Assets }}
## Download

{{ range $asset := .Changelog.Assets }}
* [{{ $asset.Name }}]({{ $asset.DownloadURL }})
{{ end }}
{{ end}}

{{ if .Changelog.URL }}
*Information retrieved from [here]({{.Changelog.URL}})*
{{ end}}
`

	indexMarkdownTemplate = `{{ .FrontMatters }}
{{ range $pos, $release := .Changelogs }}
* [{{ $release.Name}}](changelogs/{{ $release.Tag }}) {{ if (eq $pos 0) }}(latest){{ end}}
{{ end }}
`

	// changelogMarkdownTemplate is the template used to generate a single
	// markdown changelog file, such as CHANGELOG.md, with every release newest first.
	// It prefers the markdown description to keep the file readable as plain text,
	// and only trims its surrounding line breaks, as leading spaces start a code block.
	changelogMarkdownTemplate = `{{ with .FrontMatters }}{{ . | trimSuffix "\n" }}
{{ end }}# Changelog
{{ range .Changelogs }}
## {{ if .URL }}[{{ default .Tag .Name | replace "[" "\\[" | replace "]" "\\]" }}]({{ .URL }}){{ else }}{{ default .Tag .Name }}{{ end }}{{ if .PublishedAt }} - {{ .PublishedAt | trunc 10 }}{{ end }}
{{ if .Description }}
{{ .Description | trimAll "\r\n" }}
{{ else if .DescriptionHTML }}
{{ .DescriptionHTML | trim }}
{{ end }}{{ end }}`
)

func toMarkdownFile(data ReleaseData, filename string, fileTemplate string) error {

	if fileTemplate == "" {
		fileTemplate = markdownTemplate
	}

	tmpl, err := template.New("markdown").
		Funcs(sprig.FuncMap()).
		Parse(fileTemplate)
	if err != nil {
		return fmt.Errorf("parsing template: %v", err)
	}

	b := bytes.Buffer{}

	if err := tmpl.Execute(&b, data); err != nil {
		return fmt.Errorf("executing template: %v", err)
	}

	err = dataToFile(b.Bytes(), filename)
	if err != nil {
		return fmt.Errorf("creating markdown file %s: %v", filename, err)
	}

	return nil
}

func toIndexMarkdownFile(data IndexData, filename string, fileTemplate string) error {

	if fileTemplate == "" {
		fileTemplate = indexMarkdownTemplate
	}

	tmpl, err := template.New("markdown").
		Funcs(sprig.FuncMap()).
		Parse(fileTemplate)
	if err != nil {
		return fmt.Errorf("parsing template: %v", err)
	}

	b := bytes.Buffer{}
	if err := tmpl.Execute(&b, data); err != nil {
		return fmt.Errorf("executing template: %v", err)
	}

	err = dataToFile(b.Bytes(), filename)
	if err != nil {
		return fmt.Errorf("creating index markdown file %s: %v", filename, err)
	}

	return nil
}
