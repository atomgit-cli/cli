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

type updateOptions struct {
	IO         *iostreams.IOStreams
	HttpClient func() (*http.Client, error)
	BaseRepo   func() (string, error)

	Repository string
	Path       string
	Content    string
	File       string
	Message    string
	Branch     string
	Yes        bool
	JSON       bool
}

// NewCmdUpdate creates the repo contents update command.
func NewCmdUpdate(f *cmdutil.Factory, runF func(*updateOptions) error) *cobra.Command {
	opts := &updateOptions{
		IO:         f.IOStreams,
		HttpClient: f.HttpClient,
		BaseRepo:   f.BaseRepo,
	}

	cmd := &cobra.Command{
		Use:   "update <path>",
		Short: "Update a file in a repository",
		Long: heredoc.Doc(`
			Update the contents of an existing file in a GitCode repository.

			The current file is read to obtain its latest SHA, then overwritten
			with the new content from --content or --file (use "-" for stdin).
			The operation requires confirmation unless --yes is set.
		`),
		Example: heredoc.Doc(`
			# Update a file from a string
			$ gc repo contents update docs/notes.md --message "update notes" --content "world" -R owner/repo --yes

			# Update a file from a local file
			$ gc repo contents update docs/notes.md --message "update notes" --file notes.md -R owner/repo --yes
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
			return updateRun(opts)
		},
	}

	cmd.Flags().StringVarP(&opts.Repository, "repo", "R", "", "Repository (owner/repo)")
	cmd.Flags().StringVar(&opts.Message, "message", "", "Commit message")
	cmd.Flags().StringVar(&opts.Content, "content", "", "New file content (string)")
	cmd.Flags().StringVar(&opts.File, "file", "", "Read content from a local file (use \"-\" for stdin)")
	cmd.Flags().StringVar(&opts.Branch, "branch", "", "Branch to commit to (default: repository default branch)")
	cmd.Flags().BoolVarP(&opts.Yes, "yes", "y", false, "Skip confirmation prompt")
	cmdutil.AddJSONFlag(cmd, &opts.JSON)

	return cmd
}

func updateRun(opts *updateOptions) error {
	if strings.TrimSpace(opts.Message) == "" {
		return cmdutil.NewUsageError("--message is required")
	}
	content, err := resolveContent(opts.Content, opts.File, opts.IO.In)
	if err != nil {
		return err
	}

	client, owner, repo, err := resolveClientAndRepo(opts.HttpClient, opts.Repository, opts.BaseRepo)
	if err != nil {
		return err
	}

	current, err := api.GetRepositoryContent(client, owner, repo, opts.Path, opts.Branch)
	if err != nil {
		return cmdutil.WrapNotFound(err, "file %q not found in %s/%s", opts.Path, owner, repo)
	}
	if err := confirmWrite(opts.IO, opts.Yes, owner+"/"+repo, opts.Path, "update"); err != nil {
		return err
	}

	result, err := api.UpdateRepositoryContent(client, owner, repo, opts.Path, &api.UpdateContentOptions{
		Content: encodeBase64(content),
		SHA:     current.SHA,
		Message: opts.Message,
		Branch:  opts.Branch,
	})
	if err != nil {
		return fmt.Errorf("failed to update file: %w", err)
	}

	if opts.JSON {
		return cmdutil.WriteJSON(opts.IO.Out, writeResult{Path: opts.Path, Action: "updated", Commit: result.Commit.SHA})
	}
	fmt.Fprintf(opts.IO.Out, "Updated %s (commit %s)\n", opts.Path, result.Commit.SHA)
	return nil
}
