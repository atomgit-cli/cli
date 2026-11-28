package contents

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"gitcode.com/gitcode-cli/cli/api"
	cmdutil "gitcode.com/gitcode-cli/cli/pkg/cmdutil"
	"gitcode.com/gitcode-cli/cli/pkg/iostreams"
	"gitcode.com/gitcode-cli/cli/pkg/testutil"
)

func TestNewCmdContentsRegistersSubcommands(t *testing.T) {
	t.Parallel()
	cmd := NewCmdContents(cmdutil.TestFactory())

	var names []string
	for _, c := range cmd.Commands() {
		names = append(names, c.Name())
	}
	want := []string{"create", "delete", "list", "raw", "update", "view"}
	if len(names) != len(want) {
		t.Fatalf("subcommands = %v, want %v", names, want)
	}
	for i := range want {
		if names[i] != want[i] {
			t.Fatalf("subcommands = %v, want %v", names, want)
		}
	}
}

func TestResolveContent(t *testing.T) {
	t.Parallel()

	t.Run("content string", func(t *testing.T) {
		got, err := resolveContent("hello", "", nil)
		if err != nil {
			t.Fatalf("resolveContent() error = %v", err)
		}
		if got != "hello" {
			t.Fatalf("got %q, want hello", got)
		}
	})

	t.Run("both flags", func(t *testing.T) {
		if _, err := resolveContent("hello", "f.txt", nil); err == nil {
			t.Fatal("expected error when both --content and --file are set")
		}
	})

	t.Run("stdin", func(t *testing.T) {
		got, err := resolveContent("", "-", strings.NewReader("from stdin"))
		if err != nil {
			t.Fatalf("resolveContent() error = %v", err)
		}
		if got != "from stdin" {
			t.Fatalf("got %q, want from stdin", got)
		}
	})

	t.Run("neither", func(t *testing.T) {
		if _, err := resolveContent("", "", nil); err == nil {
			t.Fatal("expected error when neither --content nor --file is set")
		}
	})
}

func TestEncodeBase64AndDecodeContent(t *testing.T) {
	t.Parallel()
	if got := encodeBase64("hi"); got != "aGk=" {
		t.Fatalf("encodeBase64(hi) = %q", got)
	}
	c := &api.RepositoryContent{Type: "file", Encoding: "base64", Content: "aGk="}
	if got := decodeContent(c); got != "hi" {
		t.Fatalf("decodeContent() = %q, want hi", got)
	}
	if got := decodeContent(&api.RepositoryContent{Type: "dir"}); got != "" {
		t.Fatalf("decodeContent(dir) = %q, want empty", got)
	}
}

func TestViewRunDecodesContent(t *testing.T) {
	t.Setenv("GC_TOKEN", "test-token")
	io, _, out, _ := iostreams.Test()
	var gotPath string
	opts := &viewOptions{
		IO: io,
		HttpClient: func() (*http.Client, error) {
			return &http.Client{Transport: testutil.NewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				gotPath = req.URL.EscapedPath()
				if req.URL.RawQuery != "" {
					gotPath += "?" + req.URL.RawQuery
				}
				return contentsTestResponse(http.StatusOK, `{"type":"file","encoding":"base64","size":2,"name":"README.md","path":"README.md","content":"aGk=","sha":"abc"}`), nil
			})}, nil
		},
		Repository: "owner/repo",
		Path:       "README.md",
		Ref:        "main",
	}

	if err := viewRun(opts); err != nil {
		t.Fatalf("viewRun() error = %v", err)
	}
	if want := "/api/v5/repos/owner/repo/contents/README.md?ref=main"; gotPath != want {
		t.Fatalf("path = %q, want %q", gotPath, want)
	}
	if out.String() != "hi" {
		t.Fatalf("output = %q, want hi", out.String())
	}
}

func TestViewRunJSON(t *testing.T) {
	t.Setenv("GC_TOKEN", "test-token")
	io, _, out, _ := iostreams.Test()
	opts := &viewOptions{
		IO: io,
		HttpClient: func() (*http.Client, error) {
			return &http.Client{Transport: testutil.NewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				return contentsTestResponse(http.StatusOK, `{"type":"file","encoding":"base64","size":2,"name":"README.md","path":"README.md","content":"aGk=","sha":"abc"}`), nil
			})}, nil
		},
		Repository: "owner/repo",
		Path:       "README.md",
		JSON:       true,
	}

	if err := viewRun(opts); err != nil {
		t.Fatalf("viewRun() error = %v", err)
	}
	var res viewResult
	if err := json.Unmarshal([]byte(out.String()), &res); err != nil {
		t.Fatalf("output is not valid JSON: %v (%s)", err, out.String())
	}
	if res.Content != "hi" || res.SHA != "abc" {
		t.Fatalf("unexpected result: %+v", res)
	}
}

