package contents

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"

	"github.com/MakeNowJust/heredoc/v2"
	"github.com/spf13/cobra"

	"gitcode.com/gitcode-cli/cli/api"
	cmdutil "gitcode.com/gitcode-cli/cli/pkg/cmdutil"
	"gitcode.com/gitcode-cli/cli/pkg/iostreams"
)

type viewOptions struct {
	IO         *iostreams.IOStreams
	HttpClient func() (*http.Client, error)
	BaseRepo   func() (string, error)

	Repository string
	Path       string
	Ref        string
	JSON       bool
}

type viewResult struct {
	Path     string `json:"path"`
	Type     string `json:"type"`
	Size     int64  `json:"size"`
	SHA      string `json:"sha"`
	Encoding string `json:"encoding"`
	Content  string `json:"content,omitempty"`
}

// NewCmdView creates the repo contents view command.
func NewCmdView(f *cmdutil.Factory, runF func(*viewOptions) error) *cobra.Command {
	opts := &viewOptions{
		IO:         f.IOStreams,
		HttpClient: f.HttpClient,
		BaseRepo:   f.BaseRepo,
	}

	cmd := &cobra.Command{
		Use:   "view <path>",
		Short: "View a file in a repository",
		Long: heredoc.Doc(`
			View the contents of a file in a GitCode repository.

			The file contents are decoded and printed to standard output. Use
			--json for a structured object that includes the raw metadata.
		`),
		Example: heredoc.Doc(`
			# View a file
			$ gc repo contents view README.md -R owner/repo

			# View a file at a specific ref
			$ gc repo contents view docs/guide.md -R owner/repo --ref develop

			# Output as JSON
			$ gc repo contents view README.md -R owner/repo --json
		`),
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			opts.Path = strings.TrimSpace(args[0])
			if opts.Path == "" {
				return cmdutil.NewUsageError("file path cannot be empty")
			}
			if runF != nil {
				return runF(opts)
			}
			return viewRun(opts)
		},
	}

	cmd.Flags().StringVarP(&opts.Repository, "repo", "R", "", "Repository (owner/repo)")
	cmd.Flags().StringVar(&opts.Ref, "ref", "", "Branch, tag or commit to read from")
	cmdutil.AddJSONFlag(cmd, &opts.JSON)

	return cmd
}

func viewRun(opts *viewOptions) error {
	client, owner, repo, err := resolveClientAndRepo(opts.HttpClient, opts.Repository, opts.BaseRepo)
	if err != nil {
		return err
	}

	content, err := api.GetRepositoryContent(client, owner, repo, opts.Path, opts.Ref)
	if err != nil {
		return cmdutil.WrapNotFound(err, "file %q not found in %s/%s", opts.Path, owner, repo)
	}

	if content.Type == "dir" {
		return viewDirectory(opts, content)
	}

	if opts.JSON {
		return cmdutil.WriteJSON(opts.IO.Out, viewResult{
			Path:     content.Path,
			Type:     content.Type,
			Size:     content.Size,
			SHA:      content.SHA,
			Encoding: content.Encoding,
			Content:  decodeContent(content),
		})
	}

	fmt.Fprint(opts.IO.Out, decodeContent(content))
	return nil
}

// viewDirectory prints the child entries of a directory path. The server
// returns a directory as an array of entries, so this reuses the list output
// shape: one path per line (or a JSON array of paths).
func viewDirectory(opts *viewOptions, content *api.RepositoryContent) error {
	paths := make([]string, 0, len(content.Entries))
	for _, e := range content.Entries {
		p := e.Path
		if p == "" {
			p = e.Name
		}
		paths = append(paths, p)
	}

	if opts.JSON {
		return cmdutil.WriteJSON(opts.IO.Out, paths)
	}
	for _, p := range paths {
		fmt.Fprintln(opts.IO.Out, p)
	}
	return nil
}

// decodeContent decodes base64 file content into a plain string. It returns
// the empty string when the entry is a directory or the content is missing.
func decodeContent(content *api.RepositoryContent) string {
	if content == nil || content.Type == "dir" || content.Encoding != "base64" || content.Content == "" {
		return ""
	}
	decoded, err := base64.StdEncoding.DecodeString(content.Content)
	if err != nil {
		return ""
	}
	return string(decoded)
}
