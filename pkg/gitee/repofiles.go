package gitee

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/google/go-github/v45/github"
	"github.com/google/go-querystring/query"
)

type RepositoryFile struct {
	FileName string
	Content  string
	Length   int64
}

type RepositoryFilesService struct {
	client *Client
}

// GetRawFile fetches a file of a specific revision from repository specified by argument owner and repo.
// Argument revision can be a branch, tag and commit, and even an empty string which means fetch file from the default branch.
// Reference: https://gitee.com/api/v5/swagger#/getV5ReposOwnerRepoRawPath
func (s *RepositoryFilesService) GetRawFile(ctx context.Context, owner, repo, path, ref string) (*RepositoryFile, *github.Response, error) {
	urlPath := fmt.Sprintf("repos/%v/%v/raw/%v", owner, repo, path)
	endpointUrl, _ := url.Parse(urlPath)
	params := endpointUrl.Query()
	if ref != "" {
		params.Set("ref", ref)
	}
	endpointUrl.RawQuery = params.Encode()

	req, err := s.client.NewRequest(http.MethodGet, endpointUrl.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	buf := new(strings.Builder)
	resp, err := s.client.Do(ctx, req, buf)
	if err != nil {
		return nil, resp, err
	}

	var headerVal string
	headerVal = resp.Header.Get("content-disposition")
	fileName := strings.TrimPrefix(headerVal, "attachment; ")
	fileName = strings.Split(fileName, "=")[1]
	headerVal = resp.Header.Get("content-length")
	contentLength, err := strconv.ParseInt(headerVal, 10, 64)
	if err != nil {
		return nil, resp, errors.New("invalid content-length: " + headerVal)
	}
	repoFile := &RepositoryFile{
		FileName: fileName,
		Content:  buf.String(),
		Length:   contentLength,
	}
	return repoFile, resp, nil
}

type SlimLinks struct {
	Self *string `json:"self,omitempty"`
	Html *string `json:"html,omitempty"`
}

type Person struct {
	Name  *string `json:"name,omitempty"`
	Email *string `json:"email,omitempty"`
	Date  *string `json:"date,omitempty"`
}

type Tree struct {
	Sha *string `json:"sha,omitempty"`
	Url *string `json:"url,omitempty"`
}

type Content struct {
	Name    *string    `json:"name,omitempty"`
	Path    *string    `json:"path,omitempty"`
	Size    int64      `json:"size,omitempty"`
	Sha     *string    `json:"sha,omitempty"`
	Type    *string    `json:"type,omitempty"`
	URL     *string    `json:"url,omitempty"`
	HtmlURL *string    `json:"html_url,omitempty"`
	Links   *SlimLinks `json:"_links,omitempty"`
}

type CreationCommit struct {
	Sha       *string `json:"sha,omitempty"`
	Message   *string `json:"message,omitempty"`
	Author    *Person `json:"author,omitempty"`
	Committer *Person `json:"committer,omitempty"`
	Tree      *Tree   `json:"tree,omitempty"`
}

type FileOperationResult struct {
	Content *Content        `json:"content,omitempty"`
	Commit  *CreationCommit `json:"commit,omitempty"`
}

type FileCreationOptions struct {
	Content        *string `json:"content,omitempty"`
	Branch         *string `json:"branch,omitempty"`
	Message        *string `json:"message,omitempty"`
	CommitterName  *string `json:"committer[name],omitempty"`
	CommitterEmail *string `json:"commiter[email],omitempty"`
	AuthorName     *string `json:"author[name],omitempty"`
	AuthorEmail    *string `json:"author[email],omitempty"`
}

type fileCreationOptionsWithAccessToken struct {
	AccessToken *string `json:"access_token,omitempty"`
	FileCreationOptions
}

// CreateFile creates a file at specified revision.
// Reference: https://gitee.com/api/v5/swagger#/postV5ReposOwnerRepoContentsPath
func (s *RepositoryFilesService) CreateFile(ctx context.Context, owner, repo, path string, opts *FileCreationOptions) (*FileOperationResult, *github.Response, error) {
	endpointUrl, _ := url.Parse(fmt.Sprintf("repos/%s/%s/contents/%s", owner, repo, path))

	optsWithToken := &fileCreationOptionsWithAccessToken{
		AccessToken:         &s.client.accessToken,
		FileCreationOptions: *opts,
	}

	req, err := s.client.NewRequest(http.MethodPost, endpointUrl.String(), optsWithToken)
	if err != nil {
		return nil, nil, err
	}

	fci := new(FileOperationResult)
	resp, err := s.client.Do(ctx, req, fci)
	if err != nil {
		return nil, resp, err
	}
	return fci, resp, nil
}

type FileUpdateOptions struct {
	Content        *string `json:"content,omitempty"`
	Sha            *string `json:"sha,omitempty"`
	Branch         *string `json:"branch,omitempty"`
	Message        *string `json:"message,omitempty"`
	CommitterName  *string `json:"committer[name],omitempty"`
	CommitterEmail *string `json:"commiter[email],omitempty"`
	AuthorName     *string `json:"author[name],omitempty"`
	AuthorEmail    *string `json:"author[email],omitempty"`
}

type fileUpdateOptionsWithAccessToken struct {
	AccessToken *string `json:"access_token,omitempty"`
	FileUpdateOptions
}

// UpdateFile updates a file.
// Reference: https://gitee.com/api/v5/swagger#/putV5ReposOwnerRepoContentsPath
func (s *RepositoryFilesService) UpdateFile(ctx context.Context, owner, repo, path string, opts *FileUpdateOptions) (*FileOperationResult, *github.Response, error) {
	endpointUrl, _ := url.Parse(fmt.Sprintf("repos/%s/%s/contents/%s", owner, repo, path))

	optsWithToken := &fileUpdateOptionsWithAccessToken{
		AccessToken:       &s.client.accessToken,
		FileUpdateOptions: *opts,
	}

	req, err := s.client.NewRequest(http.MethodPut, endpointUrl.String(), optsWithToken)
	if err != nil {
		return nil, nil, err
	}

	fci := new(FileOperationResult)
	resp, err := s.client.Do(ctx, req, fci)
	if err != nil {
		return nil, resp, err
	}
	return fci, resp, nil
}

type FileDeletionOptions struct {
	Sha            *string `url:"sha,omitempty"`
	Branch         *string `url:"branch,omitempty"`
	Message        *string `url:"message,omitempty"`
	CommitterName  *string `url:"committer[name],omitempty"`
	CommitterEmail *string `url:"commiter[email],omitempty"`
	AuthorName     *string `url:"author[name],omitempty"`
	AuthorEmail    *string `url:"author[email],omitempty"`
}

// DeleteFile deletes a file.
// Reference: https://gitee.com/api/v5/swagger#/deleteV5ReposOwnerRepoContentsPath
func (s *RepositoryFilesService) DeleteFile(ctx context.Context, owner, repo, path string, opts *FileDeletionOptions) (*FileOperationResult, *github.Response, error) {
	endpointUrl, _ := url.Parse(fmt.Sprintf("repos/%s/%s/contents/%s", owner, repo, path))

	queryParams, err := query.Values(opts)
	if err != nil {
		return nil, nil, fmt.Errorf("error on parsing deletion options: %w", err)
	}
	if s.client.accessToken != "" {
		queryParams.Set("access_token", s.client.accessToken)
	}
	endpointUrl.RawQuery = queryParams.Encode()

	req, err := s.client.NewRequest(http.MethodDelete, endpointUrl.String(), nil)
	if err != nil {
		return nil, nil, err
	}

	fci := new(FileOperationResult)
	resp, err := s.client.Do(ctx, req, fci)
	if err != nil {
		return nil, resp, err
	}
	return fci, resp, nil
}

type RepositoryFileInfo struct {
	Type        *string    `json:"type,omitempty"`
	Encoding    *string    `json:"encoding,omitempty"`
	Size        *int64     `json:"size,omitempty"`
	Name        *string    `json:"name,omitempty"`
	Path        *string    `json:"path,omitempty"`
	Content     *string    `json:"content,omitempty"`
	Sha         *string    `json:"sha,omitempty"`
	URL         *string    `json:"url,omitempty"`
	HtmlURL     *string    `json:"html_url,omitempty"`
	DownloadURL *string    `json:"download_url,omitempty"`
	Links       *SlimLinks `json:"_links,omitempty"`
}

// Reference https://gitee.com/api/v5/swagger#/getV5ReposOwnerRepoContents(Path)
func (s *RepositoryFilesService) GetFileInfo(ctx context.Context, owner, repo, path, ref string) (*RepositoryFileInfo, *github.Response, error) {
	urlPath := fmt.Sprintf("repos/%v/%v/contents/%v", owner, repo, path)
	endpointUrl, _ := url.Parse(urlPath)
	params := endpointUrl.Query()
	if s.client.accessToken != "" {
		params.Set("access_token", s.client.accessToken)
	}
	if ref != "" {
		params.Set("ref", ref)
	}
	endpointUrl.RawQuery = params.Encode()

	req, err := s.client.NewRequest(http.MethodGet, endpointUrl.String(), nil)
	if err != nil {
		return nil, nil, err
	}
	fileInfo := new(RepositoryFileInfo)
	resp, err := s.client.Do(ctx, req, fileInfo)
	if err != nil {
		return nil, resp, err
	}
	return fileInfo, resp, nil
}
