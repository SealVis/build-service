package gitee

// A package interacting with Gitee Git hosting service.

import (
	"net/http"
	"net/url"

	"github.com/google/go-github/v45/github"
)

const (
	APIVersionPrefix = "/api/v5/"
	DefaultBaseURL   = "https://gitee.com" + APIVersionPrefix
)

// authTokenTransport authenticates requests with a Gitee access token.
// Gitee accepts an access token in the "Authorization: token <token>" header.
type authTokenTransport struct {
	token string
	base  http.RoundTripper
}

func (t *authTokenTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.token == "" {
		return t.base.RoundTrip(req)
	}
	// RoundTripper implementations must not mutate the request they receive.
	clone := req.Clone(req.Context())
	clone.Header.Set("Authorization", "token "+t.token)
	return t.base.RoundTrip(clone)
}

type Client struct {
	*github.Client // Drop this one day

	BranchesService        *BranchesService
	RepositoriesService    *MyRepositoriesService
	RepositoryFilesService *RepositoryFilesService
	PullRequestsService    *PullRequestsService
	WebhooksService        *WebhooksService
}

type ClientOptions struct {
	HttpClient *http.Client
}

// NewClient creates a Gitee API client authenticated with the given access token.
// The token is sent in the "Authorization: token <token>" header.
func NewClient(token, baseUrl string) *Client {
	return NewClientWithOptions(token, baseUrl, ClientOptions{})
}

// NewClientWithOptions creates a Gitee API client authenticated with the given access token,
// using the provided options. The provided HTTP client is copied and is not modified.
func NewClientWithOptions(token, baseUrl string, opts ClientOptions) *Client {
	var httpClient http.Client
	if opts.HttpClient != nil {
		httpClient = *opts.HttpClient
	}

	baseTransport := httpClient.Transport
	if baseTransport == nil {
		baseTransport = http.DefaultTransport
	}
	httpClient.Transport = &authTokenTransport{
		token: token,
		base:  baseTransport,
	}

	var apiBaseUrl *url.URL
	if baseUrl == "" {
		apiBaseUrl, _ = url.Parse(DefaultBaseURL)
	} else {
		apiBaseUrl, _ = url.Parse(baseUrl)
		apiBaseUrl.Path = APIVersionPrefix
	}

	c := &Client{
		Client: github.NewClient(&httpClient),
	}
	c.BaseURL = apiBaseUrl
	c.UploadURL = apiBaseUrl
	c.RepositoriesService = &MyRepositoriesService{client: c}
	c.BranchesService = &BranchesService{client: c}
	c.RepositoryFilesService = &RepositoryFilesService{client: c}
	c.PullRequestsService = &PullRequestsService{client: c}
	c.WebhooksService = &WebhooksService{client: c}
	return c
}
