package gitee

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

const testAccessToken = "test-access-token"

type roundTripperFunc func(*http.Request) (*http.Response, error)

func (f roundTripperFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

func TestAuthTokenTransport(t *testing.T) {
	var received *http.Request
	base := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		received = req
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("{}")),
			Header:     http.Header{},
			Request:    req,
		}, nil
	})

	t.Run("token is sent in the Authorization header", func(t *testing.T) {
		transport := &authTokenTransport{token: testAccessToken, base: base}
		req := httptest.NewRequest(http.MethodGet, DefaultBaseURL+"repos/o/r", nil)

		resp, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		resp.Body.Close()

		if got, want := received.Header.Get("Authorization"), "token "+testAccessToken; got != want {
			t.Errorf("got Authorization header %q, want %q", got, want)
		}
		if got := req.Header.Get("Authorization"); got != "" {
			t.Errorf("original request was mutated: Authorization header is %q", got)
		}
	})

	t.Run("no header without a token", func(t *testing.T) {
		transport := &authTokenTransport{base: base}
		req := httptest.NewRequest(http.MethodGet, DefaultBaseURL+"repos/o/r", nil)

		resp, err := transport.RoundTrip(req)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		resp.Body.Close()

		if got := received.Header.Get("Authorization"); got != "" {
			t.Errorf("got unexpected Authorization header %q", got)
		}
	})
}

type recordedRequest struct {
	method        string
	path          string
	rawQuery      string
	authorization string
	body          []byte
}

type apiCall struct {
	name   string
	method string
	path   string
	invoke func(context.Context, *Client) error
}

