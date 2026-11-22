package gitee

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/google/go-github/v45/github"
	"github.com/google/go-querystring/query"
)

type Webhook struct {
	Id                  *int    `json:"id,omitempty"`
	CreatedAt           *string `json:"created_at,omitempty"`
	IssuesEvents        *bool   `json:"issues_events,omitempty"`
	MergeRequestsEvents *bool   `json:"merge_requests_events,omitempty"`
	NoteEvents          *bool   `json:"note_events,omitempty"`
	Password            *string `json:"password,omitempty"`
	ProjectId           *int    `json:"project_id,omitempty"`
	PushEvents          *bool   `json:"push_events,omitempty"`
	Result              *string `json:"result,omitempty"`
	ResultCode          *int    `json:"result_code,omitempty"`
	TagPushEvents       *bool   `json:"tag_push_events,omitempty"`
	Title               *string `json:"title,omitempty"`
	URL                 *string `json:"url,omitempty"`
}

func (h *Webhook) GetId() int {
	return *h.Id
}

func (h *Webhook) GetURL() string {
	return *h.URL
}

func (h *Webhook) GetPassword() string {
	return *h.Password
}

type WebhooksService struct {
	*github.RepositoriesService
	client *Client
}

type WebhookListOptions struct {
	Page    *int `url:"page,omitempty"`
	PerPage *int `url:"per_page,omitempty"`
}

func (s *WebhooksService) List(ctx context.Context, owner, repo string, opts *WebhookListOptions) ([]*Webhook, *github.Response, error) {
	endpointUrl, _ := url.Parse(fmt.Sprintf("repos/%v/%v/hooks", owner, repo))
	params, err := query.Values(opts)
	if err != nil {
		return nil, nil, fmt.Errorf("error on parsing webhook list options: %w", err)
	}
	if s.client.accessToken != "" {
		params.Set("access_token", s.client.accessToken)
	}
	endpointUrl.RawQuery = params.Encode()

	req, err := s.client.NewRequest(http.MethodGet, endpointUrl.String(), nil)
	if err != nil {
		return nil, nil, err
	}

	webhooks := new([]*Webhook)
	resp, err := s.client.Do(ctx, req, webhooks)
	if err != nil {
		return nil, resp, err
	}

	return *webhooks, resp, nil
}

type WebhookCreationOptions struct {
	URL                 *string `json:"url,omitempty"`
	Title               *string `json:"title,omitempty"`
	EncryptionType      *int    `json:"encryption_type,omitempty"`
	Password            *string `json:"password,omitempty"`
	PushEvents          *bool   `json:"push_events,omitempty"`
	TagPushEvents       *bool   `json:"tag_push_events,omitempty"`
	IssuesEvents        *bool   `json:"issues_events,omitempty"`
	NoteEvents          *bool   `json:"note_events,omitempty"`
	MergeRequestsEvents *bool   `json:"merge_requests_events,omitempty"`
}

type webhookCreationOptionsWithAccessToken struct {
	AccessToken *string `json:"access_token,omitempty"`
	WebhookCreationOptions
}

func (s *WebhooksService) Create(ctx context.Context, owner, repo string, opts *WebhookCreationOptions) (*Webhook, *github.Response, error) {
	endpointUrl, _ := url.Parse(fmt.Sprintf("repos/%v/%v/hooks", owner, repo))
	optsWithToken := &webhookCreationOptionsWithAccessToken{
		AccessToken:            &s.client.accessToken,
		WebhookCreationOptions: *opts,
	}
	req, err := s.client.NewRequest(http.MethodPost, endpointUrl.String(), optsWithToken)
	if err != nil {
		return nil, nil, err
	}
	webhook := new(Webhook)
	resp, err := s.client.Do(ctx, req, webhook)
	if err != nil {
		return nil, resp, err
	}
	return webhook, resp, nil
}

type WebhookUpdateOptions struct {
	URL                 *string `json:"url,omitempty"`
	Title               *string `json:"title,omitempty"`
	EncryptionType      *int    `json:"encryption_type,omitempty"`
	Password            *string `json:"password,omitempty"`
	PushEvents          *bool   `json:"push_events,omitempty"`
	TagPushEvents       *bool   `json:"tag_push_events,omitempty"`
	IssuesEvents        *bool   `json:"issues_events,omitempty"`
	NoteEvents          *bool   `json:"note_events,omitempty"`
	MergeRequestsEvents *bool   `json:"merge_requests_events,omitempty"`
}

type webhookUpdateOptionsWithAccessToken struct {
	AccessToken *string `json:"access_token,omitempty"`
	WebhookUpdateOptions
}

// Reference: https://gitee.com/api/v5/swagger#/patchV5ReposOwnerRepoHooksId
func (s *WebhooksService) Update(ctx context.Context, owner, path string, id int64, opts *WebhookUpdateOptions) (*Webhook, *github.Response, error) {
	endpointUrl, _ := url.Parse(fmt.Sprintf("repos/%v/%v/hooks/%v", owner, path, id))

	optsWithToken := &webhookUpdateOptionsWithAccessToken{
		AccessToken:          &s.client.accessToken,
		WebhookUpdateOptions: *opts,
	}

	req, err := s.client.NewRequest(http.MethodPatch, endpointUrl.String(), optsWithToken)
	if err != nil {
		return nil, nil, err
	}
	webhook := new(Webhook)
	resp, err := s.client.Do(ctx, req, webhook)
	if err != nil {
		return nil, resp, err
	}
	return webhook, resp, nil
}

// Reference: https://gitee.com/api/v5/swagger#/deleteV5ReposOwnerRepoHooksId
func (s *WebhooksService) Delete(ctx context.Context, owner, repo string, webhookId int) (*github.Response, error) {
	if owner == "" {
		return nil, fmt.Errorf("missing owner")
	}
	if repo == "" {
		return nil, fmt.Errorf("missing repository")
	}
	endpointUrl := fmt.Sprintf("repos/%v/%v/hooks/%v", owner, repo, webhookId)

	req, err := s.client.NewRequest(http.MethodDelete, endpointUrl, nil)
	if err != nil {
		return nil, err
	}
	resp, err := s.client.Do(ctx, req, nil)
	if err != nil {
		return resp, err
	}
	return resp, nil
}
