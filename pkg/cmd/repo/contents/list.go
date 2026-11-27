package contents

import (
	"fmt"
	"net/http"
	"strings"

	"github.com/MakeNowJust/heredoc/v2"
	"github.com/spf13/cobra"

	"gitcode.com/gitcode-cli/cli/api"
	cmdutil "gitcode.com/gitcode-cli/cli/pkg/cmdutil"
	"gitcode.com/gitcode-cli/cli/pkg/iostreams"
)

type listOptions struct {
	IO         *iostreams.IOStreams
	HttpClient func() (*http.Client, error)
	BaseRepo   func() (string, error)

	Repository string
	Path       string
	Ref        string
	JSON       bool
}

// NewCmdList creates the repo contents list command.
func NewCmdList(f *cmdutil.Factory, runF func(*listOptions) error) *cobra.Command {
	opts := &listOptions{
		IO:         f.IOStreams,
		HttpClient: f.HttpClient,
		BaseRepo:   f.BaseRepo,
	}

	cmd := &cobra.Command{
		Use:   "list [path]",
		Short: "List files in a repository",
		Long: heredoc.Doc(`
			List file paths in a GitCode repository.

			The optional path argument filters results by file name. Use --ref
			to list files at a specific branch, tag or commit.
		`),
		Example: heredoc.Doc(`
			# List all files
			$ gc repo contents list -R owner/repo

			# List files matching a name at a specific ref
			$ gc repo contents list README -R owner/repo --ref develop

			# Output as JSON
			$ gc repo contents list -R owner/repo --json
		`),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				opts.Path = strings.TrimSpace(args[0])
			}
			if runF != nil {
				return runF(opts)
			}
			return listRun(opts)
		},
	}

	cmd.Flags().StringVarP(&opts.Repository, "repo", "R", "", "Repository (owner/repo)")
	cmd.Flags().StringVar(&opts.Ref, "ref", "", "Branch, tag or commit to list from")
	cmdutil.AddJSONFlag(cmd, &opts.JSON)

	return cmd
}

func listRun(opts *listOptions) error {
	client, owner, repo, err := resolveClientAndRepo(opts.HttpClient, opts.Repository, opts.BaseRepo)
	if err != nil {
		return err
	}

	files, err := api.ListRepositoryFiles(client, owner, repo, opts.Ref, opts.Path)
	if err != nil {
		return fmt.Errorf("failed to list files: %w", err)
	}

	if opts.JSON {
		return cmdutil.WriteJSON(opts.IO.Out, files)
	}

	if len(files) == 0 {
		fmt.Fprintln(opts.IO.Out, "No files found.")
		return nil
	}
	for _, f := range files {
		fmt.Fprintln(opts.IO.Out, f)
	}
	return nil
}