func TestViewRunDirectoryListsEntries(t *testing.T) {
	t.Setenv("GC_TOKEN", "test-token")
	io, _, out, _ := iostreams.Test()
	opts := &viewOptions{
		IO: io,
		HttpClient: func() (*http.Client, error) {
			return &http.Client{Transport: testutil.NewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				return contentsTestResponse(http.StatusOK, `[
					{"type":"file","name":"a.txt","path":"docs/a.txt","sha":"1"},
					{"type":"dir","name":"b","path":"docs/b","sha":"2"}
				]`), nil
			})}, nil
		},
		Repository: "owner/repo",
		Path:       "docs",
	}

	if err := viewRun(opts); err != nil {
		t.Fatalf("viewRun() error = %v", err)
	}
	if strings.TrimSpace(out.String()) != "docs/a.txt\ndocs/b" {
		t.Fatalf("output = %q", out.String())
	}
}

func TestViewRunDirectoryJSON(t *testing.T) {
	t.Setenv("GC_TOKEN", "test-token")
	io, _, out, _ := iostreams.Test()
	opts := &viewOptions{
		IO: io,
		HttpClient: func() (*http.Client, error) {
			return &http.Client{Transport: testutil.NewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				return contentsTestResponse(http.StatusOK, `[{"type":"file","name":"a.txt","path":"docs/a.txt","sha":"1"}]`), nil
			})}, nil
		},
		Repository: "owner/repo",
		Path:       "docs",
		JSON:       true,
	}

	if err := viewRun(opts); err != nil {
		t.Fatalf("viewRun() error = %v", err)
	}
	var paths []string
	if err := json.Unmarshal([]byte(out.String()), &paths); err != nil {
		t.Fatalf("output is not valid JSON array: %v (%s)", err, out.String())
	}
	if len(paths) != 1 || paths[0] != "docs/a.txt" {
		t.Fatalf("unexpected paths: %v", paths)
	}
}

func TestListRun(t *testing.T) {
	t.Setenv("GC_TOKEN", "test-token")
	io, _, out, _ := iostreams.Test()
	var gotPath string
	opts := &listOptions{
		IO: io,
		HttpClient: func() (*http.Client, error) {
			return &http.Client{Transport: testutil.NewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				gotPath = req.URL.EscapedPath()
				if req.URL.RawQuery != "" {
					gotPath += "?" + req.URL.RawQuery
				}
				return contentsTestResponse(http.StatusOK, `["a.go","b.go"]`), nil
			})}, nil
		},
		Repository: "owner/repo",
		Path:       "a",
		Ref:        "main",
	}

	if err := listRun(opts); err != nil {
		t.Fatalf("listRun() error = %v", err)
	}
	if want := "/api/v5/repos/owner/repo/file_list?file_name=a&ref_name=main"; gotPath != want {
		t.Fatalf("path = %q, want %q", gotPath, want)
	}
	if strings.TrimSpace(out.String()) != "a.go\nb.go" {
		t.Fatalf("output = %q", out.String())
	}
}

func TestRawRun(t *testing.T) {
	t.Setenv("GC_TOKEN", "test-token")
	io, _, out, _ := iostreams.Test()
	opts := &rawOptions{
		IO: io,
		HttpClient: func() (*http.Client, error) {
			return &http.Client{Transport: testutil.NewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				return contentsTestResponse(http.StatusOK, "package main\n"), nil
			})}, nil
		},
		Repository: "owner/repo",
		Path:       "main.go",
		Ref:        "dev",
	}

	if err := rawRun(opts); err != nil {
		t.Fatalf("rawRun() error = %v", err)
	}
	if out.String() != "package main\n" {
		t.Fatalf("output = %q", out.String())
	}
}

func TestCreateRunPostsBase64(t *testing.T) {
	t.Setenv("GC_TOKEN", "test-token")
	io, _, _, _ := iostreams.Test()
	var gotMethod, gotBody string
	opts := &createOptions{
		IO: io,
		HttpClient: func() (*http.Client, error) {
			return &http.Client{Transport: testutil.NewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				gotMethod = req.Method
				gotBody = readContentsBody(t, req)
				return contentsTestResponse(http.StatusOK, `{"commit":{"sha":"c1","message":"add"}}`), nil
			})}, nil
		},
		Repository: "owner/repo",
		Path:       "docs/a.txt",
		Content:    "hi",
		Message:    "add",
		Yes:        true,
	}

	if err := createRun(opts); err != nil {
		t.Fatalf("createRun() error = %v", err)
	}
	if gotMethod != "POST" {
		t.Fatalf("method = %q, want POST", gotMethod)
	}
	var body api.CreateContentOptions
	if err := json.Unmarshal([]byte(gotBody), &body); err != nil {
		t.Fatalf("body not JSON: %v (%s)", err, gotBody)
	}
	if body.Content != "aGk=" || body.Message != "add" {
		t.Fatalf("body = %+v", body)
	}
}

