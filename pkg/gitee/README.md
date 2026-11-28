# Gitee v5 API

Implemented APIs

- Repositories
- Branches
- PullRequests
- Webhooks
- RepositoryFiles

## Authentication

The client authenticates against the Gitee API with a personal access token.
The token is passed to `NewClient` / `NewClientWithOptions` and is sent in the
`Authorization: token <token>` header on every request. It is never added to the
request URL or body.
