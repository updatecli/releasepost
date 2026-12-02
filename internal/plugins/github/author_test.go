package github

import "testing"

func TestAuthor(t *testing.T) {
	tests := []struct {
		name      string
		userName  string
		userLogin string
		want      string
	}{
		{name: "name and login", userName: "Jane Doe", userLogin: "jdoe", want: "Jane Doe (jdoe)"},
		{name: "login only, such as a bot", userLogin: "github-actions[bot]", want: "github-actions[bot]"},
		{name: "name only", userName: "Jane Doe", want: "Jane Doe"},
		{name: "unknown author, such as a deleted account", want: ""},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := author(tc.userName, tc.userLogin); got != tc.want {
				t.Errorf("author(%q, %q) = %q, want %q", tc.userName, tc.userLogin, got, tc.want)
			}
		})
	}
}
