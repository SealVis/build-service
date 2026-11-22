package gitee

import (
	"context"
	"fmt"
	"net/http"
	"net/url"

	"github.com/google/go-github/v45/github"
	"github.com/google/go-querystring/query"
)

type PullRequestsService struct {
	client *Client
}

type Reference struct {
	Label      *string         `json:"label,omitempty"`
	Ref        *string         `json:"ref,omitempty"`
	Sha        *string         `json:"sha,omitempty"`
	User       *User           `json:"user,omitempty"`
	Repository *SlimRepository `json:"repo,omitempty"`
}

type PullRequestLinks struct {
	Self           *Link `json:"self,omitempty"`
	Html           *Link `json:"html,omitempty"`
	Issue          *Link `json:"issue,omitempty"`
	Comments       *Link `json:"comments,omitempty"`
	ReviewComments *Link `json:"review_comments,omitempty"`
	ReviewComment  *Link `json:"review_comment,omitempty"`
	Commits        *Link `json:"commits,omitempty"`
}

type ReferencePullRequest struct {
	Number *string `json:"number,omitempty"`
	Title  *string `json:"title,omitempty"`
	State  *string `json:"state,omitempty"`
}

type PullRequest struct {
	Id                *int64                  `json:"id,omitempty"`
	Title             *string                 `json:"title,omitempty"`
	Content           *string                 `json:"content,omitempty"`
	Url               *string                 `json:"url,omitempty"`
	HtmlUrl           *string                 `json:"html_url,omitempty"`
	DiffUrl           *string                 `json:"diff_url,omitempty"`
	PatchUrl          *string                 `json:"patch_url,omitempty"`
	IssueUrl          *string                 `json:"issue_url,omitempty"`
	CommitsUrl        *string                 `json:"commits_url,omitempty"`
	ReviewCommentsUrl *string                 `json:"review_comments_url,omitempty"`
	ReviewCommentUrl  *string                 `json:"review_comment_url,omitempty"`
	CommentsUrl       *string                 `json:"comments_url,omitempty"`
	Number            *int                    `json:"number,omitempty"`
	CloseRelatedIssue *int                    `json:"close_related_issue,omitempty"`
	PruneBranch       *bool                   `json:"prune_branch,omitempty"`
	State             *string                 `json:"state,omitempty"`
	AssigneesNumber   *int                    `json:"assignees_number,omitempty"`
	TestersNumber     *int                    `json:"testers_number,omitempty"`
	Locked            *bool                   `json:"locked,omitempty"`
	CreatedAt         *string                 `json:"created_at,omitempty"`
	UpdatedAt         *string                 `json:"updated_at,omitempty"`
	ClosedAt          *string                 `json:"closed_at,omitempty"`
	Draft             *bool                   `json:"draft,omitempty"`
	MergedAt          *string                 `json:"merged_at,omitempty"`
	SecurityHole      *bool                   `json:"security_hole,omitempty"`
	Mergeable         *bool                   `json:"mergeable,omitempty"`
	CanMergeCheck     *bool                   `json:"can_merge_check,omitempty"`
	Assignees         *[]User                 `json:"assignees,omitempty"`
	Testers           *[]User                 `json:"testers,omitempty"`
	Labels            *[]Label                `json:"labels,omitempty"`
	User              *User                   `json:"user,omitempty"`
	Links             *PullRequestLinks       `json:"_links,omitempty"`
	RefPullRequests   *[]ReferencePullRequest `json:"ref_pull_requests,omitempty"`
	Base              *Reference              `json:"base,omitempty"`
	Head              *Reference              `json:"head,omitempty"`
	Milestone         *Milestone              `json:"milestone,omitempty"`
}

func (pr *PullRequest) GetId() int64 {
	return *pr.Id
}

func (pr *PullRequest) GetHtmlURL() string {
	return *pr.HtmlUrl
}

const (
	PullRequestsSortKeyCreated     = "created"
	PullRequestsSortKeyUpdated     = "updated"
	PullRequestsSortKeyPopularity  = "popularity"
	PullRequestsSortKeyLongRunning = "long-running"

	PullRequestStateOpen   = "open"
	PullRequestStateClosed = "closed"
	PullRequestStateMerged = "merged"
	PullRequestStateAll    = "all"
)

