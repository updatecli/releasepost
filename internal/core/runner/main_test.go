package runner

import (
	"reflect"
	"strings"
	"testing"

	"github.com/updatecli/releasepost/internal/core/changelog"
	"github.com/updatecli/releasepost/internal/plugins/gitea"
	"github.com/updatecli/releasepost/internal/plugins/github"
	"github.com/updatecli/releasepost/internal/plugins/gitlab"
)

func TestNew(t *testing.T) {
	tests := []struct {
		name     string
		config   changelog.Config
		wantType Runner
		wantErr  string
	}{
		{
			name: "github",
			config: changelog.Config{
				Kind: "github",
				Spec: map[string]any{"owner": "acme", "repository": "app"},
			},
			wantType: &github.Github{},
		},
		{
			name: "gitlab",
			config: changelog.Config{
				Kind: "gitlab",
				Spec: map[string]any{"owner": "acme", "repository": "app"},
			},
			wantType: &gitlab.Gitlab{},
		},
		{
			name: "gitea",
			config: changelog.Config{
				Kind: "gitea",
				Spec: map[string]any{"url": "codeberg.org", "owner": "acme", "repository": "app"},
			},
			wantType: &gitea.Gitea{},
		},
		{
			name:    "unknown kind",
			config:  changelog.Config{Kind: "bitbucket"},
			wantErr: `unknown changelog kind "bitbucket"`,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := New(tc.config)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("New() error = %v, want it to contain %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("New() unexpected error: %v", err)
			}
			if reflect.TypeOf(got) != reflect.TypeOf(tc.wantType) {
				t.Errorf("New() = %T, want %T", got, tc.wantType)
			}
		})
	}
}
