// Package switchcmd implements the auth switch command.
package switchcmd

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"

	"github.com/MakeNowJust/heredoc/v2"
	"github.com/spf13/cobra"

	"gitcode.com/gitcode-cli/cli/pkg/cmdutil"
	"gitcode.com/gitcode-cli/cli/pkg/config"
	"gitcode.com/gitcode-cli/cli/pkg/iostreams"
)

type SwitchOptions struct {
	IO     *iostreams.IOStreams
	Config func() (config.Config, error)

	// Arguments
	Username string

	// Flags
	Hostname string
	JSON     bool
}

// switchJSON is the stable --json output shape. Field order is part of the
// output contract: hostname, active_user.
type switchJSON struct {
	Hostname   string `json:"hostname"`
	ActiveUser string `json:"active_user"`
}

// NewCmdSwitch creates the auth switch command.
func NewCmdSwitch(f *cmdutil.Factory, runF func(*SwitchOptions) error) *cobra.Command {
	opts := &SwitchOptions{
		IO:     f.IOStreams,
		Config: f.Config,
	}

	cmd := &cobra.Command{
		Use:   "switch [<username>]",
		Short: "Switch the active account for a host",
		Long: heredoc.Doc(`
			Switch the active account on a host between locally stored
			logins. Each host keeps one active_user; all authenticated
			commands use that account's token afterwards.

			With no argument, an interactive prompt lists the stored
			accounts for the host (the current one is marked). In
			non-interactive contexts pass the username explicitly.

			Switching is a local, scoped operation: it rewrites active_user
			for the target host in the config directory's auth.json, never
			calls the API, and does not change the default host. Tokens
			provided by GC_TOKEN/GITCODE_TOKEN environment variables keep
			overriding any switched account (see docs/AUTH.md).
		`),
		Example: heredoc.Doc(`
			# Switch to a stored account on the default host
			$ gc auth switch second-account

			# Switch interactively (lists the stored accounts)
			$ gc auth switch

			# Switch on a specific host
			$ gc auth switch deploy-bot --hostname gitcode.com

			# Machine-readable output
			$ gc auth switch second-account --json
		`),
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				opts.Username = args[0]
			}
			if runF != nil {
				return runF(opts)
			}
			return switchRun(opts)
		},
	}

	cmd.Flags().StringVarP(&opts.Hostname, "hostname", "H", "", "Switch the account on a specific hostname")
	cmdutil.AddJSONFlag(cmd, &opts.JSON)

	return cmd
}

