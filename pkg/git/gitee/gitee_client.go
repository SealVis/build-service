/*
Copyright 2022-2025 Red Hat, Inc.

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
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/konflux-ci/build-service/pkg/boerrors"
	gp "github.com/konflux-ci/build-service/pkg/git/gitprovider"
	"github.com/tkdchen/gitee-gogo/gitee"
)

// NewGiteeClient can be mocked in tests.
var NewGiteeClient func(accessToken, baseUrl string) (*GiteeClient, error) = newGiteeClient

// NewGiteeClientWithOptions can be mocked in tests.
var NewGiteeClientWithOptions func(accessToken, baseUrl string, opts gitee.ClientOptions) (*GiteeClient, error) = newGiteeClientWithOptions

var _ gp.GitProviderClient = (*GiteeClient)(nil)

type GiteeClient struct {
	ctx    context.Context
	client *gitee.Client
}

// EnsurePaCMergeRequest creates or updates existing (if needed) Pipelines as Code configuration proposal merge request.
// Returns the merge request web URL.
// If there is no error and web URL is empty, it means that the merge request is not needed (main branch is up to date).
func (g *GiteeClient) EnsurePaCMergeRequest(repoUrl string, d *gp.MergeRequestData) (webUrl string, err error) {
	owner, repo, err := extractRepoOwnerAndName(repoUrl)
	if err != nil {
		return "", err
	}

	// Fallback to the default branch if base branch is not set
	if d.BaseBranchName == "" {
		baseBranch, err := g.getDefaultBranch(owner, repo)
		if err != nil {
			return "", err
		}
		d.BaseBranchName = baseBranch
	} else {
		baseBranchExists, err := g.branchExist(owner, repo, d.BaseBranchName)
		if err != nil {
			return "", err
		}
		if !baseBranchExists {
			return "", boerrors.NewBuildOpError(boerrors.EGiteeBranchDoesntExist, fmt.Errorf("branch '%s' does not exist", d.BaseBranchName))
		}
	}

	pacConfigurationUpToDate, err := g.filesUpToDate(owner, repo, d.BaseBranchName, d.Files)
	if err != nil {
		return "", err
	}
	if pacConfigurationUpToDate {
		// Nothing to do, the configuration is alredy in the main branch of the repository
		return "", nil
	}

	mrBranchExists, err := g.branchExist(owner, repo, d.BranchName)
	if err != nil {
		return "", err
	}

	if mrBranchExists {
		mrBranchUpToDate, err := g.filesUpToDate(owner, repo, d.BranchName, d.Files)
		if err != nil {
			return "", err
		}
		if !mrBranchUpToDate {
			err := g.commitFilesIntoBranch(owner, repo, d.BranchName, d.CommitMessage, d.AuthorName, d.AuthorEmail, d.SignedOff, d.Files)
			if err != nil {
				return "", err
			}
		}

		mr, err := g.findMergeRequestByBranches(owner, repo, d.BranchName, d.BaseBranchName)
		if err != nil {
			return "", err
		}
		if mr != nil {
			// Merge request already exists
			return mr.GetHtmlURL(), nil
		}

		diffExists, err := g.diffNotEmpty(owner, repo, d.BranchName, d.BaseBranchName)
		if err != nil {
			return "", err
		}
		if !diffExists {
			// This situation occurs if an MR was merged but the branch was not deleted and main is changed after the merge.
			// Despite the fact that there is actual diff between branches, git treats it as no diff,
			// because the branch is already "included" in main.
			if _, err := g.deleteBranch(owner, repo, d.BranchName); err != nil {
				return "", fmt.Errorf(
					"error on deleting branch %s while PaC PR setup, delete it manually: %w", d.BranchName, err)
			}
			return g.EnsurePaCMergeRequest(repoUrl, d)
		}

		return g.createPullRequestWithinRepository(owner, repo, d.BranchName, d.BaseBranchName, d.Title, d.Text)
	} else {
		// Need to create branch and MR with Pipelines as Code configuration
		err = g.createBranch(owner, repo, d.BranchName, d.BaseBranchName)
		if err != nil {
			return "", err
		}

		err = g.commitFilesIntoBranch(owner, repo, d.BranchName, d.CommitMessage, d.AuthorName, d.AuthorEmail, d.SignedOff, d.Files)
		if err != nil {
			return "", err
		}

		return g.createPullRequestWithinRepository(owner, repo, d.BranchName, d.BaseBranchName, d.Title, d.Text)
	}
}

// EnsureMigrationMergeRequest creates or updates existing merge request with the given files.
// Returns the merge request web URL.
// If there is no error and web URL is empty, it means that the merge request is not needed (base branch is up to date).
// TODO remove after only new model is used and old model is gone
func (g *GiteeClient) EnsureMigrationMergeRequest(repoUrl string, d *gp.MergeRequestData) (webUrl string, err error) {
	owner, repo, err := extractRepoOwnerAndName(repoUrl)
	if err != nil {
		return "", err
	}

	baseBranchExists, err := g.branchExist(owner, repo, d.BaseBranchName)
	if err != nil {
		return "", err
	}
	if !baseBranchExists {
		return "", boerrors.NewBuildOpError(boerrors.EGiteeBranchDoesntExist, fmt.Errorf("base branch '%s' does not exist", d.BaseBranchName))
	}

	// Check if files are already up to date in base branch
	baseFilesUpToDate, err := g.filesUpToDate(owner, repo, d.BaseBranchName, d.Files)
	if err != nil {
		return "", err
	}
	if baseFilesUpToDate {
		// Migration is already applied in the base branch
		return "", nil
	}

	// Check if PR branch exists
	prBranchExists, err := g.branchExist(owner, repo, d.BranchName)
	if err != nil {
		return "", err
	}

	if prBranchExists {
		// Branch exists, check if files are up to date
		branchFilesUpToDate, err := g.filesUpToDate(owner, repo, d.BranchName, d.Files)
		if err != nil {
			return "", err
		}
		if !branchFilesUpToDate {
			// Don't commit on top of the branch's own (possibly stale) history: the branch may have
			// diverged from the base branch in ways that make a clean commit impossible (e.g. a path
			// we need to delete/rename on top of it no longer exists there). Content is always fully
			// regenerated from the base branch's current state anyway, so just recreate the branch.
			if _, err := g.deleteBranch(owner, repo, d.BranchName); err != nil {
				return "", fmt.Errorf(
					"error on deleting branch %s while ensuring migration merge request, delete it manually: %w", d.BranchName, err)
			}
			return g.EnsureMigrationMergeRequest(repoUrl, d)
		}

		pr, err := g.findPullRequestByBranches(owner, repo, d.BranchName, d.BaseBranchName)
		if err != nil {
			return "", err
		}
		if pr != nil {
			return pr.GetHtmlURL(), nil
		}

		// Check if there's a diff between branches
		diffExists, err := g.diffNotEmpty(owner, repo, d.BranchName, d.BaseBranchName)
		if err != nil {
			return "", err
		}
		if !diffExists {
			// No diff - the branch was already merged and not deleted, and the files now look stale in
			// base again (e.g. changed by another commit after the merge) - delete the stale branch and
			// recurse to recreate it from scratch with current content.
			if _, err := g.deleteBranch(owner, repo, d.BranchName); err != nil {
				return "", fmt.Errorf(
					"error on deleting branch %s while ensuring migration merge request, delete it manually: %w", d.BranchName, err)
			}
			return g.EnsureMigrationMergeRequest(repoUrl, d)
		}

		return g.createPullRequestWithinRepository(owner, repo, d.BranchName, d.BaseBranchName, d.Title, d.Text)
	}

	// Branch doesn't exist - create it
	if err := g.createBranch(owner, repo, d.BranchName, d.BaseBranchName); err != nil {
		return "", err
	}

	if err := g.commitFilesIntoBranch(owner, repo, d.BranchName, d.CommitMessage, d.AuthorName, d.AuthorEmail, d.SignedOff, d.Files); err != nil {
		return "", err
	}

	return g.createPullRequestWithinRepository(owner, repo, d.BranchName, d.BaseBranchName, d.Title, d.Text)
}

// UndoPaCMergeRequest creates or updates existing Pipelines as Code configuration removal merge request.
// Returns the merge request web URL.
// If there is no error and web URL is empty, it means that the merge request is not needed (the configuration has already been deleted).
func (g *GiteeClient) UndoPaCMergeRequest(repoUrl string, d *gp.MergeRequestData) (webUrl string, err error) {
	owner, repo, err := extractRepoOwnerAndName(repoUrl)
	if err != nil {
		return "", err
	}

	// Fallback to the default branch if base branch is not set
	if d.BaseBranchName == "" {
		baseBranchName, err := g.getDefaultBranch(owner, repo)
		if err != nil {
			return "", err
		}
		d.BaseBranchName = baseBranchName
	} else {
		baseBranchExists, err := g.branchExist(owner, repo, d.BaseBranchName)
		if err != nil {
			return "", err
		}
		if !baseBranchExists {
			// when base branch doesn't exist, there is nothing to cleanup
			return "", nil
		}
	}

	files, err := g.checkFilesExistence(owner, repo, d.BaseBranchName, d.Files)
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		// Nothing to prune
		return "", nil
	}

	// Need to create MR that deletes PaC configuration of the component

	// Delete old branch, if any
	if _, err := g.deleteBranch(owner, repo, d.BranchName); err != nil {
		return "", fmt.Errorf(
			"error on deleting branch %s while PaC PR undo, delete it manually: %w", d.BranchName, err)
	}

	// Create branch, commit and pull request
	if err := g.createBranch(owner, repo, d.BranchName, d.BaseBranchName); err != nil {
		return "", err
	}

	err = g.addDeleteCommitToBranch(owner, repo, d.BranchName, d.AuthorName, d.AuthorEmail, d.CommitMessage, d.SignedOff, files)
	if err != nil {
		return "", err
	}

	return g.createPullRequestWithinRepository(owner, repo, d.BranchName, d.BaseBranchName, d.Title, d.Text)
}

// FindUnmergedPaCMergeRequest searches for existing Pipelines as Code configuration proposal merge request
func (g *GiteeClient) FindUnmergedPaCMergeRequest(repoUrl string, d *gp.MergeRequestData) (*gp.MergeRequest, error) {
	owner, repo, err := extractRepoOwnerAndName(repoUrl)
	if err != nil {
		return nil, err
	}

	state := "open"
	opts := &gitee.PullRequestsListOptions{
		State:  &state,
		Author: &d.AuthorName,
		Base:   &d.BaseBranchName,
		Head:   &d.BranchName,
	}
	prs, resp, err := g.client.PullRequestsService.List(g.ctx, owner, repo, opts)
	if err != nil {
		return nil, refineGitHostingServiceError(resp.Response, err)
	}
	if len(prs) == 0 {
		return nil, nil
	}
	pr := prs[0]
	parsedCreatedAt, err := time.Parse(time.RFC3339, *pr.CreatedAt)
	if err != nil {
		return nil, fmt.Errorf("error on parsing pull request create_at property: %w", err)
	}
	return &gp.MergeRequest{
		Id:        pr.GetId(),
		CreatedAt: &parsedCreatedAt,
		WebUrl:    pr.GetHtmlURL(),
		Title:     *pr.Title,
	}, nil
}

// SetupPaCWebhook creates Pipelines as Code webhook in the given repository
func (g *GiteeClient) SetupPaCWebhook(repoUrl, webhookUrl, webhookSecret string) error {
	owner, repo, err := extractRepoOwnerAndName(repoUrl)
	if err != nil {
		return err
	}

	existingWebhook, err := g.getWebhookByTargetUrl(owner, repo, webhookUrl)
	if err != nil {
		return err
	}

	if existingWebhook == nil {
		_, err = g.createPaCWebhook(owner, repo, webhookUrl, webhookSecret)
		return err
	}

	_, err = g.updatePaCWebhook(owner, repo, existingWebhook.GetId(), webhookUrl, webhookSecret)
	return err
}

// DeletePaCWebhook deletes Pipelines as Code webhook in the given repository
func (g *GiteeClient) DeletePaCWebhook(repoUrl, webhookUrl string) error {
	owner, repo, err := extractRepoOwnerAndName(repoUrl)
	if err != nil {
		return err
	}

	existingWebhook, err := g.getWebhookByTargetUrl(owner, repo, webhookUrl)
	if err != nil {
		return err
	}

	if existingWebhook == nil {
		// Webhook doesn't exist, nothing to do
		return nil
	}

	return g.deleteWebhook(owner, repo, existingWebhook.GetId())
}

// GetDefaultBranchWithChecks returns name of default branch in the given repository
// also performs additional checks if repo exists and hostname is valid and returns more specific error
func (g *GiteeClient) GetDefaultBranchWithChecks(repoUrl string) (string, error) {
	owner, repo, err := extractRepoOwnerAndName(repoUrl)
	if err != nil {
		return "", err
	}

	defaultBranch, err := g.getDefaultBranch(owner, repo)
	if err != nil {
		return "", CheckGitUrlError(err)
	}
	return defaultBranch, nil
}

// DeleteBranch deletes given branch from repository
func (g *GiteeClient) DeleteBranch(repoUrl, branchName string) (bool, error) {
	owner, repo, err := extractRepoOwnerAndName(repoUrl)
	if err != nil {
		return false, err
	}
	return g.deleteBranch(owner, repo, branchName)
}

// GetBranchSha returns SHA of top commit in the given branch
func (g *GiteeClient) GetBranchSha(repoUrl, branchName string) (string, error) {
	owner, repo, err := extractRepoOwnerAndName(repoUrl)
	if err != nil {
		return "", err
	}

	branch, err := g.getBranch(owner, repo, branchName)
	if err != nil {
		return "", err
	}
	if branch.Commit == nil {
		return "", fmt.Errorf("unexpected response while getting branch top commit SHA")
	}
	return *branch.Commit.Sha, nil
}

func (g *GiteeClient) DownloadFileContent(repoUrl, branchName, filePath string) ([]byte, error) {
	owner, repo, err := extractRepoOwnerAndName(repoUrl)
	if err != nil {
		return nil, err
	}

	if branchName == "" {
		var err error
		branchName, err = g.getDefaultBranch(owner, repo)
		if err != nil {
			return nil, err
		}
	}

	return g.downloadFileContent(owner, repo, branchName, filePath)
}

// IsFileExist check whether given file exists in the given branch of the reposiotry.
// If branch is empty string, default branch is used.
func (g *GiteeClient) IsFileExist(repoUrl, branchName, filePath string) (bool, error) {
	owner, repo, err := extractRepoOwnerAndName(repoUrl)
	if err != nil {
		return false, err
	}

	if branchName == "" {
		var err error
		branchName, err = g.getDefaultBranch(owner, repo)
		if err != nil {
			return false, err
		}
	}

	files, err := g.checkFilesExistence(owner, repo, branchName, []gp.RepositoryFile{{FullPath: filePath}})
	if err != nil {
		return false, err
	}
	return len(files) > 0, nil
}

// IsRepositoryPublic returns true if the repository could be accessed without authentication
func (g *GiteeClient) IsRepositoryPublic(repoUrl string) (bool, error) {
	owner, repo, err := extractRepoOwnerAndName(repoUrl)
	if err != nil {
		return false, err
	}

	repoInfo, err := g.getRepositoryInfo(owner, repo)
	if err != nil {
		return false, err
	}
	if repoInfo == nil {
		return false, nil
	}
	return repoInfo.IsPublic(), nil
}

// GetBrowseRepositoryAtShaLink returns web URL of repository state at given SHA
func (g *GiteeClient) GetBrowseRepositoryAtShaLink(repoUrl, sha string) string {
	repoUrl = strings.TrimSuffix(strings.TrimSuffix(repoUrl, ".git"), "/")
	return fmt.Sprintf("%s/tree/%s", repoUrl, sha)
}

// GetFilesFromDirectory returns list of files existing in the given directory of the given branch of the repository.
// TODO remove after only new model is used and old model is gone
func (g *GiteeClient) GetFilesFromDirectory(repoUrl, branchName, directoryPath string) ([]gp.RepositoryFile, error) {
	owner, repo, err := extractRepoOwnerAndName(repoUrl)
	if err != nil {
		return nil, err
	}

	return g.filesInDirectory(owner, repo, branchName, directoryPath)
}

func (g *GiteeClient) GetConfiguredGitAppName() (string, string, int64, error) {
	return "", "", 0, boerrors.NewBuildOpError(boerrors.EGiteeGitAppNotSupported, fmt.Errorf("gitee does not support applications"))
}

func (g *GiteeClient) GetAppUserId(username string) (int64, error) {
	return 0, boerrors.NewBuildOpError(boerrors.EGiteeGitAppNotSupported, fmt.Errorf("gitee does not support applications"))
}

func newGiteeClient(accessToken, baseUrl string) (*GiteeClient, error) {
	return newGiteeClientWithOptions(accessToken, baseUrl, gitee.ClientOptions{})
}

func newGiteeClientWithOptions(accessToken, baseUrl string, opts gitee.ClientOptions) (*GiteeClient, error) {
	gc := &GiteeClient{}
	gc.ctx = context.TODO()
	gc.client = gitee.NewClientWithOptions(accessToken, baseUrl, opts)
	return gc, nil
}
