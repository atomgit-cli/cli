//go:build windows

package cmdutil

import "golang.org/x/sys/windows"

// selectLegacyConsole reports whether fd is a Windows console that has not
// enabled virtual terminal processing — the legacy conhost. Such a console
// still accepts raw mode, so a successful MakeRaw is no guarantee that the
// cursor escapes render; they are printed literally instead. The caller
// keeps the numbered prompt rather than drawing a garbled list.
//
// A descriptor that is not a console (a redirected stream, for instance)
// is not a legacy console.
func selectLegacyConsole(fd int) bool {
	var mode uint32
	if err := windows.GetConsoleMode(windows.Handle(fd), &mode); err != nil {
		return false
	}
	return mode&windows.ENABLE_VIRTUAL_TERMINAL_PROCESSING == 0
}
