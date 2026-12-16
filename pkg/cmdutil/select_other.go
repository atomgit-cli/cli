//go:build !windows

package cmdutil

// selectLegacyConsole is a no-op outside Windows: consoles elsewhere
// interpret VT sequences natively, and the TERM=dumb case is handled by
// selectDumbTerminal before this check runs.
func selectLegacyConsole(fd int) bool {
	return false
}
