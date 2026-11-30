// Package contents implements the repo contents command group.
package contents

import (
	"encoding/base64"
	"fmt"
	"io"
	"net/http"

	"github.com/spf13/cobra"

	"gitcode.com/gitcode-cli/cli/api"
	cmdutil "gitcode.com/gitcode-cli/cli/pkg/cmdutil"
	"gitcode.com/gitcode-cli/cli/pkg/iostreams"
)

// NewCmdContents creates the repo contents command group.
func NewCmdContents(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "contents <command>",
		Short: "Manage repository file contents",
		Long:  "Read, list, create, update and delete files in a GitCode repository.",
	}

	cmd.AddCommand(NewCmdView(f, nil))
	cmd.AddCommand(NewCmdList(f, nil))
	cmd.AddCommand(NewCmdRaw(f, nil))
	cmd.AddCommand(NewCmdCreate(f, nil))
	cmd.AddCommand(NewCmdUpdate(f, nil))
	cmd.AddCommand(NewCmdDelete(f, nil))

	return cmd
}

// resolveClientAndRepo builds an authenticated client and resolves owner/repo
// from the explicit -R flag or the current git repository.
func resolveClientAndRepo(httpClient func() (*http.Client, error), repository string, baseRepo func() (string, error)) (*api.Client, string, string, error) {
	client, err := cmdutil.AuthenticatedClientFromFactory(httpClient)
	if err != nil {
		return nil, "", "", err
	}
	resolved, err := cmdutil.ResolveRepo(repository, baseRepo)
	if err != nil {
		return nil, "", "", err
	}
	owner, repo, err := cmdutil.ParseRepo(resolved)
	if err != nil {
		return nil, "", "", err
	}
	return client, owner, repo, nil
}

// resolveContent resolves the file content from --content or --file. Exactly
// one must be supplied; --file - reads from stdin. The returned content is
// never trimmed so file bytes are preserved exactly.
func resolveContent(content, file string, stdin io.Reader) (string, error) {
	if content != "" && file != "" {
		return "", cmdutil.NewUsageError("cannot use both --content and --file")
	}
	if content != "" {
		if err := cmdutil.ScanContentForSecrets(content); err != nil {
			return "", err
		}
		return content, nil
	}
	if file != "" {
		if file == "-" {
			text, err := cmdutil.ReadTextFromFlag(stdin, "--file")
			if err != nil {
				return "", err
			}
			return text, nil
		}
		text, err := cmdutil.ReadTextFile(file)
		if err != nil {
			return "", fmt.Errorf("failed to read file %s: %w", file, err)
		}
		return text, nil
	}
	return "", cmdutil.NewUsageError("content is required; use --content or --file")
}

// confirmWrite enforces the destructive-action confirmation for create/update/
// delete. It asks the user to retype the file path unless --yes is set.
func confirmWrite(io *iostreams.IOStreams, yes bool, repository, path, action string) error {
	return cmdutil.ConfirmOrAbort(cmdutil.ConfirmOptions{
		IO:       io,
		Yes:      yes,
		Expected: path,
		Prompt: fmt.Sprintf("! This will %s %s in %s.\nType the file path to confirm: ",
			action, io.ColorScheme().Bold(path), io.ColorScheme().Bold(repository)),
	})
}

// writeResult is the JSON output for create/update/delete.
type writeResult struct {
	Path   string `json:"path"`
	Action string `json:"action"`
	Commit string `json:"commit"`
}

func encodeBase64(s string) string {
	return base64.StdEncoding.EncodeToString([]byte(s))
}
