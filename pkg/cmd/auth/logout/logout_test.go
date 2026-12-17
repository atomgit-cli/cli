package logout

import (
	"runtime"
	"strings"
	"testing"

	cmdutil "gitcode.com/gitcode-cli/cli/pkg/cmdutil"
	"gitcode.com/gitcode-cli/cli/pkg/config"
	"gitcode.com/gitcode-cli/cli/pkg/iostreams"
)

func TestLogoutRunRemovesStoredToken(t *testing.T) {
	t.Setenv("GC_CONFIG_DIR", t.TempDir())
	t.Setenv("GC_TOKEN", "")
	t.Setenv("GITCODE_TOKEN", "")

	cfg := config.New()
	if _, err := cfg.Authentication().Login("gitcode.com", "tester", "stored-token", "https", false); err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	f := cmdutil.TestFactory()
	out := &strings.Builder{}
	f.IOStreams.Out = out

	opts := &LogoutOptions{
		IO:         f.IOStreams,
		HttpClient: f.HttpClient,
		Config: func() (config.Config, error) {
			return config.New(), nil
		},
		Yes: true, // Skip confirmation in test
	}

	if err := logoutRun(opts); err != nil {
		t.Fatalf("logoutRun() error = %v", err)
	}

	token, source := config.New().Authentication().ActiveToken("gitcode.com")
	if token != "" || source != "" {
		t.Fatalf("ActiveToken() after logout = %q, %q", token, source)
	}
	// A bare logout removes the active account, so the message names that
	// account (issue 678) instead of over-claiming the whole host.
	if !strings.Contains(out.String(), "Cleared stored authentication for tester on gitcode.com") {
		t.Fatalf("output = %q", out.String())
	}
}

// Issue 678: a bare logout reports exactly the account it removed (the
// active one) rather than over-claiming the whole host — "meant alice, got
// the host" must be visible in the success message.
func TestLogoutBareResolvesActiveUserInMessage(t *testing.T) {
	t.Setenv("GC_CONFIG_DIR", t.TempDir())
	cfg := config.New()
	auth := cfg.Authentication()
	if _, err := auth.Login("gitcode.com", "alice", "tokenA", "https", false); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Login("gitcode.com", "bob", "tokenB", "https", false); err != nil {
		t.Fatal(err)
	}
	io, _, out, _ := iostreams.Test()
	err := logoutRun(&LogoutOptions{IO: io, Config: func() (config.Config, error) { return cfg, nil }, Hostname: "gitcode.com", Yes: true})
	if err != nil {
		t.Fatalf("logoutRun() error = %v", err)
	}
	if !strings.Contains(out.String(), "for bob on gitcode.com") {
		t.Fatalf("success message must name the removed active account: %q", out.String())
	}
	if strings.Contains(out.String(), "for gitcode.com\n") {
		t.Fatalf("success message must not over-claim the host: %q", out.String())
	}
	// The active account was removed; the other stays.
	if users := auth.LoginUsers("gitcode.com"); len(users) != 1 || users[0] != "alice" {
		t.Fatalf("users after bare logout = %v, want [alice]", users)
	}
}

func TestLogoutRequiresConfirmation(t *testing.T) {
	t.Setenv("GC_CONFIG_DIR", t.TempDir())
	t.Setenv("GC_TOKEN", "")
	t.Setenv("GITCODE_TOKEN", "")

	cfg := config.New()
	if _, err := cfg.Authentication().Login("gitcode.com", "tester", "stored-token", "https", false); err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	f := cmdutil.TestFactory()
	out := &strings.Builder{}
	f.IOStreams.Out = out

	opts := &LogoutOptions{
		IO:         f.IOStreams,
		HttpClient: f.HttpClient,
		Config: func() (config.Config, error) {
			return config.New(), nil
		},
		Yes: false, // Require confirmation
	}

	err := logoutRun(opts)
	if err == nil {
		t.Fatalf("logoutRun() expected error for non-interactive mode without --yes")
	}
	if !strings.Contains(err.Error(), "confirmation required in non-interactive mode") {
		t.Fatalf("logoutRun() error = %v, expected confirmation required error", err)
	}
}

