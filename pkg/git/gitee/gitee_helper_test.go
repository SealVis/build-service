package gitee

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/go-github/v45/github"

	"github.com/konflux-ci/build-service/pkg/boerrors"
	lowlevel "github.com/konflux-ci/build-service/pkg/gitee"
)

func TestGetBaseUrl(t *testing.T) {
	var params = []struct {
		in  string
		out string
		err error
	}{
		{
			"https://gitee.example.com/rhtap/tenants-config.git",
			"https://gitee.example.com/",
			nil,
		},
		{
			"https://gitee.com/projectname",
			"https://gitee.com/",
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

func TestGetBaseUrlFailToParseUrl(t *testing.T) {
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

func TestGetBaseUrlMissingSchema(t *testing.T) {
	var params = []struct {
		in  string
		out string
	}{
		{
			"gitee.com",
			"",
		},
		{
			"gitee.example.com",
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

func TestGetBaseUrlMissingHost(t *testing.T) {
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

func giteeAPIError(t *testing.T, message string) *github.ErrorResponse {
	t.Helper()
	response := &http.Response{
		StatusCode: http.StatusUnauthorized,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(fmt.Sprintf(`{"message":%q}`, message))),
		Request:    httptest.NewRequest(http.MethodGet, lowlevel.DefaultBaseURL+"repos/owner/repo", nil),
	}
	originErr, ok := github.CheckResponse(response).(*github.ErrorResponse)
	if !ok {
		t.Fatalf("expected *github.ErrorResponse, got %T", originErr)
	}
	return originErr
}

func TestIsGiteeInsufficientScopeError(t *testing.T) {
	tests := []struct {
		name string
		err  error
		want bool
	}{
		{
			name: "missing projects scope",
			err:  giteeAPIError(t, "401 Unauthorized: no 'projects' scope"),
			want: true,
		},
		{
			name: "different missing scope",
			err:  giteeAPIError(t, "401 Unauthorized: no 'pull_requests' scope"),
			want: true,
		},
		{
			name: "empty scope",
			err:  giteeAPIError(t, "401 Unauthorized: no '' scope"),
			want: false,
		},
		{
			name: "different status",
			err:  giteeAPIError(t, "403 Forbidden: no 'projects' scope"),
			want: false,
		},
		{
			name: "wrapped Gitee API error",
			err:  fmt.Errorf("wrapped: %w", giteeAPIError(t, "401 Unauthorized: no 'projects' scope")),
			want: true,
		},
		{
			name: "unauthorized",
			err:  giteeAPIError(t, "401 Unauthorized: Access token is invalid"),
			want: false,
		},
		{
			name: "non Gitee API error",
			err:  errors.New("401 Unauthorized: no 'projects' scope"),
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := isGiteeInsufficientScopeError(tt.err); got != tt.want {
				t.Errorf("isGiteeInsufficientScopeError() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestRefineGitHostingServiceError(t *testing.T) {
	originErr := errors.New("original error")

	tests := []struct {
		name         string
		response     *http.Response
		originErr    error
		wantErrorID  boerrors.BOErrorId
		wantOriginal bool
	}{
		{
			name:        "401 unauthorized",
			response:    &http.Response{StatusCode: http.StatusUnauthorized},
			originErr:   giteeAPIError(t, "401 Unauthorized: Access token is invalid"),
			wantErrorID: boerrors.EGiteeTokenUnauthorized,
		},
		{
			name:        "401 insufficient scope",
			response:    &http.Response{StatusCode: http.StatusUnauthorized},
			originErr:   giteeAPIError(t, "401 Unauthorized: no 'projects' scope"),
			wantErrorID: boerrors.EGiteeTokenInsufficientScope,
		},
		{
			name:        "403 insufficient scope",
			response:    &http.Response{StatusCode: http.StatusForbidden},
			originErr:   originErr,
			wantErrorID: boerrors.EGiteeTokenInsufficientScope,
		},
		{
			name:         "other status returns original error",
			response:     &http.Response{StatusCode: http.StatusInternalServerError},
			originErr:    originErr,
			wantOriginal: true,
		},
		{
			name:         "nil response returns original error",
			response:     nil,
			originErr:    originErr,
			wantOriginal: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := refineGitHostingServiceError(tt.response, tt.originErr)
			if tt.wantOriginal {
				if err != tt.originErr {
					t.Fatalf("expected original error, got %T", err)
				}
				return
			}
			if !boerrors.IsBuildOpError(err, tt.wantErrorID) {
				t.Fatalf("expected BuildOpError with id %d, got %T", tt.wantErrorID, err)
			}
		})
	}
}
