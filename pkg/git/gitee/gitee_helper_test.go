package gitee

import (
	"errors"
	"testing"
)

func TestGetProjectPathFromRepoUrl(t *testing.T) {
	var params = []struct {
		in  string
		out string
		err error
	}{
		{
			"https://gitlab.com/namespace/projectname",
			"namespace/projectname",
			nil,
		},
		{
			"https://gitlab.com/projectname",
			"projectname",
			nil,
		},
		{
			"https://gitlab.com/redhat/rhel/containers/rhtap-prototype",
			"redhat/rhel/containers/rhtap-prototype",
			nil,
		},
		{
			"https://gitlab.com/redhat/rhel/containers/rhtap-prototype.git",
			"redhat/rhel/containers/rhtap-prototype",
			nil,
		},
		{
			"",
			"",
			nil,
		},
		{
			"http!!://abc",
			"",
			errors.New(""),
		},
	}

	for _, tt := range params {
		actual, err := getProjectPathFromRepoUrl(tt.in)
		if err != nil && tt.err == nil {
			t.Fatalf("Expected call to succeed, found error %s", err.Error())
		}
		if err == nil && tt.err != nil {
			t.Fatalf("Expected call to end with an error, but it succeed")
		}
		if actual != tt.out {
			t.Fatalf("Expected %s found %s", tt.out, actual)
		}
	}
}

func TestGetHostFromRepoUrl(t *testing.T) {
	var params = []struct {
		in  string
		out string
		err error
	}{
		{
			"https://gitlab.host.com/rhtap/tenants-config.git",
			"https://gitlab.host.com/",
			nil,
		},
		{
			"https://gitlab.com/projectname",
			"https://gitlab.com/",
			nil,
		},
		{
			"http!!://abc",
			"",
			FailedToParseUrlError{},
		},
	}

	for _, tt := range params {
		t.Run(tt.in, func(t *testing.T) {
			actual, err := GetBaseUrl(tt.in)
			if err != nil && tt.err == nil {
				t.Fatalf("Expected call to succeed, found error %s", err.Error())
			}
			if err == nil && tt.err != nil {
				t.Fatalf("Expected call to end with an error, but it succeed")
			}
			if actual != tt.out {
				t.Fatalf("Expected %s found %s", tt.out, actual)
			}
		})
	}
}

func TestGetHostFromRepoUrlFailToParseUrl(t *testing.T) {
	var params = []struct {
		in  string
		out string
	}{
		{
			"http!!://abc",
			"",
		},
	}

	for _, tt := range params {
		t.Run(tt.in, func(t *testing.T) {
			actual, err := GetBaseUrl(tt.in)
			if actual != "" {
				t.Fatalf("Expected an empty string result")
			}
			if _, ok := err.(FailedToParseUrlError); !ok {
				t.Fatalf("Expected to received error of type FailedToParseUrlError got %T", err)
			}
		})
	}
}

func TestGetHostFromRepoUrlMissingSchema(t *testing.T) {
	var params = []struct {
		in  string
		out string
	}{
		{
			"gitlab.com",
			"",
		},
		{
			"gitlab.cee.redhat.com",
			"",
		},
	}

	for _, tt := range params {
		t.Run(tt.in, func(t *testing.T) {
			actual, err := GetBaseUrl(tt.in)
			if actual != "" {
				t.Fatalf("Expected an empty string result")
			}
			if _, ok := err.(MissingSchemaError); !ok {
				t.Fatalf("Expected to received error of type MissingSchemaError got %T", err)
			}
		})
	}
}

func TestGetHostFromRepoUrlMissingHost(t *testing.T) {
	var params = []struct {
		in  string
		out string
	}{
		{
			"http:///abc",
			"",
		},
	}

	for _, tt := range params {
		t.Run(tt.in, func(t *testing.T) {
			actual, err := GetBaseUrl(tt.in)
			if actual != "" {
				t.Fatalf("Expected an empty string result")
			}
			if _, ok := err.(MissingHostError); !ok {
				t.Fatalf("Expected to received error of type MissingHostError got %T", err)
			}
		})
	}
}

func TestExtractRepoOwnerAndName(t *testing.T) {
	tests := []struct {
		name       string
		repoUrl    string
		wantOwner  string
		wantRepo   string
		wantErr    bool
		wantErrMsg string
	}{
		{
			name:      "basic repository URL",
			repoUrl:   "https://gitee.com/owner/repo",
			wantOwner: "owner",
			wantRepo:  "repo",
		},
		{
			name:      "repository URL with .git suffix",
			repoUrl:   "https://gitee.com/owner/repo.git",
			wantOwner: "owner",
			wantRepo:  "repo",
		},
		{
			name:      "repository URL with trailing slash",
			repoUrl:   "https://gitee.com/owner/repo/",
			wantOwner: "owner",
			wantRepo:  "repo",
		},
		{
			name:      "repository URL with .git suffix and trailing slash",
			repoUrl:   "https://gitee.com/owner/repo.git/",
			wantOwner: "owner",
			wantRepo:  "repo",
		},
		{
			name:       "repository URL without repository name",
			repoUrl:    "https://gitee.com/owner",
			wantErr:    true,
			wantErrMsg: "multiple path components in repository URL",
		},
		{
			name:       "repository URL with nested path",
			repoUrl:    "https://gitee.com/owner/repo/subdir",
			wantErr:    true,
			wantErrMsg: "multiple path components in repository URL",
		},
		{
			name:       "empty repository URL",
			repoUrl:    "",
			wantErr:    true,
			wantErrMsg: "multiple path components in repository URL",
		},
		{
			name:    "invalid repository URL",
			repoUrl: "http!!://abc",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			owner, repo, err := extractRepoOwnerAndName(tt.repoUrl)

			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected an error, got owner %q and repository %q", owner, repo)
				}
				if tt.wantErrMsg != "" && err.Error() != tt.wantErrMsg {
					t.Fatalf("expected error %q, got %q", tt.wantErrMsg, err.Error())
				}
				return
			}

			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if owner != tt.wantOwner || repo != tt.wantRepo {
				t.Fatalf("got owner %q and repository %q, want owner %q and repository %q", owner, repo, tt.wantOwner, tt.wantRepo)
			}
		})
	}
}