func TestLogoutNormalizesAndValidatesHostname(t *testing.T) {
	newOpts := func(io *iostreams.IOStreams, hostname string) *LogoutOptions {
		return &LogoutOptions{
			IO: io,
			Config: func() (config.Config, error) {
				return config.New(), nil
			},
			Hostname: hostname,
			Yes:      true,
		}
	}

	t.Run("normalizes explicit hostname", func(t *testing.T) {
		t.Setenv("GC_CONFIG_DIR", t.TempDir())
		t.Setenv("GC_HOST", "")
		t.Setenv("GC_TOKEN", "")
		t.Setenv("GITCODE_TOKEN", "")

		io, _, out, _ := iostreams.Test()
		if err := logoutRun(newOpts(io, "GITCODE.COM")); err != nil {
			t.Fatalf("logoutRun() error = %v, want nil", err)
		}
		if !strings.Contains(out.String(), "Cleared stored authentication for gitcode.com") {
			t.Fatalf("output missing normalized hostname: %q", out.String())
		}
	})

	t.Run("rejects invalid explicit hostname", func(t *testing.T) {
		t.Setenv("GC_CONFIG_DIR", t.TempDir())
		t.Setenv("GC_HOST", "")
		t.Setenv("GC_TOKEN", "")
		t.Setenv("GITCODE_TOKEN", "")

		io, _, out, _ := iostreams.Test()
		err := logoutRun(newOpts(io, "https://gitcode.com"))
		if err == nil {
			t.Fatal("logoutRun() error = nil, want invalid-host error (exit 1)")
		}
		// Invalid hostname exits 1 like the auth family (login/status/
		// token/switch), unified by issue 658.
		if code := cmdutil.ExitCode(err); code != cmdutil.ExitError {
			t.Fatalf("ExitCode() = %d, want %d", code, cmdutil.ExitError)
		}
		if out.String() != "" {
			t.Fatalf("output = %q, want empty", out.String())
		}
	})

	t.Run("rejects invalid default hostname", func(t *testing.T) {
		t.Setenv("GC_CONFIG_DIR", t.TempDir())
		t.Setenv("GC_HOST", "https://invalid.example.com")
		t.Setenv("GC_TOKEN", "")
		t.Setenv("GITCODE_TOKEN", "")

		io, _, out, _ := iostreams.Test()
		err := logoutRun(newOpts(io, ""))
		if err == nil {
			t.Fatal("logoutRun() error = nil, want invalid-host error (exit 1)")
		}
		// Invalid hostname exits 1 like the auth family (login/status/
		// token/switch), unified by issue 658.
		if code := cmdutil.ExitCode(err); code != cmdutil.ExitError {
			t.Fatalf("ExitCode() = %d, want %d", code, cmdutil.ExitError)
		}
		if out.String() != "" {
			t.Fatalf("output = %q, want empty", out.String())
		}
	})
}

// Issue 676: a logout with no resolvable config location must fail
// closed — wrapped error, ExitError(1), the sentinel guidance, and no
// success text on stdout. Pinned at the command layer because a refactor
// of the wrap or the exit-code mapping would otherwise regress silently
// while the package-level contract test stays green (found in review of
// the issue 676 fix).
func TestLogoutUnresolvableConfigDirFailsClosedAtCommandLayer(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("GC_CONFIG_DIR", "")
	t.Setenv("GC_HOST", "")
	t.Setenv("GC_TOKEN", "")
	t.Setenv("GITCODE_TOKEN", "")

	io, _, out, _ := iostreams.Test()
	opts := &LogoutOptions{
		IO: io,
		Config: func() (config.Config, error) {
			return config.New(), nil
		},
		Yes: true,
	}
	err := logoutRun(opts)
	if err == nil {
		t.Fatal("logoutRun() error = nil with an unresolvable config dir")
	}
	if code := cmdutil.ExitCode(err); code != cmdutil.ExitError {
		t.Fatalf("ExitCode() = %d, want %d", code, cmdutil.ExitError)
	}
	if !strings.Contains(err.Error(), "failed to clear stored authentication") {
		t.Fatalf("error = %q, want the command wrap", err.Error())
	}
	if !strings.Contains(err.Error(), "GC_CONFIG_DIR") {
		t.Fatalf("error = %q, want the sentinel guidance", err.Error())
	}
	if strings.Contains(out.String(), "Cleared") {
		t.Fatalf("stdout must not claim success: %q", out.String())
	}
}

