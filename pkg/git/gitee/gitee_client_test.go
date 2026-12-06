package gitee

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/konflux-ci/build-service/pkg/boerrors"
	lowlevel "github.com/konflux-ci/build-service/pkg/gitee"
)

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestGetBrowseRepositoryAtShaLink(t *testing.T) {
	baseUrl := "https://gitee.foo.com"

	// "{{revision}}" is used in the pipeline generation
	revisionArgument := "{{revision}}"

	expectedEnding := fmt.Sprintf("tree/%s", revisionArgument)
	testCases := []struct {
		TestName string
		RepoUrl  string
		SHA      string
		Result   string
	}{
		{
			TestName: "Basic repository",
			RepoUrl:  fmt.Sprintf("%s/group/repo", baseUrl),
			Result:   fmt.Sprintf("%s/group/repo/%s", baseUrl, expectedEnding),
		},
		{
			TestName: "Repository in a subgroup",
			RepoUrl:  fmt.Sprintf("%s/group/subgroup/repo", baseUrl),
			Result:   fmt.Sprintf("%s/group/subgroup/repo/%s", baseUrl, expectedEnding),
		},
		{
			TestName: "Repository ending with '.git'",
			RepoUrl:  fmt.Sprintf("%s/group/subgroup/repo.git", baseUrl),
			Result:   fmt.Sprintf("%s/group/subgroup/repo/%s", baseUrl, expectedEnding),
		},
	}

	giteeClient, err := NewGiteeClient("", baseUrl)
	if err != nil {
		t.Fatal("Failed to create Gitee client")
	}
	for _, tc := range testCases {
		t.Run(tc.TestName, func(t *testing.T) {
			result := giteeClient.GetBrowseRepositoryAtShaLink(tc.RepoUrl, revisionArgument)
			if result != tc.Result {
				t.Errorf("got %s, want %s", result, tc.Result)
			}
		})
	}
}

func TestNewGiteeClientWithOptionsUsesProvidedHTTPClient(t *testing.T) {
	var (
		used          bool
		authorization string
		requestPath   string
	)
	httpClient := &http.Client{Transport: roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		used = true
		authorization = req.Header.Get("Authorization")
		requestPath = req.URL.Path
		return &http.Response{
			StatusCode: http.StatusOK,
			Header:     http.Header{"Content-Type": []string{"application/json"}},
			Body:       io.NopCloser(strings.NewReader("{}")),
			Request:    req,
		}, nil
	})}

	client, err := NewGiteeClientWithOptions("secret-token", "https://gitee.example.com/", lowlevel.ClientOptions{HttpClient: httpClient})
	if err != nil {
		t.Fatalf("failed to create gitee client: %v", err)
	}

	if _, err := client.getRepositoryInfo("owner", "repo"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if !used {
		t.Error("provided HTTP client was not used")
	}
	if got, want := authorization, "token secret-token"; got != want {
		t.Errorf("got Authorization header %q, want %q", got, want)
	}
	if got, want := requestPath, lowlevel.APIVersionPrefix+"repos/owner/repo"; got != want {
		t.Errorf("got request path %q, want %q", got, want)
	}
}

func TestGetConfiguredGitAppName(t *testing.T) {
	gClient := &GiteeClient{}

	name, slug, appId, err := gClient.GetConfiguredGitAppName()
	if err == nil {
		t.Error("GetConfiguredGitAppName() should return an error")
	}
	if name != "" {
		t.Errorf("GetConfiguredGitAppName() name = %v, want empty string", name)
	}
	if slug != "" {
		t.Errorf("GetConfiguredGitAppName() slug = %v, want empty string", slug)
	}
	if appId != 0 {
		t.Errorf("GetConfiguredGitAppName() app id = %v, want 0", appId)
	}
	if !boerrors.IsBuildOpError(err, boerrors.EGiteeGitAppNotSupported) {
		t.Errorf("GetConfiguredGitAppName() should return BuildOpError with id %d, got %T", boerrors.EGiteeGitAppNotSupported, err)
	}
}

func TestGetAppUserId(t *testing.T) {
	gClient := &GiteeClient{}

	userId, err := gClient.GetAppUserId("username")
	if err == nil {
		t.Error("GetAppUserId() should return an error")
	}
	if userId != 0 {
		t.Errorf("GetAppUserId() userId = %v, want 0", userId)
	}
	if !boerrors.IsBuildOpError(err, boerrors.EGiteeGitAppNotSupported) {
		t.Errorf("GetAppUserId() should return BuildOpError with id %d, got %T", boerrors.EGiteeGitAppNotSupported, err)
	}
}
