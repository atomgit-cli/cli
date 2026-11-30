package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
)

func TestGetRepositoryContentEscapesPathAndRef(t *testing.T) {
	t.Parallel()
	var gotPath string
	client := newAuthTestClient(func(req *http.Request) (*http.Response, error) {
		gotPath = req.URL.EscapedPath()
		if req.URL.RawQuery != "" {
			gotPath += "?" + req.URL.RawQuery
		}
		return authTestResponse(http.StatusOK, `{"type":"file","encoding":"base64","size":3,"name":"a.txt","path":"docs/a.txt","content":"aGk=","sha":"abc123"}`), nil
	})

	c, err := GetRepositoryContent(client, "owner", "repo", "docs/a.txt", "main")
	if err != nil {
		t.Fatalf("GetRepositoryContent() error = %v", err)
	}
	if want := "/api/v5/repos/owner/repo/contents/docs%2Fa.txt?ref=main"; gotPath != want {
		t.Fatalf("path = %q, want %q", gotPath, want)
	}
	if c.SHA != "abc123" || c.Content != "aGk=" || c.Path != "docs/a.txt" {
		t.Fatalf("unexpected content: %+v", c)
	}
}

func TestGetRepositoryContentOmitsEmptyRef(t *testing.T) {
	t.Parallel()
	var gotPath string
	client := newAuthTestClient(func(req *http.Request) (*http.Response, error) {
		gotPath = req.URL.EscapedPath()
		if req.URL.RawQuery != "" {
			gotPath += "?" + req.URL.RawQuery
		}
		return authTestResponse(http.StatusOK, `{"type":"file","encoding":"base64","size":0,"name":"a.txt","path":"a.txt","content":"","sha":"x"}`), nil
	})

	if _, err := GetRepositoryContent(client, "owner", "repo", "a.txt", ""); err != nil {
		t.Fatalf("GetRepositoryContent() error = %v", err)
	}
	if want := "/api/v5/repos/owner/repo/contents/a.txt"; gotPath != want {
		t.Fatalf("path = %q, want %q", gotPath, want)
	}
}

func TestGetRepositoryContentParsesDirectory(t *testing.T) {
	t.Parallel()
	client := newAuthTestClient(func(req *http.Request) (*http.Response, error) {
		return authTestResponse(http.StatusOK, `[
			{"type":"file","name":"a.txt","path":"docs/a.txt","sha":"1"},
			{"type":"dir","name":"b","path":"docs/b","sha":"2"}
		]`), nil
	})

	c, err := GetRepositoryContent(client, "owner", "repo", "docs", "main")
	if err != nil {
		t.Fatalf("GetRepositoryContent() error = %v", err)
	}
	if c.Type != "dir" {
		t.Fatalf("Type = %q, want dir", c.Type)
	}
	if len(c.Entries) != 2 {
		t.Fatalf("len(Entries) = %d, want 2", len(c.Entries))
	}
	if c.Entries[0].Path != "docs/a.txt" || c.Entries[1].Type != "dir" {
		t.Fatalf("unexpected entries: %+v", c.Entries)
	}
}

func TestListRepositoryFilesBuildsQuery(t *testing.T) {
	t.Parallel()
	var gotPath string
	client := newAuthTestClient(func(req *http.Request) (*http.Response, error) {
		gotPath = req.URL.EscapedPath()
		if req.URL.RawQuery != "" {
			gotPath += "?" + req.URL.RawQuery
		}
		return authTestResponse(http.StatusOK, `["a.go","b.go"]`), nil
	})

	files, err := ListRepositoryFiles(client, "owner", "repo", "main", "a")
	if err != nil {
		t.Fatalf("ListRepositoryFiles() error = %v", err)
	}
	if want := "/api/v5/repos/owner/repo/file_list?file_name=a&ref_name=main"; gotPath != want {
		t.Fatalf("path = %q, want %q", gotPath, want)
	}
	if len(files) != 2 || files[0] != "a.go" || files[1] != "b.go" {
		t.Fatalf("unexpected files: %v", files)
	}
}

func TestGetRepositoryContentRawReturnsText(t *testing.T) {
	t.Parallel()
	var gotPath string
	client := newAuthTestClient(func(req *http.Request) (*http.Response, error) {
		gotPath = req.URL.EscapedPath()
		if req.URL.RawQuery != "" {
			gotPath += "?" + req.URL.RawQuery
		}
		return authTestResponse(http.StatusOK, "package main\n"), nil
	})

	raw, err := GetRepositoryContentRaw(client, "owner", "repo", "main.go", "dev")
	if err != nil {
		t.Fatalf("GetRepositoryContentRaw() error = %v", err)
	}
	if want := "/api/v5/repos/owner/repo/raw/main.go?ref=dev"; gotPath != want {
		t.Fatalf("path = %q, want %q", gotPath, want)
	}
	if raw != "package main\n" {
		t.Fatalf("raw = %q", raw)
	}
}