func switchRun(opts *SwitchOptions) error {
	cfg, err := opts.Config()
	if err != nil {
		return fmt.Errorf("failed to read config: %w", err)
	}
	authCfg := cfg.Authentication()

	hostname := opts.Hostname
	if hostname == "" {
		if resolved, _ := authCfg.DefaultHost(); resolved != "" {
			hostname = resolved
		}
	}
	hostname, err = config.NormalizeTrustedHost(hostname)
	if err != nil {
		return err
	}

	// A broken environment is reported before the not-stored precheck
	// (issue 677): "no stored accounts" steered users whose accounts sat
	// in an unreachable HOME toward a doomed re-login detour.
	if err := cfg.ResolutionErr(); err != nil {
		return fmt.Errorf("failed to switch account: %w", err)
	}

	users := authCfg.LoginUsers(hostname)
	if len(users) == 0 {
		// An empty list is ambiguous: it is either a genuinely fresh install
		// or accounts that are present but unreadable. LoginUsers deliberately
		// swallows the read error so the command stays usable, so probe the
		// auth state directly here — a corrupted or unreadable auth.json must
		// not steer the user toward a doomed re-login with a "no stored
		// accounts" hint (issue 668).
		if readErr := authCfg.AuthStateReadError(); readErr != nil {
			return fmt.Errorf("failed to switch account: cannot read stored accounts for %s (auth.json is unreadable or corrupted): %w", hostname, readErr)
		}
		return cmdutil.NewNotFoundError(fmt.Sprintf("no stored accounts for %s; run gc auth login to add one", hostname), nil)
	}
	// Stored account names are echoed in listings, prompts, and error
	// hints; a corrupted auth.json must not inject terminal escape
	// sequences through them (git-credential applies the same idea to its
	// protocol output).
	for _, name := range users {
		if name == "" || cmdutil.HasTerminalUnsafeChars(name) {
			return fmt.Errorf("corrupted login state for %s: stored account names are empty or contain control characters; inspect auth.json", hostname)
		}
	}

	username := opts.Username
	if username == "" {
		if !opts.IO.CanPrompt() {
			return cmdutil.NewUsageError("interactive switch requires a usable prompt (no TTY or --no-interactive); pass a username (gc auth switch <username>)")
		}
		username, err = promptSwitch(opts.IO, authCfg, hostname, users)
		if err != nil {
			return err
		}
	}

	if !slices.Contains(users, username) {
		// The empty-list case cannot occur here: the same function
		// returns early above with "no stored accounts" when the list is
		// empty (an
		// earlier review round added a dead empty branch here — removed;
		// logout.go keeps the real fix, its precheck lacks the early
		// return).
		return cmdutil.NewNotFoundError(fmt.Sprintf("account %q is not stored for %s; available: %s", username, hostname, strings.Join(users, ", ")), nil)
	}

	if err := authCfg.SwitchUser(hostname, username); err != nil {
		return fmt.Errorf("failed to switch account: %w", err)
	}

	if opts.JSON {
		return cmdutil.WriteJSON(opts.IO.Out, switchJSON{
			Hostname:   hostname,
			ActiveUser: username,
		})
	}

	cs := opts.IO.ColorScheme()
	fmt.Fprintf(opts.IO.Out, "%s Switched to %s on %s\n", cs.Green("✓"), cs.Bold(username), hostname)
	// The switched account only takes effect for commands that read the
	// stored state; on the default host an environment token keeps
	// overriding them (custom hosts always read local state — the host
	// propagation semantics; the git credential helper is unaffected by
	// design). Same warning family as login/logout (issue 646 review).
	envVars := make([]string, 0, 2)
	if hostname == "gitcode.com" {
		for _, name := range []string{"GC_TOKEN", "GITCODE_TOKEN"} {
			if os.Getenv(name) != "" {
				envVars = append(envVars, name)
			}
		}
	}
	if len(envVars) > 0 {
		fmt.Fprintf(opts.IO.ErrOut, "Note: %s is set; business commands keep using the environment token (the git credential helper still serves the switched account).\n", strings.Join(envVars, " / "))
	}
	return nil
}

// promptSwitch lists the stored accounts with the current one marked and
// returns one selection (issue 670). On a terminal the list is navigable
// with the up/down arrows (Home/End, j/k and 1-9 also work), Enter
// confirms and Esc or Ctrl-C cancels; anywhere else — a piped stdin, a
// wrapper without a terminal descriptor, or a terminal whose raw mode
// cannot be enabled — it keeps the historical numbered line prompt, which
// accepts either the number or the exact username. The prompt block goes
// to stderr so machine-readable stdout (e.g. --json) stays pure while the
// selection remains visible.
func promptSwitch(streams *iostreams.IOStreams, authCfg config.AuthConfig, hostname string, users []string) (string, error) {
	current, _ := authCfg.ActiveUser(hostname)

	items := make([]cmdutil.SelectItem, len(users))
	defaultIndex := 0
	for i, name := range users {
		items[i] = cmdutil.SelectItem{Value: name, Label: name}
		if name == current {
			items[i].Note = "current"
			// The highlighted row starts on the account already in
			// use: Enter alone is then a no-op confirmation rather
			// than an accidental switch.
			defaultIndex = i
		}
	}

	username, err := cmdutil.Select(cmdutil.SelectOptions{
		IO:           streams,
		Prompt:       fmt.Sprintf("Switch account on %s", hostname),
		Items:        items,
		Default:      defaultIndex,
		ChoicePrompt: fmt.Sprintf("Choose an account [1-%d]", len(users)),
	})
	if err != nil {
		switch {
		case errors.Is(err, cmdutil.ErrSelectAborted):
			// Esc/Ctrl-C is a deliberate cancellation, not a broken
			// prompt: report it as cancelled and keep exit code 2 so
			// scripts see the same "nothing was selected" outcome.
			return "", cmdutil.NewUsageError("switch cancelled; pass a username (gc auth switch <username>) to skip the prompt")
		case errors.Is(err, cmdutil.ErrSelectUnavailable):
			// Closed/empty stdin: the same guidance the command gives
			// when there is no TTY at all, instead of the generic
			// "invalid selection" the numbered reader used to emit.
			return "", cmdutil.NewUsageError("interactive switch requires a usable prompt (no TTY or --no-interactive); pass a username (gc auth switch <username>)")
		}
		return "", err
	}
	return username, nil
}