// Issue 677 unified contract: in an unresolvable env BOTH logout forms
// report the environment error (exit 1, sentinel guidance) — the named
// form no longer falls into the not-stored precheck (which read the
// empty state and steered the user toward "account not stored" while
// the real credentials sat in an unreachable HOME). This test flipped
// from pinning the exit-3 asymmetry (issue 676 era) to the unified
// exit-1 contract.
func TestLogoutNamedFormUnresolvableEnvIsEnvError(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("GC_CONFIG_DIR", "")
	t.Setenv("GC_HOST", "")
	t.Setenv("GC_TOKEN", "")
	t.Setenv("GITCODE_TOKEN", "")

	io, _, out, _ := iostreams.Test()
	opts := &LogoutOptions{
		IO:       io,
		Username: "alice",
		Config: func() (config.Config, error) {
			return config.New(), nil
		},
		Yes: true,
	}
	err := logoutRun(opts)
	if err == nil {
		t.Fatal("logoutRun() error = nil for the named form in an unresolvable env")
	}
	if code := cmdutil.ExitCode(err); code != cmdutil.ExitError {
		t.Fatalf("ExitCode() = %d, want %d (env error, unified with the bare form)", code, cmdutil.ExitError)
	}
	if !strings.Contains(err.Error(), "failed to clear stored authentication") {
		t.Fatalf("error = %q, want the command wrap", err.Error())
	}
	if !strings.Contains(err.Error(), "GC_CONFIG_DIR") {
		t.Fatalf("error = %q, want the sentinel guidance", err.Error())
	}
	if strings.Contains(out.String(), "Cleared") {
		t.Fatalf("stdout must not claim success: %q", out.String())
	}
}

// Issue 677: the env error precedes the confirmation gate — a broken
// environment must not put the user through (or block on) the ceremony
// before revealing the real problem. Non-interactive without --yes now
// fails with the env error, not "confirmation required".
func TestLogoutUnresolvableEnvPrecheckBeforeConfirm(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	t.Setenv("GC_CONFIG_DIR", "")
	t.Setenv("GC_HOST", "")
	t.Setenv("GC_TOKEN", "")
	t.Setenv("GITCODE_TOKEN", "")

	io, _, out, _ := iostreams.Test()
	opts := &LogoutOptions{
		IO: io,
		Config: func() (config.Config, error) {
			return config.New(), nil
		},
	}
	err := logoutRun(opts)
	if err == nil {
		t.Fatal("logoutRun() error = nil without --yes in an unresolvable env")
	}
	if strings.Contains(err.Error(), "confirmation required") {
		t.Fatalf("error = %q — the env error must precede the confirmation gate", err.Error())
	}
	if !strings.Contains(err.Error(), "GC_CONFIG_DIR") {
		t.Fatalf("error = %q, want the sentinel guidance", err.Error())
	}
	if strings.Contains(out.String(), "Cleared") {
		t.Fatalf("stdout must not claim success: %q", out.String())
	}
}

func TestLogoutDefaultCustomHostIgnoresTokenEnvironmentVariables(t *testing.T) {
	t.Setenv("GC_CONFIG_DIR", t.TempDir())
	t.Setenv("GC_HOST", "enterprise.example.com")
	t.Setenv("GC_TOKEN", "env-token")
	t.Setenv("GITCODE_TOKEN", "")

	io, _, out, errOut := iostreams.Test()
	opts := &LogoutOptions{
		IO: io,
		Config: func() (config.Config, error) {
			return config.New(), nil
		},
		Yes: true,
	}

	if err := logoutRun(opts); err != nil {
		t.Fatalf("logoutRun() error = %v, want nil", err)
	}
	if !strings.Contains(out.String(), "Cleared stored authentication for enterprise.example.com") {
		t.Fatalf("output missing custom host: %q", out.String())
	}
	if strings.Contains(errOut.String(), "Environment token") || strings.Contains(out.String(), "Environment token") {
		t.Fatalf("custom host output contains environment hint; stdout:\n%s\nstderr:\n%s", out.String(), errOut.String())
	}
}