func TestCreateRunRequiresConfirmation(t *testing.T) {
	t.Setenv("GC_TOKEN", "test-token")
	io, _, _, _ := iostreams.Test()
	opts := &createOptions{
		IO: io,
		HttpClient: func() (*http.Client, error) {
			return &http.Client{Transport: testutil.NewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				return contentsTestResponse(http.StatusOK, `{"commit":{"sha":"c1"}}`), nil
			})}, nil
		},
		Repository: "owner/repo",
		Path:       "docs/a.txt",
		Content:    "hi",
		Message:    "add",
		Yes:        false,
	}

	err := createRun(opts)
	if err == nil {
		t.Fatal("createRun() error = nil, want confirmation error")
	}
	if !strings.Contains(err.Error(), "confirmation required") {
		t.Fatalf("error = %q, want confirmation error", err.Error())
	}
}

func TestUpdateRunFetchesSHAThenPuts(t *testing.T) {
	t.Setenv("GC_TOKEN", "test-token")
	io, _, _, _ := iostreams.Test()
	var methods []string
	var putBody string
	opts := &updateOptions{
		IO: io,
		HttpClient: func() (*http.Client, error) {
			return &http.Client{Transport: testutil.NewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				methods = append(methods, req.Method)
				if req.Method == "GET" {
					return contentsTestResponse(http.StatusOK, `{"type":"file","encoding":"base64","size":2,"name":"a.txt","path":"docs/a.txt","content":"aGk=","sha":"abc"}`), nil
				}
				putBody = readContentsBody(t, req)
				return contentsTestResponse(http.StatusOK, `{"commit":{"sha":"c2","message":"update"}}`), nil
			})}, nil
		},
		Repository: "owner/repo",
		Path:       "docs/a.txt",
		Content:    "world",
		Message:    "update",
		Yes:        true,
	}

	if err := updateRun(opts); err != nil {
		t.Fatalf("updateRun() error = %v", err)
	}
	if len(methods) != 2 || methods[0] != "GET" || methods[1] != "PUT" {
		t.Fatalf("methods = %v, want [GET PUT]", methods)
	}
	var body api.UpdateContentOptions
	if err := json.Unmarshal([]byte(putBody), &body); err != nil {
		t.Fatalf("PUT body not JSON: %v (%s)", err, putBody)
	}
	if body.SHA != "abc" || body.Content != "d29ybGQ=" {
		t.Fatalf("body = %+v", body)
	}
}

func TestDeleteRunFetchesSHAThenDeletes(t *testing.T) {
	t.Setenv("GC_TOKEN", "test-token")
	io, _, _, _ := iostreams.Test()
	var methods []string
	var delBody string
	opts := &deleteOptions{
		IO: io,
		HttpClient: func() (*http.Client, error) {
			return &http.Client{Transport: testutil.NewRoundTripFunc(func(req *http.Request) (*http.Response, error) {
				methods = append(methods, req.Method)
				if req.Method == "GET" {
					return contentsTestResponse(http.StatusOK, `{"type":"file","encoding":"base64","size":2,"name":"a.txt","path":"docs/a.txt","content":"aGk=","sha":"abc"}`), nil
				}
				delBody = readContentsBody(t, req)
				return contentsTestResponse(http.StatusOK, `{"commit":{"sha":"c3","message":"delete"}}`), nil
			})}, nil
		},
		Repository: "owner/repo",
		Path:       "docs/a.txt",
		Message:    "delete",
		Yes:        true,
	}

	if err := deleteRun(opts); err != nil {
		t.Fatalf("deleteRun() error = %v", err)
	}
	if len(methods) != 2 || methods[0] != "GET" || methods[1] != "DELETE" {
		t.Fatalf("methods = %v, want [GET DELETE]", methods)
	}
	if !strings.Contains(delBody, `"sha":"abc"`) || !strings.Contains(delBody, `"message":"delete"`) {
		t.Fatalf("DELETE body = %s", delBody)
	}
}

func readContentsBody(t *testing.T, req *http.Request) string {
	t.Helper()
	body, err := io.ReadAll(req.Body)
	if err != nil {
		t.Fatalf("io.ReadAll() error = %v", err)
	}
	return string(body)
}

func contentsTestResponse(status int, body string) *http.Response {
	return &http.Response{
		StatusCode: status,
		Status:     http.StatusText(status),
		Header:     make(http.Header),
		Body:       io.NopCloser(strings.NewReader(body)),
	}
}
