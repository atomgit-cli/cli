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

type createOptions struct {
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

// NewCmdCreate creates the repo contents create command.
func NewCmdCreate(f *cmdutil.Factory, runF func(*createOptions) error) *cobra.Command {
	opts := &createOptions{
		IO:         f.IOStreams,
		HttpClient: f.HttpClient,
		BaseRepo:   f.BaseRepo,
	}

	cmd := &cobra.Command{
		Use:   "create <path>",
		Short: "Create a new file in a repository",
		Long: heredoc.Doc(`
			Create a new file in a GitCode repository.

			The file contents are provided via --content or --file (use "-" to
			read from standard input). The operation is destructive and requires
			confirmation unless --yes is set.
		`),
		Example: heredoc.Doc(`
			# Create a file from a string
			$ gc repo contents create docs/notes.md --message "add notes" --content "hello" -R owner/repo --yes

			# Create a file from a local file
			$ gc repo contents create docs/notes.md --message "add notes" --file notes.md -R owner/repo --yes

			# Create a file from stdin
			$ cat notes.md | gc repo contents create docs/notes.md --message "add notes" --file - -R owner/repo --yes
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
			return createRun(opts)
		},
	}

	cmd.Flags().StringVarP(&opts.Repository, "repo", "R", "", "Repository (owner/repo)")
	cmd.Flags().StringVar(&opts.Message, "message", "", "Commit message")
	cmd.Flags().StringVar(&opts.Content, "content", "", "File content (string)")
	cmd.Flags().StringVar(&opts.File, "file", "", "Read content from a local file (use \"-\" for stdin)")
	cmd.Flags().StringVar(&opts.Branch, "branch", "", "Branch to commit to (default: repository default branch)")
	cmd.Flags().BoolVarP(&opts.Yes, "yes", "y", false, "Skip confirmation prompt")
	cmdutil.AddJSONFlag(cmd, &opts.JSON)

	return cmd
}

func createRun(opts *createOptions) error {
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
	if err := confirmWrite(opts.IO, opts.Yes, owner+"/"+repo, opts.Path, "create"); err != nil {
		return err
	}

	result, err := api.CreateRepositoryContent(client, owner, repo, opts.Path, &api.CreateContentOptions{
		Content: encodeBase64(content),
		Message: opts.Message,
		Branch:  opts.Branch,
	})
	if err != nil {
		return fmt.Errorf("failed to create file: %w", err)
	}

	if opts.JSON {
		return cmdutil.WriteJSON(opts.IO.Out, writeResult{Path: opts.Path, Action: "created", Commit: result.Commit.SHA})
	}
	fmt.Fprintf(opts.IO.Out, "Created %s (commit %s)\n", opts.Path, result.Commit.SHA)
	return nil
}
