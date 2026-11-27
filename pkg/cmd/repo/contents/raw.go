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

type rawOptions struct {
	IO         *iostreams.IOStreams
	HttpClient func() (*http.Client, error)
	BaseRepo   func() (string, error)

	Repository string
	Path       string
	Ref        string
}

// NewCmdRaw creates the repo contents raw command.
func NewCmdRaw(f *cmdutil.Factory, runF func(*rawOptions) error) *cobra.Command {
	opts := &rawOptions{
		IO:         f.IOStreams,
		HttpClient: f.HttpClient,
		BaseRepo:   f.BaseRepo,
	}

	cmd := &cobra.Command{
		Use:   "raw <path>",
		Short: "View the raw contents of a file",
		Long: heredoc.Doc(`
			Print the raw (undecoded) contents of a file to standard output.

			Unlike "view", the output is not re-encoded or wrapped, which makes
			this suitable for piping into a local file or another program.
		`),
		Example: heredoc.Doc(`
			# Print raw contents
			$ gc repo contents raw README.md -R owner/repo

			# Save raw contents to a file
			$ gc repo contents raw README.md -R owner/repo > README.md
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
			return rawRun(opts)
		},
	}

	cmd.Flags().StringVarP(&opts.Repository, "repo", "R", "", "Repository (owner/repo)")
	cmd.Flags().StringVar(&opts.Ref, "ref", "", "Branch, tag or commit to read from")

	return cmd
}

func rawRun(opts *rawOptions) error {
	client, owner, repo, err := resolveClientAndRepo(opts.HttpClient, opts.Repository, opts.BaseRepo)
	if err != nil {
		return err
	}

	raw, err := api.GetRepositoryContentRaw(client, owner, repo, opts.Path, opts.Ref)
	if err != nil {
		return cmdutil.WrapNotFound(err, "file %q not found in %s/%s", opts.Path, owner, repo)
	}

	fmt.Fprint(opts.IO.Out, raw)
	return nil
}