func TestLogoutEnvHintGoesToStderrAndListsOnlySetVars(t *testing.T) {
	clearGC := "unset GC_TOKEN"
	clearGitcode := "unset GITCODE_TOKEN"
	if runtime.GOOS == "windows" {
		clearGC = "Remove-Item Env:GC_TOKEN"
		clearGitcode = "Remove-Item Env:GITCODE_TOKEN"
	}

	tests := []struct {
		name       string
		hostname   string
		set        map[string]string
		wantStdout []string
		wantStderr []string
		notStdout  []string
		notStderr  []string
	}{
		{
			name:       "no token environment variable",
			hostname:   "gitcode.com",
			set:        map[string]string{},
			wantStdout: []string{"Cleared stored authentication for gitcode.com"},
			wantStderr: nil,
			notStdout:  []string{"Environment token", clearGC, clearGitcode},
			notStderr:  []string{"Environment token", clearGC, clearGitcode},
		},
		{
			name:       "GC_TOKEN only",
			hostname:   "gitcode.com",
			set:        map[string]string{"GC_TOKEN": "env-token"},
			wantStdout: []string{"Cleared stored authentication for gitcode.com"},
			wantStderr: []string{
				"Environment token is still active in this terminal",
				"Clear it for the current session",
				clearGC,
				"remove or update that definition as well",
			},
			notStdout: []string{"Environment token", clearGC, clearGitcode},
			notStderr: []string{clearGitcode},
		},
		{
			name:     "both token variables",
			hostname: "gitcode.com",
			set: map[string]string{
				"GC_TOKEN":      "env-token",
				"GITCODE_TOKEN": "backup-token",
			},
			wantStdout: []string{"Cleared stored authentication for gitcode.com"},
			wantStderr: []string{
				"Environment token is still active in this terminal",
				"Clear it for the current session",
				clearGC,
				clearGitcode,
				"remove or update that definition as well",
			},
			notStdout: []string{"Environment token", clearGC, clearGitcode},
			notStderr: nil,
		},
		{
			name:       "custom host ignores token environment variables",
			hostname:   "enterprise.example.com",
			set:        map[string]string{"GC_TOKEN": "env-token"},
			wantStdout: []string{"Cleared stored authentication for enterprise.example.com"},
			wantStderr: nil,
			notStdout:  []string{"Environment token", clearGC, clearGitcode},
			notStderr:  []string{"Environment token", clearGC, clearGitcode},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("GC_CONFIG_DIR", t.TempDir())
			t.Setenv("GC_TOKEN", "")
			t.Setenv("GITCODE_TOKEN", "")
			for name, value := range tt.set {
				t.Setenv(name, value)
			}

			io, _, out, errOut := iostreams.Test()
			opts := &LogoutOptions{
				IO: io,
				Config: func() (config.Config, error) {
					return config.New(), nil
				},
				Hostname: tt.hostname,
				Yes:      true,
			}

			if err := logoutRun(opts); err != nil {
				t.Fatalf("logoutRun() error = %v, want nil", err)
			}
			for _, sub := range tt.wantStdout {
				if !strings.Contains(out.String(), sub) {
					t.Errorf("stdout missing %q; stdout:\n%s", sub, out.String())
				}
			}
			for _, sub := range tt.wantStderr {
				if !strings.Contains(errOut.String(), sub) {
					t.Errorf("stderr missing %q; stderr:\n%s", sub, errOut.String())
				}
			}
			for _, sub := range tt.notStdout {
				if strings.Contains(out.String(), sub) {
					t.Errorf("stdout unexpectedly contains %q; stdout:\n%s", sub, out.String())
				}
			}
			for _, sub := range tt.notStderr {
				if strings.Contains(errOut.String(), sub) {
					t.Errorf("stderr unexpectedly contains %q; stderr:\n%s", sub, errOut.String())
				}
			}
		})
	}
}

