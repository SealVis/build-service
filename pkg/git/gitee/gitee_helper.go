/*
Copyright 2026 Chenxiong Qi

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package gitee

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strings"

	"net/url"

	"github.com/konflux-ci/build-service/pkg/boerrors"
	gp "github.com/konflux-ci/build-service/pkg/git/gitprovider"
	"github.com/tkdchen/gitee-gogo/gitee"
)

type FailedToParseUrlError struct {
	url string
	err string
}

func (e FailedToParseUrlError) Error() string {
	return fmt.Sprintf("Failed to parse url: %s, error: %s", e.url, e.err)
}

type MissingSchemaError struct {
	url string
}

func (e MissingSchemaError) Error() string {
	return fmt.Sprintf("Failed to detect schema in url %s", e.url)
}

type MissingHostError struct {
	url string
}

func (e MissingHostError) Error() string {
	return fmt.Sprintf("Failed to detect host in url %s", e.url)
}

// extractRepoOwnerAndName extracts owner and repository name from given repoUrl
func extractRepoOwnerAndName(repoUrl string) (string, string, error) {
	url, err := url.Parse(repoUrl)
	if err != nil {
		return "", "", err
	}
	path := strings.TrimSuffix(strings.Trim(url.Path, "/"), ".git")
	parts := strings.SplitN(path, "/", 3)
	if len(parts) != 2 {
		return "", "", errors.New("multiple path components in repository URL")
	}
	return parts[0], parts[1], nil
}

func GetBaseUrl(repoUrl string) (string, error) {
	url, err := url.Parse(repoUrl)
	if err != nil {
		return "", FailedToParseUrlError{url: repoUrl, err: err.Error()}
	}

	if url.Scheme == "" {
		return "", MissingSchemaError{repoUrl}
	}

	if url.Host == "" {
		return "", MissingHostError{repoUrl}
	}

	// The Gitee client library expects the base url to have a trailing slash
	return fmt.Sprintf("%s://%s/", url.Scheme, url.Host), nil
}

// refineGitHostingServiceError generates expected permanent error from Gitee response.
// If no one is detected, the original error will be returned.
// refineGitHostingServiceError should be called just after every Gitee API call.
func refineGitHostingServiceError(response *http.Response, originErr error) error {
	if response == nil {
		return originErr
	}
	switch response.StatusCode {
	case http.StatusUnauthorized:
		if isGiteeInsufficientScopeError(originErr) {
			return boerrors.NewBuildOpError(boerrors.EGiteeTokenInsufficientScope, originErr)
		}
		return boerrors.NewBuildOpError(boerrors.EGiteeTokenUnauthorized, originErr)
	case http.StatusForbidden:
		return boerrors.NewBuildOpError(boerrors.EGiteeTokenInsufficientScope, originErr)
	default:
		return originErr
	}
}

// giteeInsufficientScopePattern matches Gitee API error messages indicating that
// the access token lacks the required scope, e.g. "401 Unauthorized: no 'projects' scope".
var giteeInsufficientScopePattern = regexp.MustCompile(`^401 Unauthorized: no '[^']+' scope$`)

// isGiteeInsufficientScopeError reports whether the error returned by the Gitee API
// indicates that the access token lacks the required scope. Gitee responds with 401
// in this case as well, e.g. "401 Unauthorized: no 'projects' scope".
func isGiteeInsufficientScopeError(err error) bool {
	var errorResponse *gitee.ErrorResponse
	if !errors.As(err, &errorResponse) {
		return false
	}
	return giteeInsufficientScopePattern.MatchString(errorResponse.Message)
}

func (g *GiteeClient) getBranch(owner, repo, branchName string) (*gitee.Branch, error) {
	branch, resp, err := g.client.BranchesService.Get(g.ctx, owner, repo, branchName)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 {
		return nil, nil
	}
	return branch, nil
}

func (g *GiteeClient) branchExist(owner, repo, branchName string) (bool, error) {
	giteeBranch, err := g.getBranch(owner, repo, branchName)
	if err != nil {
		return false, err
	}
	return giteeBranch != nil, nil
}

func (g *GiteeClient) createBranch(owner, repo, branchName, baseBranchName string) error {
	opts := &gitee.BranchCreationOptions{
		Reference:  &baseBranchName,
		BranchName: &branchName,
	}
	if _, resp, err := g.client.BranchesService.Create(g.ctx, owner, repo, opts); err != nil {
		return refineGitHostingServiceError(resp.Response, err)
	}
	return nil
}

func (g *GiteeClient) deleteBranch(owner, repo, branchName string) (bool, error) {
	_, _, err := g.client.BranchesService.Delete(g.ctx, owner, repo, branchName)
	return false, err
}

func (g *GiteeClient) getDefaultBranch(owner, repo string) (string, error) {
	giteeRepo, resp, err := g.client.RepositoriesService.Get(g.ctx, owner, repo)
	if err != nil {
		if resp != nil {
			err = refineGitHostingServiceError(resp.Response, err)
		}
		return "", err
	}
	return giteeRepo.GetDefaultBranch(), nil
}

// downloadFileContent retrieves requested file.
// filePath must be the full path to the file.
func (g *GiteeClient) downloadFileContent(owner, repo, branchName, filePath string) ([]byte, error) {
	repoFile, resp, err := g.client.RepositoryFilesService.GetRawFile(g.ctx, owner, repo, filePath, branchName)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode == 404 {
		return nil, fmt.Errorf("not found")
	}
	return []byte(repoFile.Content), nil
}

func (g *GiteeClient) filesUpToDate(owner, repo, branchName string, files []gp.RepositoryFile) (bool, error) {
	for _, file := range files {
		fileContent, err := g.downloadFileContent(owner, repo, branchName, file.FullPath)
		if err != nil {
			if strings.Contains(err.Error(), "not found") {
				// File not found
				return false, nil
			}
			return false, err
		}
		if !bytes.Equal(fileContent, file.Content) {
			return false, nil
		}
	}
	return true, nil
}

// checkFilesExistence checks if given files exist under specified directory.
// Returns subset of given files which exist.
func (g *GiteeClient) checkFilesExistence(owner, repo, branchName string, files []gp.RepositoryFile) ([]gp.RepositoryFile, error) {
	var existingFiles []gp.RepositoryFile

	for _, fileInfo := range files {
		_, resp, err := g.client.RepositoryFilesService.GetRawFile(g.ctx, owner, repo, fileInfo.FullPath, branchName)
		if err != nil {
			if resp.StatusCode == http.StatusNotFound {
				continue
			}
			return nil, err
		}
		if resp.StatusCode == http.StatusOK {
			existingFiles = append(existingFiles, fileInfo)
		}
	}

	return existingFiles, nil
}

func (g *GiteeClient) commitFilesIntoBranch(owner, repo, branchName, commitMessage, authorName, authorEmail string, signedOff bool, files []gp.RepositoryFile) error {
	if signedOff {
		commitMessage = fmt.Sprintf("%s\n\nSigned-off-by: %s <%s>", commitMessage, authorName, authorEmail)
	}
	type ExistingFileInfo struct {
		OriginRef      *gp.RepositoryFile
		EncodedContent string
		Sha            string
	}
	var existingFiles []ExistingFileInfo
	for _, repoFileInfo := range files {
		contentInBase64 := base64.StdEncoding.EncodeToString(repoFileInfo.Content)
		creationOpts := &gitee.FileCreationOptions{
			Branch:      &branchName,
			Message:     &commitMessage,
			AuthorName:  &authorName,
			AuthorEmail: &authorEmail,
			Content:     &contentInBase64,
		}
		result, resp, err := g.client.RepositoryFilesService.CreateFile(g.ctx, owner, repo, repoFileInfo.FullPath, creationOpts)
		if err != nil {
			if resp.StatusCode == http.StatusBadRequest {
				body := struct {
					Message string `json:"message,omitempty"`
				}{}
				defer resp.Body.Close()
				if decodeErr := json.NewDecoder(resp.Body).Decode(&body); decodeErr != nil {
					return fmt.Errorf("json decode response: %w", err)
				} else {
					if body.Message == "文件名已存在" {
						// Remember existing file in order to update later.
						existingFiles = append(existingFiles, ExistingFileInfo{
							OriginRef:      &repoFileInfo,
							EncodedContent: contentInBase64,
							Sha:            *result.Content.Sha,
						})
					} else {
						return fmt.Errorf("got response 400 but it is not due to an existing file: %v", err)
					}
				}
			} else {
				return err
			}
		}
	}

	for _, existingFile := range existingFiles {
		updateOpts := gitee.FileUpdateOptions{
			Branch:      &branchName,
			Message:     &commitMessage,
			AuthorName:  &authorName,
			AuthorEmail: &authorEmail,
			Content:     &existingFile.EncodedContent,
			Sha:         &existingFile.Sha,
		}
		_, _, err := g.client.RepositoryFilesService.UpdateFile(g.ctx, owner, repo, existingFile.OriginRef.FullPath, &updateOpts)
		if err != nil {
			return fmt.Errorf("error on updating file %s: %v", existingFile.OriginRef.FullPath, err)
		}
	}

	return nil
}

// Creates commit into specified branch that deletes given files.
func (g *GiteeClient) addDeleteCommitToBranch(owner, repo, branchName, authorName, authorEmail, commitMessage string, signedOff bool, files []gp.RepositoryFile) error {
	if signedOff {
		commitMessage = fmt.Sprintf("%s\n\nSigned-off-by: %s <%s>", commitMessage, authorName, authorEmail)
	}

	for _, repoFileInfo := range files {
		contentInBase64 := base64.StdEncoding.EncodeToString(repoFileInfo.Content)
		deletionOpts := &gitee.FileDeletionOptions{
			Branch:      &branchName,
			Message:     &commitMessage,
			AuthorName:  &authorName,
			AuthorEmail: &authorEmail,
			Sha:         &contentInBase64,
		}
		_, resp, err := g.client.RepositoryFilesService.DeleteFile(g.ctx, owner, repo, repoFileInfo.FullPath, deletionOpts)
		if err != nil {
			return refineGitHostingServiceError(resp.Response, err)
		}
	}

	return nil
}

func (g *GiteeClient) diffNotEmpty(owner, repo, branchName, baseBranchName string) (bool, error) {
	straight := false
	opts := &gitee.CompareOptions{
		Straight: &straight,
	}
	cmpres, _, err := g.client.RepositoriesService.Compare(g.ctx, owner, repo, baseBranchName, branchName, opts)
	if err != nil {
		return false, err
	}
	return len(cmpres.GetFiles()) > 0, nil
}

func (g *GiteeClient) findMergeRequestByBranches(owner, repo, branch, targetBranch string) (*gitee.PullRequest, error) {
	var stateOpen = gitee.PullRequestStateOpen
	opts := &gitee.PullRequestsListOptions{
		State: &stateOpen,
		Head:  &branch,
		Base:  &targetBranch,
	}
	pulls, resp, err := g.client.PullRequestsService.List(g.ctx, owner, repo, opts)
	if err != nil {
		return nil, refineGitHostingServiceError(resp.Response, err)
	}
	switch len(pulls) {
	case 0:
		return nil, nil
	case 1:
		return pulls[0], nil
	default:
		return nil, fmt.Errorf("failed to find merge request by branch: %d matches found", len(pulls))
	}
}

func (g *GiteeClient) createPullRequestWithinRepository(owner, repo, branchName, baseBranchName, mrTitle, mrText string) (string, error) {
	opts := &gitee.PullRequestCreationOptions{
		Title: &mrTitle,
		Body:  &mrText,
		Head:  &branchName,
		Base:  &baseBranchName,
	}
	pr, resp, err := g.client.PullRequestsService.Create(g.ctx, owner, repo, opts)
	if err != nil {
		if resp == nil {
			return "", err
		}
		return "", refineGitHostingServiceError(resp.Response, err)
	}
	return pr.GetHtmlURL(), nil
}

func (g *GiteeClient) getWebhookByTargetUrl(owner, repo, webhookTargetUrl string) (*gitee.Webhook, error) {
	opts := &gitee.WebhookListOptions{}
	webhooks, resp, err := g.client.WebhooksService.List(g.ctx, owner, repo, opts)
	if err != nil {
		if resp == nil {
			return nil, err
		}
		return nil, refineGitHostingServiceError(resp.Response, err)
	}
	for _, webhook := range webhooks {
		if webhook.GetURL() == webhookTargetUrl {
			return webhook, nil
		}
	}
	// Webhook with the given URL not found
	return nil, nil
}

func (g *GiteeClient) createPaCWebhook(owner, repo, webhookTargetUrl, webhookSecret string) (*gitee.Webhook, error) {
	opts := getPaCWebhookOpts(webhookTargetUrl, webhookSecret)
	hook, resp, err := g.client.WebhooksService.Create(g.ctx, owner, repo, opts)
	return hook, refineGitHostingServiceError(resp.Response, err)
}

func (g *GiteeClient) updatePaCWebhook(owner, repo string, webhookId int, webhookTargetUrl, webhookSecret string) (*gitee.Webhook, error) {
	opts := getPaCWebhookUpdateOpts(webhookTargetUrl, webhookSecret)
	hook, resp, err := g.client.WebhooksService.Update(g.ctx, owner, repo, int64(webhookId), opts)
	return hook, refineGitHostingServiceError(resp.Response, err)
}

func (g *GiteeClient) deleteWebhook(owner, repo string, webhookId int) error {
	resp, err := g.client.WebhooksService.Delete(g.ctx, owner, repo, webhookId)
	if resp == nil {
		return err
	}
	if resp.StatusCode == 404 {
		return nil
	}
	return refineGitHostingServiceError(resp.Response, err)
}

func getPaCWebhookOpts(webhookTargetUrl, webhookSecret string) *gitee.WebhookCreationOptions {
	mergeRequestsEvents := true
	pushEvents := true
	noteEvents := true
	tagEvents := true
	encryptionType := 0
	issuesEvents := false

	return &gitee.WebhookCreationOptions{
		URL:                 &webhookTargetUrl,
		Password:            &webhookSecret,
		EncryptionType:      &encryptionType,
		MergeRequestsEvents: &mergeRequestsEvents,
		PushEvents:          &pushEvents,
		NoteEvents:          &noteEvents,
		TagPushEvents:       &tagEvents,
		IssuesEvents:        &issuesEvents,
	}
}

func getPaCWebhookUpdateOpts(webhookTargetUrl, webhookSecret string) *gitee.WebhookUpdateOptions {
	mergeRequestsEvents := true
	pushEvents := true
	noteEvents := true
	tagEvents := true
	encryptionType := 0
	issuesEvents := false

	return &gitee.WebhookUpdateOptions{
		URL:                 &webhookTargetUrl,
		Password:            &webhookSecret,
		EncryptionType:      &encryptionType,
		MergeRequestsEvents: &mergeRequestsEvents,
		PushEvents:          &pushEvents,
		NoteEvents:          &noteEvents,
		TagPushEvents:       &tagEvents,
		IssuesEvents:        &issuesEvents,
	}
}

func (g *GiteeClient) getRepositoryInfo(owner, repo string) (*gitee.Repository, error) {
	giteeRepo, resp, err := g.client.RepositoriesService.Get(g.ctx, owner, repo)
	if err != nil {
		if resp == nil {
			return nil, err
		}
		if resp.StatusCode == 404 {
			return nil, nil
		}
		return nil, err
	}
	return giteeRepo, nil
}

// CheckGitUrlError returns more specific git error
func CheckGitUrlError(err error) error {
	var boErr *boerrors.BuildOpError
	if errors.As(err, &boErr) {
		return err
	}
	if strings.Contains(err.Error(), "404 Not Found") || strings.Contains(err.Error(), "no such host") {
		return boerrors.NewBuildOpError(boerrors.ENotExistGitSourceUrl, fmt.Errorf("git source URL host is invalid or repository doesn't exist"))
	}
	return err
}

// findPullRequestByBranches searches for a PR within repository by head and base branches
func (g *GiteeClient) findPullRequestByBranches(owner, repo, headBranch, baseBranch string) (*gitee.PullRequest, error) {
	opts := &gitee.PullRequestsListOptions{
		State:   gitee.String(gitee.PullRequestStateOpen),
		Page:    gitee.Int(1),
		PerPage: gitee.Int(100),
	}

	prs, resp, err := g.client.PullRequestsService.List(g.ctx, owner, repo, opts)
	if err != nil {
		if resp == nil {
			return nil, fmt.Errorf("error on making http request %w", err)
		}
		return nil, refineGitHostingServiceError(resp.Response, err)
	}

	// Filter by head and base branches
	var matchingPRs []*gitee.PullRequest
	for _, pr := range prs {
		if pr.Head != nil && pr.Base != nil {
			if *pr.Head.Ref == headBranch && *pr.Base.Ref == baseBranch {
				matchingPRs = append(matchingPRs, pr)
			}
		}
	}

	switch len(matchingPRs) {
	case 0:
		return nil, nil
	case 1:
		return matchingPRs[0], nil
	default:
		return nil, fmt.Errorf("found %d pull requests for head=%s base=%s, expected 0 or 1", len(matchingPRs), headBranch, baseBranch)
	}
}

// TODO remove after only new model is used and old model is gone
// filesInDirectory returns all files existing under the specified directory.
func (g *GiteeClient) filesInDirectory(owner, repo, branchName, directoryPath string) ([]gp.RepositoryFile, error) {
	var files []gp.RepositoryFile

	entities, resp, err := g.client.RepositoryFilesService.ListDirectory(g.ctx, owner, repo, directoryPath, branchName)
	if err != nil {
		if resp == nil {
			return nil, err
		}
		if resp.StatusCode == 404 {
			return files, nil
		}
		return files, refineGitHostingServiceError(resp.Response, err)
	}

	for _, dirEntity := range entities {
		if dirEntity.GetType() == gitee.DirectoryEntityFile {
			files = append(files, gp.RepositoryFile{FullPath: dirEntity.GetPath()})
		}
	}

	return files, nil
}
