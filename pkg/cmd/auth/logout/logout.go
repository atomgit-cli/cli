// Package logout implements the auth logout command
package logout

import (
	"fmt"
	"net/http"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/MakeNowJust/heredoc/v2"
	"github.com/spf13/cobra"

	"gitcode.com/gitcode-cli/cli/pkg/cmd/auth/envtoken"
	cmdutil "gitcode.com/gitcode-cli/cli/pkg/cmdutil"
	"gitcode.com/gitcode-cli/cli/pkg/config"
	"gitcode.com/gitcode-cli/cli/pkg/iostreams"
)

type LogoutOptions struct {
	IO         *iostreams.IOStreams
	HttpClient func() (*http.Client, error)
	Config     func() (config.Config, error)

	// Flags
	Hostname string
	Username string
	Yes      bool
}

// NewCmdLogout creates the logout command
func NewCmdLogout(f *cmdutil.Factory, runF func(*LogoutOptions) error) *cobra.Command {
	opts := &LogoutOptions{
		IO:         f.IOStreams,
		HttpClient: f.HttpClient,
		Config:     f.Config,
	}

	cmd := &cobra.Command{
		Use:   "logout [<username>]",
		Short: "Log out of a GitCode account",
		Long: heredoc.Doc(`
			Log out of a GitCode account.

			This removes the stored authentication token.
			Hostnames are normalized and validated before logout.

			On the default host, token environment variables are not removed.
			The command prints current-session cleanup guidance on stderr.

			A positional <username> is equivalent to --username: it logs
			out that stored account, not the active one. Passing both
			with different values, or an empty username in either form,
			is a usage error; a username that is not stored exits with
			the available accounts listed.

				Non-interactive mode: Requires --yes to skip confirmation.
		`),
		// The success line mirrors a bare logout with an active account:
		// the message names the removed account (issue 678), so the example
		// shows the username form, not the host-only no-op form (issue 700).
		// Pinned by TestLogoutExampleMatchesActiveAccountOutput.
		Example: heredoc.Doc(`
			# Interactive logout with confirmation
			$ gc auth logout
			! This will log out of gitcode.com
			Type the hostname to confirm: gitcode.com
			✓ Cleared stored authentication for username on gitcode.com

			# Logout a specific stored account (positional, equals --username)
			$ gc auth logout second-account --yes

			# Logout from a specific hostname
			$ gc auth logout --hostname gitcode.com

			# Skip confirmation prompt
			$ gc auth logout --yes
		`),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			// An empty username — positional or via --username — is a
			// usage error, never a silent fallback to the active account
			// (issue 658: a script's unset variable must not log out the
			// active session). The docs promise the two forms are
			// equivalent; the guard is too.
			argument := ""
			if len(args) > 0 {
				argument = args[0]
			}
			flagSet := cmd.Flags().Changed("username")
			if flagSet && argument != "" && opts.Username != argument {
				return cmdutil.NewUsageError(fmt.Sprintf("conflicting usernames: %q (flag) and %q (argument); pass one", opts.Username, argument))
			}
			if len(args) > 0 {
				opts.Username = argument
			}
			if (flagSet || len(args) > 0) && opts.Username == "" {
				return cmdutil.NewUsageError("empty username; pass a username or omit the argument")
			}
			if runF != nil {
				return runF(opts)
			}
			return logoutRun(opts)
		},
	}

	cmd.Flags().StringVarP(&opts.Hostname, "hostname", "H", "", "Hostname of the GitCode instance to log out of (hostname only; normalized and validated)")
	cmd.Flags().StringVarP(&opts.Username, "username", "u", "", "The username to log out of")
	cmd.Flags().BoolVar(&opts.Yes, "yes", false, "Skip confirmation prompt")

	return cmd
}

func logoutRun(opts *LogoutOptions) error {
	// Set default hostname
	cfg, err := opts.Config()
	if err != nil {
		return fmt.Errorf("failed to read config: %w", err)
	}
	authCfg := cfg.Authentication()
	if opts.Hostname == "" {
		opts.Hostname, _ = authCfg.DefaultHost()
	}
	opts.Hostname, err = config.NormalizeTrustedHost(opts.Hostname)
	if err != nil {
		// Exit 1 like the auth family (login/status/token/switch); the
		// invalid host is a runtime input error, not a usage error
		// (issue 658).
		return err
	}

	// A broken environment is reported before the confirmation gate and
	// before the not-stored precheck (issue 677): both logout forms share
	// the env error and exit code, and the user is not put through the
	// ceremony only to learn the config directory is unresolvable.
	if err := cfg.ResolutionErr(); err != nil {
		return fmt.Errorf("failed to clear stored authentication: %w", err)
	}

	cs := opts.IO.ColorScheme()

	// Require confirmation before logout. When a specific account is
	// targeted, echo it: the confirmation is the last intent-alignment
	// checkpoint (issue 658 review — "meant bob, got active" must be
	// visible here).
	confirmTarget := opts.Hostname
	if opts.Username != "" {
		confirmTarget = opts.Username + " on " + opts.Hostname
	}
	if err := cmdutil.ConfirmOrAbort(cmdutil.ConfirmOptions{
		IO:       opts.IO,
		Yes:      opts.Yes,
		Expected: opts.Hostname,
		Prompt:   fmt.Sprintf("! This will log out of %s\nType the hostname to confirm: ", confirmTarget),
	}); err != nil {
		return err
	}

	// A named account that is not stored is exit 3 with the available
	// accounts — the switch family pattern — instead of a silent no-op
	// success (issue 658 review: a typo must not read as "logged out").
	if opts.Username != "" {
		users := authCfg.LoginUsers(opts.Hostname)
		if !slices.Contains(users, opts.Username) {
			msg := fmt.Sprintf("account %q is not stored for %s; available: %s", opts.Username, opts.Hostname, strings.Join(users, ", "))
			if len(users) == 0 {
				// An empty list would render a dangling "available: "
				// trailer — every fresh-install named logout hits this
				// (found in review of the issue 676 fix).
				msg = fmt.Sprintf("account %q is not stored for %s; no accounts are stored on this host", opts.Username, opts.Hostname)
			}
			return cmdutil.NewNotFoundError(msg, nil)
		}
	}

	// Resolve the account a bare logout actually removes, so the success
	// message reports exactly what was cleared instead of over-claiming
	// the whole host (issue 678). With no active account the bare logout
	// is a grounded no-op and keeps the host-only message.
	resolvedUsername := opts.Username
	if resolvedUsername == "" {
		if active, _ := authCfg.ActiveUser(opts.Hostname); active != "" {
			resolvedUsername = active
		}
	}

	if err := authCfg.Logout(opts.Hostname, opts.Username); err != nil {
		return fmt.Errorf("failed to clear stored authentication: %w", err)
	}

	if resolvedUsername != "" {
		fmt.Fprintf(opts.IO.Out, "%s Cleared stored authentication for %s on %s\n", cs.Green("✓"), resolvedUsername, opts.Hostname)
	} else {
		fmt.Fprintf(opts.IO.Out, "%s Cleared stored authentication for %s\n", cs.Green("✓"), opts.Hostname)
	}
	if opts.Hostname == "gitcode.com" {
		envVars := envtoken.SetEnvVars(os.LookupEnv)
		if len(envVars) > 0 {
			fmt.Fprint(opts.IO.ErrOut, "\n"+envtoken.ShortWarning(envtoken.Options{
				EnvVars: envVars,
				GOOS:    runtime.GOOS,
			}))
		}
	}

	return nil
}
