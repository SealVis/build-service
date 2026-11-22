package gitee

// A package interacting with Gitee Git hosting service.

import (
	"net/http"
	"net/url"

	"github.com/google/go-github/v45/github"
)

const DefaultBaseURL = "https://gitee.com/api/v5/"

type RequestDataGenerator interface {
	Validate() error
	ConstructEndpointUrl(accessToken string) *url.URL
	MakeRequestData(accessToken string) map[string]string
	RequestMethod() string
}

type Client struct {
	*github.Client // Drop this one day

	accessToken string
	client      *http.Client

	BranchesService        *BranchesService
	RepositoriesService    *MyRepositoriesService
	RepositoryFilesService *RepositoryFilesService
	PullRequestsService    *PullRequestsService
	WebhooksService        *WebhooksService
}

type ClientOptions struct {
	HttpClient  *http.Client
	AccessToken string
}

func NewClient(token, baseUrl string) *Client {
	httpClient := &http.Client{}
	var apiBaseUrl *url.URL
	if baseUrl == "" {
		apiBaseUrl, _ = url.Parse(DefaultBaseURL)
	} else {
		apiBaseUrl, _ = url.Parse(baseUrl)
	}

	c := &Client{
		Client:      github.NewClient(httpClient),
		client:      httpClient,
		accessToken: token,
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