func TestRequestsAreAuthenticatedWithHeader(t *testing.T) {
	var (
		mu       sync.Mutex
		recorded []recordedRequest
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		recorded = append(recorded, recordedRequest{
			method:        r.Method,
			path:          r.URL.Path,
			rawQuery:      r.URL.RawQuery,
			authorization: r.Header.Get("Authorization"),
			body:          body,
		})
		mu.Unlock()

		if strings.Contains(r.URL.Path, "/raw/") {
			w.Header().Set("Content-Disposition", "attachment; filename=pipeline.yaml")
		}
		// List endpoints expect a JSON array, the rest expect a JSON object.
		if r.Method == http.MethodGet && (strings.HasSuffix(r.URL.Path, "/pulls") || strings.HasSuffix(r.URL.Path, "/hooks")) {
			_, _ = w.Write([]byte("[]"))
			return
		}
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()

	branchName := "konflux-component"
	ref := "main"
	content := "content"
	mrTitle := "title"
	mrText := "text"
	mrHead := "konflux-component"
	mrBase := "main"
	commitMessage := "message"
	authorName := "konflux"
	authorEmail := "konflux@no-reply.konflux-ci.dev"
	webhookURL := "https://webhook.example.com"
	webhookSecret := "secret"

	calls := []apiCall{
		{
			name:   "get repository",
			method: http.MethodGet,
			path:   APIVersionPrefix + "repos/owner/repo",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.RepositoriesService.Get(ctx, "owner", "repo")
				return err
			},
		},
		{
			name:   "get branch",
			method: http.MethodGet,
			path:   APIVersionPrefix + "repos/owner/repo/branches/main",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.BranchesService.Get(ctx, "owner", "repo", "main")
				return err
			},
		},
		{
			name:   "create branch",
			method: http.MethodPost,
			path:   APIVersionPrefix + "repos/owner/repo/branches",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.BranchesService.Create(ctx, "owner", "repo", &BranchCreationOptions{
					Reference:  &ref,
					BranchName: &branchName,
				})
				return err
			},
		},
		{
			name:   "list pull requests",
			method: http.MethodGet,
			path:   APIVersionPrefix + "repos/owner/repo/pulls",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.PullRequestsService.List(ctx, "owner", "repo", &PullRequestsListOptions{})
				return err
			},
		},
		{
			name:   "create pull request",
			method: http.MethodPost,
			path:   APIVersionPrefix + "repos/owner/repo/pulls",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.PullRequestsService.Create(ctx, "owner", "repo", &PullRequestCreationOptions{
					Title: &mrTitle,
					Body:  &mrText,
					Head:  &mrHead,
					Base:  &mrBase,
				})
				return err
			},
		},
		{
			name:   "get raw file",
			method: http.MethodGet,
			path:   APIVersionPrefix + "repos/owner/repo/raw/.tekton/pipeline.yaml",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.RepositoryFilesService.GetRawFile(ctx, "owner", "repo", ".tekton/pipeline.yaml", "main")
				return err
			},
		},
		{
			name:   "create file",
			method: http.MethodPost,
			path:   APIVersionPrefix + "repos/owner/repo/contents/.tekton/pipeline.yaml",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.RepositoryFilesService.CreateFile(ctx, "owner", "repo", ".tekton/pipeline.yaml", &FileCreationOptions{
					Content:        &content,
					Branch:         &ref,
					Message:        &commitMessage,
					AuthorName:     &authorName,
					AuthorEmail:    &authorEmail,
					CommitterName:  &authorName,
					CommitterEmail: &authorEmail,
				})
				return err
			},
		},
		{
			name:   "update file",
			method: http.MethodPut,
			path:   APIVersionPrefix + "repos/owner/repo/contents/.tekton/pipeline.yaml",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.RepositoryFilesService.UpdateFile(ctx, "owner", "repo", ".tekton/pipeline.yaml", &FileUpdateOptions{
					Content: &content,
					Branch:  &ref,
					Message: &commitMessage,
				})
				return err
			},
		},
		{
			name:   "delete file",
			method: http.MethodDelete,
			path:   APIVersionPrefix + "repos/owner/repo/contents/.tekton/pipeline.yaml",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.RepositoryFilesService.DeleteFile(ctx, "owner", "repo", ".tekton/pipeline.yaml", &FileDeletionOptions{
					Branch:  &ref,
					Message: &commitMessage,
				})
				return err
			},
		},
		{
			name:   "get file info",
			method: http.MethodGet,
			path:   APIVersionPrefix + "repos/owner/repo/contents/.tekton/pipeline.yaml",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.RepositoryFilesService.GetFileInfo(ctx, "owner", "repo", ".tekton/pipeline.yaml", "main")
				return err
			},
		},
		{
			name:   "compare branches",
			method: http.MethodGet,
			path:   APIVersionPrefix + "repos/owner/repo/compare/main...konflux-component",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.RepositoriesService.Compare(ctx, "owner", "repo", "main", "konflux-component", &CompareOptions{})
				return err
			},
		},
		{
			name:   "list webhooks",
			method: http.MethodGet,
			path:   APIVersionPrefix + "repos/owner/repo/hooks",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.WebhooksService.List(ctx, "owner", "repo", &WebhookListOptions{})
				return err
			},
		},
		{
			name:   "create webhook",
			method: http.MethodPost,
			path:   APIVersionPrefix + "repos/owner/repo/hooks",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.WebhooksService.Create(ctx, "owner", "repo", &WebhookCreationOptions{
					URL:      &webhookURL,
					Password: &webhookSecret,
				})
				return err
			},
		},
		{
			name:   "update webhook",
			method: http.MethodPatch,
			path:   APIVersionPrefix + "repos/owner/repo/hooks/42",
			invoke: func(ctx context.Context, c *Client) error {
				_, _, err := c.WebhooksService.Update(ctx, "owner", "repo", 42, &WebhookUpdateOptions{
					URL:      &webhookURL,
					Password: &webhookSecret,
				})
				return err
			},
		},
		{
			name:   "delete webhook",
			method: http.MethodDelete,
			path:   APIVersionPrefix + "repos/owner/repo/hooks/42",
			invoke: func(ctx context.Context, c *Client) error {
				_, err := c.WebhooksService.Delete(ctx, "owner", "repo", 42)
				return err
			},
		},
	}

	ctx := context.Background()
	client := NewClient(testAccessToken, srv.URL+APIVersionPrefix)
	for _, call := range calls {
		if err := call.invoke(ctx, client); err != nil {
			t.Fatalf("%s: unexpected error: %v", call.name, err)
		}
	}

	mu.Lock()
	defer mu.Unlock()

	if got, want := len(recorded), len(calls); got != want {
		t.Fatalf("got %d recorded requests, want %d", got, want)
	}
	for i, call := range calls {
		req := recorded[i]

		if req.method != call.method {
			t.Errorf("%s: got method %q, want %q", call.name, req.method, call.method)
		}
		if req.path != call.path {
			t.Errorf("%s: got path %q, want %q", call.name, req.path, call.path)
		}
		if got, want := req.authorization, "token "+testAccessToken; got != want {
			t.Errorf("%s: got Authorization header %q, want %q", call.name, got, want)
		}
		if strings.Contains(req.rawQuery, "access_token") || strings.Contains(req.rawQuery, testAccessToken) {
			t.Errorf("%s: token leaked into query string %q", call.name, req.rawQuery)
		}
		if strings.Contains(string(req.body), testAccessToken) || hasAccessTokenField(req.body) {
			t.Errorf("%s: token leaked into request body %q", call.name, string(req.body))
		}
	}
}

func TestNewClientWithOptionsDoesNotModifyCallerHTTPClient(t *testing.T) {
	var used bool
	customTransport := roundTripperFunc(func(req *http.Request) (*http.Response, error) {
		used = true
		if got, want := req.Header.Get("Authorization"), "token "+testAccessToken; got != want {
			t.Errorf("got Authorization header %q, want %q", got, want)
		}
		return &http.Response{
			StatusCode: http.StatusOK,
			Body:       io.NopCloser(strings.NewReader("{}")),
			Header:     http.Header{},
			Request:    req,
		}, nil
	})
	httpClient := &http.Client{Transport: customTransport}

	client := NewClientWithOptions(testAccessToken, DefaultBaseURL, ClientOptions{HttpClient: httpClient})
	if _, ok := httpClient.Transport.(*authTokenTransport); ok {
		t.Error("caller's HTTP client transport was modified")
	}

	req, err := client.NewRequest(http.MethodGet, "repos/owner/repo", nil)
	if err != nil {
		t.Fatalf("failed to create request: %v", err)
	}
	resp, err := client.Do(context.Background(), req, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	resp.Body.Close()

	if !used {
		t.Error("custom transport was not used")
	}
}

func hasAccessTokenField(body []byte) bool {
	if len(body) == 0 {
		return false
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return false
	}
	_, found := payload["access_token"]
	return found
}