type PullRequestsListOptions struct {
	State           *string `url:"state,omitempty"`            // State, open, closed, merged and all.
	Head            *string `url:"head,omitempty"`             // Source branch name in forms branch or username:branch
	Base            *string `url:"base,omitempty"`             // Target branch name in forms branch or username:branch
	Sort            *string `url:"sort,omitempty"`             // Sort by this field. Valid names are created, updated, popularity and long-running. If omitted, sort by creation time.
	Since           *string `url:"since,omitempty"`            // List pull requests since this datetime which is in ISO8601 format, e.g. 2026-01-01T12:00:00+08:00
	Direction       *string `url:"direction,omitempty"`        // Sort in ASC or DESC. Valid values are asc and desc.
	MilestoneNumber *int64  `url:"milestone_number,omitempty"` // Empty means omitted. It will be converted into an integer during method execution.
	Labels          *string `url:"labels,omitempty"`           // Comma-separated labels
	Page            *int    `url:"page,omitempty"`             // Empty means omitted. It will be converted into an integer during method execution.
	PerPage         *int    `url:"per_page,omitempty"`         // Empty means omitted. It will be converted into an integer during method execution.
	Author          *string `url:"author,omitempty"`
	Assignee        *string `url:"assignee,omitempty"`
	Tester          *string `url:"tester,omitempty"`
}

type pullRequestsListOptionsWithAccessToken struct {
	AccessToken *string `url:"access_token,omitempty"`
	PullRequestsListOptions
}

func (s *PullRequestsService) List(ctx context.Context, owner, repo string, opts *PullRequestsListOptions) ([]*PullRequest, *github.Response, error) {
	endpointUrl, err := url.Parse(fmt.Sprintf("repos/%v/%v/pulls", owner, repo))
	if err != nil {
		return nil, nil, err
	}

	optsWithToken := &pullRequestsListOptionsWithAccessToken{
		AccessToken:             &s.client.accessToken,
		PullRequestsListOptions: *opts,
	}

	values, err := query.Values(optsWithToken)
	if err != nil {
		return nil, nil, fmt.Errorf("error on parsing list options: %w", err)
	}
	endpointUrl.RawQuery = values.Encode()

	req, err := s.client.NewRequest(http.MethodGet, endpointUrl.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	pullRequests := new([]*PullRequest)
	resp, err := s.client.Do(ctx, req, pullRequests)
	if err != nil {
		return nil, resp, err
	}
	return *pullRequests, resp, nil
}

type PullRequestCreationOptions struct {
	Title                 *string `json:"title,omitempty"`
	Head                  *string `json:"head,omitempty"`
	Base                  *string `json:"base,omitempty"`
	Body                  *string `json:"body,omitempty"`
	MilestoneNumber       *int    `json:"milestone_number,omitempty"`
	Labels                *string `json:"labels,omitempty"`
	Issue                 *string `json:"issue,omitempty"`
	Assignees             *string `json:"assignees,omitempty"`
	Testers               *string `json:"testers,omitempty"`
	AssigneesNumber       *int    `json:"assignees_number,omitempty"`
	TestersNumber         *int    `json:"testers_number,omitempty"`
	RefPullRequestNumbers *string `json:"ref_pull_request_numbers,omitempty"`
	PruneSourceBranch     *bool   `json:"prune_source_branch,omitempty"`
	CloseRelatedIssue     *bool   `json:"close_related_issue,omitempty"`
	Draft                 *bool   `json:"drab,omitempty"`
	Squash                *bool   `json:"squash,omitempty"`
	SecurityHole          *bool   `json:"security_hole,omitempty"`
}

func (s *PullRequestsService) Create(ctx context.Context, owner, repo string, opts *PullRequestCreationOptions) (*PullRequest, *github.Response, error) {
	endpointUrl, _ := url.Parse(fmt.Sprintf("repos/%v/%v/pulls", owner, repo))
	if s.client.accessToken != "" {
		params := endpointUrl.Query()
		params.Set("access_token", s.client.accessToken)
		endpointUrl.RawQuery = params.Encode()
	}

	req, err := s.client.NewRequest(http.MethodPost, endpointUrl.String(), opts)
	if err != nil {
		return nil, nil, err
	}
	pullRequest := new(PullRequest)
	resp, err := s.client.Do(ctx, req, pullRequest)
	if err != nil {
		return nil, resp, err
	}
	return pullRequest, resp, nil
}