func TestCreateRepositoryContentPostsBody(t *testing.T) {
	t.Parallel()
	var gotMethod, gotPath, gotBody string
	client := newAuthTestClient(func(req *http.Request) (*http.Response, error) {
		gotMethod = req.Method
		gotPath = req.URL.EscapedPath()
		gotBody = readAuthTestRequestBody(t, req)
		return authTestResponse(http.StatusOK, `{"commit":{"sha":"c1","message":"add"}}`), nil
	})

	opts := &CreateContentOptions{Content: "aGk=", Message: "add", Branch: "main"}
	res, err := CreateRepositoryContent(client, "owner", "repo", "docs/a.txt", opts)
	if err != nil {
		t.Fatalf("CreateRepositoryContent() error = %v", err)
	}
	if gotMethod != "POST" {
		t.Errorf("method = %q, want POST", gotMethod)
	}
	if want := "/api/v5/repos/owner/repo/contents/docs%2Fa.txt"; gotPath != want {
		t.Errorf("path = %q, want %q", gotPath, want)
	}

	var body CreateContentOptions
	if err := json.Unmarshal([]byte(gotBody), &body); err != nil {
		t.Fatalf("body is not valid JSON: %v (%s)", err, gotBody)
	}
	if body.Content != "aGk=" || body.Message != "add" || body.Branch != "main" {
		t.Errorf("body = %+v", body)
	}
	if res.Commit.SHA != "c1" {
		t.Errorf("commit sha = %q", res.Commit.SHA)
	}
}

func TestUpdateRepositoryContentPutsBody(t *testing.T) {
	t.Parallel()
	var gotMethod, gotPath, gotBody string
	client := newAuthTestClient(func(req *http.Request) (*http.Response, error) {
		gotMethod = req.Method
		gotPath = req.URL.EscapedPath()
		gotBody = readAuthTestRequestBody(t, req)
		return authTestResponse(http.StatusOK, `{"commit":{"sha":"c2","message":"update"}}`), nil
	})

	opts := &UpdateContentOptions{Content: "aGk=", SHA: "abc", Message: "update"}
	res, err := UpdateRepositoryContent(client, "owner", "repo", "docs/a.txt", opts)
	if err != nil {
		t.Fatalf("UpdateRepositoryContent() error = %v", err)
	}
	if gotMethod != "PUT" {
		t.Errorf("method = %q, want PUT", gotMethod)
	}
	if want := "/api/v5/repos/owner/repo/contents/docs%2Fa.txt"; gotPath != want {
		t.Errorf("path = %q, want %q", gotPath, want)
	}

	var body UpdateContentOptions
	if err := json.Unmarshal([]byte(gotBody), &body); err != nil {
		t.Fatalf("body is not valid JSON: %v (%s)", err, gotBody)
	}
	if body.Content != "aGk=" || body.SHA != "abc" || body.Message != "update" {
		t.Errorf("body = %+v", body)
	}
	if res.Commit.SHA != "c2" {
		t.Errorf("commit sha = %q", res.Commit.SHA)
	}
}

func TestDeleteRepositoryContentDeletesWithBody(t *testing.T) {
	t.Parallel()
	var gotMethod, gotPath, gotBody string
	client := newAuthTestClient(func(req *http.Request) (*http.Response, error) {
		gotMethod = req.Method
		gotPath = req.URL.EscapedPath()
		gotBody = readAuthTestRequestBody(t, req)
		return authTestResponse(http.StatusOK, `{"commit":{"sha":"c3","message":"delete"}}`), nil
	})

	opts := &DeleteContentOptions{SHA: "abc", Message: "delete", Branch: "main"}
	res, err := DeleteRepositoryContent(client, "owner", "repo", "docs/a.txt", opts)
	if err != nil {
		t.Fatalf("DeleteRepositoryContent() error = %v", err)
	}
	if gotMethod != "DELETE" {
		t.Errorf("method = %q, want DELETE", gotMethod)
	}
	if want := "/api/v5/repos/owner/repo/contents/docs%2Fa.txt"; gotPath != want {
		t.Errorf("path = %q, want %q", gotPath, want)
	}
	if !strings.Contains(gotBody, `"sha":"abc"`) || !strings.Contains(gotBody, `"message":"delete"`) {
		t.Errorf("body = %s", gotBody)
	}
	if res.Commit.SHA != "c3" {
		t.Errorf("commit sha = %q", res.Commit.SHA)
	}
}