func TestLogoutCmdBindsUsernameArg(t *testing.T) {
	// RunE must wire args[0] into opts.Username: a positional username must
	// log out that account, never silently fall back to the active user
	// (issue 658).
	f := cmdutil.TestFactory()
	var gotUser string
	cmd := NewCmdLogout(f, func(opts *LogoutOptions) error {
		gotUser = opts.Username
		return nil
	})
	cmd.SetArgs([]string{"bob"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("Execute() error = %v", err)
	}
	if gotUser != "bob" {
		t.Fatalf("Username = %q, want bob (positional arg must bind)", gotUser)
	}
}

func TestLogoutRunPositionalUsernameLogsOutThatUser(t *testing.T) {
	t.Setenv("GC_CONFIG_DIR", t.TempDir())
	cfg := config.New()
	auth := cfg.Authentication()
	if _, err := auth.Login("gitcode.com", "alice", "tokenA", "https", false); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Login("gitcode.com", "bob", "tokenB", "https", false); err != nil {
		t.Fatal(err)
	}
	io, _, _, _ := iostreams.Test()
	// Log out alice — the NON-active user (bob is active after the two
	// logins): the outcome distinguishes this fix from the old bug, which
	// silently logged out the active account instead.
	err := logoutRun(&LogoutOptions{IO: io, Config: func() (config.Config, error) { return cfg, nil }, Hostname: "gitcode.com", Username: "alice", Yes: true})
	if err != nil {
		t.Fatalf("logoutRun() error = %v", err)
	}
	users := auth.LoginUsers("gitcode.com")
	if len(users) != 1 || users[0] != "bob" {
		t.Fatalf("after logout of alice, users = %v, want [bob]", users)
	}
	active, _ := auth.ActiveUser("gitcode.com")
	if active != "bob" {
		t.Fatalf("active after logout of alice = %q, want bob (unchanged)", active)
	}
}

func TestLogoutCmdConflictingUsernamesExit2(t *testing.T) {
	// A positional username and --username with different values must be
	// a usage error (never a silent flag-wins), naming both values.
	f := cmdutil.TestFactory()
	cmd := NewCmdLogout(f, func(opts *LogoutOptions) error {
		t.Fatal("runF must not run when usernames conflict")
		return nil
	})
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"bob", "-u", "alice"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("Execute() error = nil, want usage error")
	}
	if cmdutil.ExitCode(err) != cmdutil.ExitUsage {
		t.Fatalf("ExitCode() = %d, want %d", cmdutil.ExitCode(err), cmdutil.ExitUsage)
	}
	for _, want := range []string{`"alice"`, `"bob"`} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %q, want both values mentioned", err.Error())
		}
	}
}

func TestLogoutCmdTooManyArgsExit2(t *testing.T) {
	// The guard must be the argument validation, not a downstream
	// confirmation gate: runF fatals if RunE executes at all (the old
	// nil-runF form passed on main via the confirmation error instead).
	f := cmdutil.TestFactory()
	cmd := NewCmdLogout(f, func(opts *LogoutOptions) error {
		t.Fatal("runF must not run when arguments exceed the limit")
		return nil
	})
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"bob", "alice"})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("Execute() error = nil, want cobra arg validation error")
	}
	if cmdutil.ExitCode(err) != cmdutil.ExitUsage {
		t.Fatalf("ExitCode() = %d, want %d (MaximumNArgs)", cmdutil.ExitCode(err), cmdutil.ExitUsage)
	}
}

func TestLogoutCmdEmptyUsernameArgExit2(t *testing.T) {
	// An explicitly empty positional argument (script's unset variable)
	// must be a usage error, never a silent active-account logout —
	// the same bug class issue 658 kills.
	f := cmdutil.TestFactory()
	cmd := NewCmdLogout(f, func(opts *LogoutOptions) error {
		t.Fatal("runF must not run for an empty username argument")
		return nil
	})
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{""})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("Execute() error = nil, want usage error")
	}
	if cmdutil.ExitCode(err) != cmdutil.ExitUsage {
		t.Fatalf("ExitCode() = %d, want %d", cmdutil.ExitCode(err), cmdutil.ExitUsage)
	}
}

func TestLogoutCmdEmptyFlagUsernameExit2(t *testing.T) {
	// An explicitly empty --username is a usage error too, not a silent
	// active-account logout — the docs promise the two forms are
	// equivalent, and the boundary review reproduced the active-account
	// wipe with exactly this spelling (incident evidence for issue 658).
	f := cmdutil.TestFactory()
	cmd := NewCmdLogout(f, func(opts *LogoutOptions) error {
		t.Fatal("runF must not run for an empty --username")
		return nil
	})
	cmd.SilenceErrors = true
	cmd.SilenceUsage = true
	cmd.SetArgs([]string{"-u", ""})
	err := cmd.Execute()
	if err == nil {
		t.Fatal("Execute() error = nil, want usage error")
	}
	if cmdutil.ExitCode(err) != cmdutil.ExitUsage {
		t.Fatalf("ExitCode() = %d, want %d", cmdutil.ExitCode(err), cmdutil.ExitUsage)
	}
}

