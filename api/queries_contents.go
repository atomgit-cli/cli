package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
)

// RepositoryContent represents a file or directory entry returned by the
// repository contents API. For files, Content holds the base64-encoded
// contents (Encoding is "base64"); for directories it is empty.
type RepositoryContent struct {
	Type        string `json:"type"`
	Encoding    string `json:"encoding"`
	Size        int64  `json:"size"`
	Name        string `json:"name"`
	Path        string `json:"path"`
	Content     string `json:"content"`
	SHA         string `json:"sha"`
	URL         string `json:"url"`
	HTMLURL     string `json:"html_url"`
	DownloadURL string `json:"download_url"`

	// Entries holds the child entries when Type is "dir". The server returns a
	// directory path as an array, so this field is only populated for
	// directories and is never serialized back out.
	Entries []RepositoryContent `json:"-"`
}

// ContentCommitUser is an author or committer of a content commit.
type ContentCommitUser struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Date  string `json:"date"`
}

// ContentCommit is the commit metadata returned by content write operations.
type ContentCommit struct {
	SHA       string             `json:"sha"`
	Message   string             `json:"message"`
	Author    *ContentCommitUser `json:"author"`
	Committer *ContentCommitUser `json:"committer"`
}

// ContentWriteResult is the response body for create/update/delete content.
type ContentWriteResult struct {
	Commit ContentCommit `json:"commit"`
}

// CreateContentOptions is the request body for creating a file.
type CreateContentOptions struct {
	Content string `json:"content"`
	Message string `json:"message"`
	Branch  string `json:"branch,omitempty"`
}

// UpdateContentOptions is the request body for updating a file.
type UpdateContentOptions struct {
	Content string `json:"content"`
	SHA     string `json:"sha"`
	Message string `json:"message"`
	Branch  string `json:"branch,omitempty"`
}

// DeleteContentOptions is the request body for deleting a file.
type DeleteContentOptions struct {
	SHA     string `json:"sha"`
	Message string `json:"message"`
	Branch  string `json:"branch,omitempty"`
}

// GetRepositoryContent fetches the content (or directory entry) at path in a
// repository. It calls GET /repos/{owner}/{repo}/contents/{path}.
//
// The server returns a single object for a file but an array for a directory.
// A directory response is normalized into a RepositoryContent with Type "dir"
// and its child entries populated in Entries, so callers can distinguish the
// two shapes without unmarshalling into the wrong Go type.
func GetRepositoryContent(client *Client, owner, repo, path, ref string) (*RepositoryContent, error) {
	p := contentPath(owner, repo, path) + newQueryBuilder().
		Set("ref", ref).
		String()

	var raw json.RawMessage
	if err := client.Get(p, &raw); err != nil {
		return nil, err
	}

	// A directory listing is a JSON array; a file is a JSON object. Trim
	// leading whitespace before peeking at the first byte.
	trimmed := bytes.TrimLeft(raw, " \t\r\n")
	if len(trimmed) > 0 && trimmed[0] == '[' {
		var entries []RepositoryContent
		if err := json.Unmarshal(raw, &entries); err != nil {
			return nil, fmt.Errorf("failed to parse directory response: %w", err)
		}
		return &RepositoryContent{Type: "dir", Path: path, Entries: entries}, nil
	}

	var content RepositoryContent
	if err := json.Unmarshal(raw, &content); err != nil {
		return nil, fmt.Errorf("failed to parse response: %w", err)
	}
	return &content, nil
}

// ListRepositoryFiles lists file paths in a repository. It calls
// GET /repos/{owner}/{repo}/file_list, optionally filtered by ref and name.
func ListRepositoryFiles(client *Client, owner, repo, ref, name string) ([]string, error) {
	p := escapedRepoPath(owner, repo) + "/file_list" + newQueryBuilder().
		Set("ref_name", ref).
		Set("file_name", name).
		String()

	var files []string
	if err := client.Get(p, &files); err != nil {
		return nil, err
	}
	return files, nil
}

// GetRepositoryContentRaw fetches the raw (undecoded) file contents. It calls
// GET /repos/{owner}/{repo}/raw/{path}.
func GetRepositoryContentRaw(client *Client, owner, repo, path, ref string) (string, error) {
	p := escapedRepoPath(owner, repo) + "/raw/" + url.PathEscape(path) + newQueryBuilder().
		Set("ref", ref).
		String()

	return client.GetText(p)
}

// CreateRepositoryContent creates a new file. It calls
// POST /repos/{owner}/{repo}/contents/{path}.
func CreateRepositoryContent(client *Client, owner, repo, path string, opts *CreateContentOptions) (*ContentWriteResult, error) {
	var result ContentWriteResult
	if err := client.Post(contentPath(owner, repo, path), opts, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// UpdateRepositoryContent updates an existing file. It calls
// PUT /repos/{owner}/{repo}/contents/{path}.
func UpdateRepositoryContent(client *Client, owner, repo, path string, opts *UpdateContentOptions) (*ContentWriteResult, error) {
	var result ContentWriteResult
	if err := client.Put(contentPath(owner, repo, path), opts, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// DeleteRepositoryContent deletes a file. It calls
// DELETE /repos/{owner}/{repo}/contents/{path} with a JSON body.
func DeleteRepositoryContent(client *Client, owner, repo, path string, opts *DeleteContentOptions) (*ContentWriteResult, error) {
	var result ContentWriteResult
	if err := client.REST("DELETE", contentPath(owner, repo, path), opts, &result); err != nil {
		return nil, err
	}
	return &result, nil
}

// contentPath returns the "/repos/{owner}/{repo}/contents/{path}" prefix with
// url.PathEscape applied to the file path so nested paths and special
// characters cannot inject extra path segments or query parameters.
func contentPath(owner, repo, path string) string {
	return escapedRepoPath(owner, repo) + "/contents/" + url.PathEscape(path)
}
