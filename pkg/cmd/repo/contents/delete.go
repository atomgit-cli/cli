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

type deleteOptions struct {
	IO         *iostreams.IOStreams
	HttpClient func() (*http.Client, error)
	BaseRepo   func() (string, error)

	Repository string
	Path       string
	Message    string
	Branch     string
	Yes        bool
	JSON       bool
}

// NewCmdDelete creates the repo contents delete command.
func NewCmdDelete(f *cmdutil.Factory, runF func(*deleteOptions) error) *cobra.Command {
	opts := &deleteOptions{
		IO:         f.IOStreams,
		HttpClient: f.HttpClient,
		BaseRepo:   f.BaseRepo,
	}

	cmd := &cobra.Command{
		Use:   "delete <path>",
		Short: "Delete a file in a repository",
		Long: heredoc.Doc(`
			Delete a file from a GitCode repository.

			The current file is read to obtain its latest SHA before deletion.
			The operation is irreversible and requires confirmation unless
			--yes is set.
		`),
		Example: heredoc.Doc(`
			# Delete a file (with confirmation)
			$ gc repo contents delete docs/notes.md --message "remove notes" -R owner/repo

			# Delete a file without confirmation
			$ gc repo contents delete docs/notes.md --message "remove notes" -R owner/repo --yes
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
			return deleteRun(opts)
		},
	}

	cmd.Flags().StringVarP(&opts.Repository, "repo", "R", "", "Repository (owner/repo)")
	cmd.Flags().StringVar(&opts.Message, "message", "", "Commit message")
	cmd.Flags().StringVar(&opts.Branch, "branch", "", "Branch to delete from (default: repository default branch)")
	cmd.Flags().BoolVarP(&opts.Yes, "yes", "y", false, "Skip confirmation prompt")
	cmdutil.AddJSONFlag(cmd, &opts.JSON)

	return cmd
}

func deleteRun(opts *deleteOptions) error {
	if strings.TrimSpace(opts.Message) == "" {
		return cmdutil.NewUsageError("--message is required")
	}

	client, owner, repo, err := resolveClientAndRepo(opts.HttpClient, opts.Repository, opts.BaseRepo)
	if err != nil {
		return err
	}

	current, err := api.GetRepositoryContent(client, owner, repo, opts.Path, opts.Branch)
	if err != nil {
		return cmdutil.WrapNotFound(err, "file %q not found in %s/%s", opts.Path, owner, repo)
	}
	if err := confirmWrite(opts.IO, opts.Yes, owner+"/"+repo, opts.Path, "delete"); err != nil {
		return err
	}

	result, err := api.DeleteRepositoryContent(client, owner, repo, opts.Path, &api.DeleteContentOptions{
		SHA:     current.SHA,
		Message: opts.Message,
		Branch:  opts.Branch,
	})
	if err != nil {
		return fmt.Errorf("failed to delete file: %w", err)
	}

	if opts.JSON {
		return cmdutil.WriteJSON(opts.IO.Out, writeResult{Path: opts.Path, Action: "deleted", Commit: result.Commit.SHA})
	}
	fmt.Fprintf(opts.IO.Out, "Deleted %s (commit %s)\n", opts.Path, result.Commit.SHA)
	return nil
}