func TestLogoutRunUnknownUsernameExit3WithAvailableList(t *testing.T) {
	// A typo must read as "not logged out", not as success: align with the
	// switch family pattern (exit 3 + available accounts).
	t.Setenv("GC_CONFIG_DIR", t.TempDir())
	cfg := config.New()
	auth := cfg.Authentication()
	if _, err := auth.Login("gitcode.com", "alice", "tokenA", "https", false); err != nil {
		t.Fatal(err)
	}
	if _, err := auth.Login("gitcode.com", "bob", "tokenB", "https", false); err != nil {
		t.Fatal(err)
	}
	io, _, _, _ := iostreams.Test()
	err := logoutRun(&LogoutOptions{IO: io, Config: func() (config.Config, error) { return cfg, nil }, Hostname: "gitcode.com", Username: "charlie", Yes: true})
	if err == nil {
		t.Fatal("logoutRun() error = nil, want not found")
	}
	if cmdutil.ExitCode(err) != cmdutil.ExitNotFound {
		t.Fatalf("ExitCode() = %d, want %d", cmdutil.ExitCode(err), cmdutil.ExitNotFound)
	}
	for _, want := range []string{"charlie", "available", "alice", "bob"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("error = %q, want %q mentioned", err.Error(), want)
		}
	}
	// Nothing was removed.
	if users := auth.LoginUsers("gitcode.com"); len(users) != 2 {
		t.Fatalf("users = %v, want both intact", users)
	}
}

func TestLogoutRunTargetedEchoesUsername(t *testing.T) {
	// The confirmation prompt and success message echo the target
	// username when one is named (intent alignment, issue 658 review).
	t.Setenv("GC_CONFIG_DIR", t.TempDir())
	cfg := config.New()
	if _, err := cfg.Authentication().Login("gitcode.com", "bob", "tokenB", "https", false); err != nil {
		t.Fatal(err)
	}
	io, _, out, _ := iostreams.Test()
	err := logoutRun(&LogoutOptions{IO: io, Config: func() (config.Config, error) { return cfg, nil }, Hostname: "gitcode.com", Username: "bob", Yes: true})
	if err != nil {
		t.Fatalf("logoutRun() error = %v", err)
	}
	if !strings.Contains(out.String(), "for bob on gitcode.com") {
		t.Fatalf("success message missing username: %q", out.String())
	}
}

// Issue 700: the help example's success line must match what a bare logout
// actually prints with an active account — the message names the removed
// account (issue 678), not just the host. The expected line is derived from
// the real output, so a future message change fails here until the example
// is updated too.
func TestLogoutExampleMatchesActiveAccountOutput(t *testing.T) {
	t.Setenv("GC_CONFIG_DIR", t.TempDir())
	t.Setenv("GC_TOKEN", "")
	t.Setenv("GITCODE_TOKEN", "")
	t.Setenv("GC_HOST", "")

	cfg := config.New()
	if _, err := cfg.Authentication().Login("gitcode.com", "username", "stored-token", "https", false); err != nil {
		t.Fatalf("Login() error = %v", err)
	}

	io, _, out, _ := iostreams.Test()
	opts := &LogoutOptions{
		IO:     io,
		Config: func() (config.Config, error) { return cfg, nil },
		Yes:    true,
	}
	if err := logoutRun(opts); err != nil {
		t.Fatalf("logoutRun() error = %v", err)
	}

	var successLine string
	for _, line := range strings.Split(out.String(), "\n") {
		if strings.HasPrefix(line, "✓ Cleared stored authentication") {
			successLine = line
			break
		}
	}
	if successLine != "✓ Cleared stored authentication for username on gitcode.com" {
		t.Fatalf("success line = %q, want the active-account form (stdout: %q)", successLine, out.String())
	}

	cmd := NewCmdLogout(cmdutil.TestFactory(), nil)
	if !strings.Contains(cmd.Example, successLine) {
		t.Fatalf("help example does not match the actual success output %q:\n%s", successLine, cmd.Example)
	}
}
