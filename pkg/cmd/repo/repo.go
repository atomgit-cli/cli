// Package repo implements repository commands
package repo

import (
	"github.com/spf13/cobra"

	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/archive"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/branch"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/branchprotection"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/clone"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/contents"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/create"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/delete"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/edit"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/fork"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/list"
	logcmd "gitcode.com/gitcode-cli/cli/pkg/cmd/repo/log"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/prsettings"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/setdefault"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/stats"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/sync"
	"gitcode.com/gitcode-cli/cli/pkg/cmd/repo/view"
	cmdutil "gitcode.com/gitcode-cli/cli/pkg/cmdutil"
)

// NewCmdRepo creates the repo command
func NewCmdRepo(f *cmdutil.Factory) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "repo <command>",
		Short: "Manage GitCode repositories",
		Long:  "Work with GitCode repositories.",
		Annotations: map[string]string{
			cmdutil.TopicAnnotation: "repo",
		},
	}

	cmd.AddCommand(archive.NewCmdArchive(f, nil))
	cmd.AddCommand(archive.NewCmdUnarchive(f, nil))
	cmd.AddCommand(branch.NewCmdBranch(f))
	cmd.AddCommand(branchprotection.NewCmdBranchProtection(f))
	cmd.AddCommand(prsettings.NewCmdPRSettings(f))
	cmd.AddCommand(clone.NewCmdClone(f, nil))
	cmd.AddCommand(contents.NewCmdContents(f))
	cmd.AddCommand(create.NewCmdCreate(f, nil))
	cmd.AddCommand(edit.NewCmdEdit(f, nil))
	cmd.AddCommand(fork.NewCmdFork(f, nil))
	cmd.AddCommand(view.NewCmdView(f, nil))
	cmd.AddCommand(list.NewCmdList(f, nil))
	cmd.AddCommand(logcmd.NewCmdLog(f, nil))
	cmd.AddCommand(sync.NewCmdSync(f, nil))
	cmd.AddCommand(delete.NewCmdDelete(f, nil))
	cmd.AddCommand(stats.NewCmdStats(f, nil))
	cmd.AddCommand(setdefault.NewCmdSetDefault(f, nil))

	return cmd
}
