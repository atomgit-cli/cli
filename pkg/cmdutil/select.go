package cmdutil

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"

	"golang.org/x/term"

	"gitcode.com/gitcode-cli/cli/pkg/iostreams"
)

// Sentinel errors returned by Select. Callers map them to their own exit
// codes and messages so the selection helper stays free of command-specific
// wording.
var (
	// ErrSelectAborted reports that the user dismissed the selector with
	// Esc or Ctrl-C. The terminal has already been restored when it is
	// returned.
	ErrSelectAborted = errors.New("selection aborted")

	// ErrSelectUnavailable reports that no interactive input could be
	// read (closed stdin, empty pipe). Callers turn it into the same
	// "pass the value explicitly" usage error they emitted before the
	// selector existed, so scripts keep their exit code.
	ErrSelectUnavailable = errors.New("interactive selection unavailable")
)

// SelectItem is one row of a selection list.
type SelectItem struct {
	// Value is returned when the row is chosen; it is also accepted as
	// typed input in the numbered fallback.
	Value string

	// Label is the displayed text. Untrusted values (stored account
	// names, for example) are sanitized before they reach the terminal.
	Label string

	// Note is an optional trailing hint such as "current".
	Note string
}

// SelectOptions controls one selection prompt.
type SelectOptions struct {
	IO *iostreams.IOStreams

	// Prompt names the choice, e.g. "Switch account on gitcode.com".
	Prompt string

	Items []SelectItem

	// Default is the initially highlighted row. Out-of-range values fall
	// back to the first row.
	Default int

	// ChoicePrompt overrides the numbered fallback question so callers
	// keep their historical wording (default "Choose [1-N]").
	ChoicePrompt string
}

// Layout constants. The selector redraws a fixed number of lines in place;
// every row is truncated so a long label can never wrap and desynchronize
// the cursor arithmetic.
const (
	selectDefaultWidth = 80
	selectMinWidth     = 20
	selectCursorWidth  = 2
	selectHintText     = "up/down move, Enter select, Esc cancel"
	selectMaxReadBytes = 8
)

// selectKey is the decoded meaning of one key press.
type selectKey int

const (
	selectKeyUnknown selectKey = iota
	selectKeyUp
	selectKeyDown
	selectKeyHome
	selectKeyEnd
	selectKeyEnter
	selectKeyAbort
	selectKeyDigit
)

// Select asks the user to pick one item and returns its Value.
//
// On a terminal it draws an in-place list driven by the up/down arrows
// (Home/End, j/k and 1-9 digits also work), confirming with Enter and
// cancelling with Esc or Ctrl-C. Everywhere else — a piped stdin, a
// wrapper without a terminal file descriptor, a terminal whose raw mode
// cannot be enabled, or a terminal that cannot interpret the VT sequences
// the in-place redraw is made of — it degrades to the numbered line prompt
// this repository used before the selector existed (issue 670).
func Select(opts SelectOptions) (string, error) {
	if opts.IO == nil {
		return "", NewUsageError("selection requires an IOStreams instance")
	}
	if len(opts.Items) == 0 {
		return "", NewNotFoundError("nothing to select", nil)
	}

	state := &selectState{items: opts.Items, cursor: clampSelectIndex(opts.Default, len(opts.Items))}

	fd, ok := selectTerminalFD(opts.IO)
	if !ok || selectDumbTerminal(opts.IO, fd) {
		return selectNumbered(opts, state)
	}
	return selectInteractive(opts, state, fd)
}

// selectOutputFD returns the descriptor of the stream the list is drawn
// on, falling back to the input descriptor when that stream is not a file
// (tests, in-memory buffers). The width and the VT capability must be read
// from the terminal that actually renders the frame, not from stdin.
func selectOutputFD(streams *iostreams.IOStreams, fallback int) int {
	if file, ok := streams.ErrOut.(*os.File); ok && file != nil {
		return int(file.Fd())
	}
	return fallback
}

// selectDumbTerminal reports whether the terminal cannot interpret the VT
// escape sequences the in-place redraw relies on: a TERM=dumb session has
// no escape support at all, and a legacy Windows console prints them as
// literal text even though raw mode succeeds. Such terminals keep the
// numbered prompt instead of a garbled list.
func selectDumbTerminal(streams *iostreams.IOStreams, fd int) bool {
	if os.Getenv("TERM") == "dumb" {
		return true
	}
	return selectLegacyConsole(selectOutputFD(streams, fd))
}

// selectState is the mutable cursor of one selection session.
type selectState struct {
	items  []SelectItem
	cursor int
}

// selectTerminalFD reports the stdin descriptor when the stream is a real
// terminal. A bytes/strings reader (tests, wrappers) has no descriptor, so
// such callers take the numbered fallback.
func selectTerminalFD(streams *iostreams.IOStreams) (int, bool) {
	file, ok := streams.In.(*os.File)
	if !ok || file == nil {
		return 0, false
	}
	fd := int(file.Fd())
	if !term.IsTerminal(fd) {
		return 0, false
	}
	return fd, true
}

// selectInteractive drives the arrow-key list until the user confirms or
// aborts. Raw mode is restored on every exit path, including panics.
func selectInteractive(opts SelectOptions, state *selectState, fd int) (string, error) {
	previous, err := term.MakeRaw(fd)
	if err != nil {
		// A terminal that refuses raw mode (TERM=dumb, restricted
		// console) keeps the pre-existing numbered prompt instead of
		// failing the command.
		return selectNumbered(opts, state)
	}
	defer func() {
		_ = term.Restore(fd, previous)
	}()

	out := opts.IO.ErrOut
	colors := opts.IO.ColorScheme()
	width := selectWidth(selectOutputFD(opts.IO, fd))
	lines := selectBlockLines(opts)

	fmt.Fprint(out, renderSelectBlock(opts, state, colors, width))

	reader := bufio.NewReader(opts.IO.In)
	for {
		key, digit, readErr := readSelectKey(reader)
		if readErr != nil {
			clearSelectBlock(out, lines)
			return "", ErrSelectUnavailable
		}

		switch key {
		case selectKeyUp:
			state.cursor = wrapSelectIndex(state.cursor-1, len(state.items))
			redrawSelectBlock(out, opts, state, colors, width, lines)
		case selectKeyDown:
			state.cursor = wrapSelectIndex(state.cursor+1, len(state.items))
			redrawSelectBlock(out, opts, state, colors, width, lines)
		case selectKeyHome:
			state.cursor = 0
			redrawSelectBlock(out, opts, state, colors, width, lines)
		case selectKeyEnd:
			state.cursor = len(state.items) - 1
			redrawSelectBlock(out, opts, state, colors, width, lines)
		case selectKeyDigit:
			if digit >= 1 && digit <= len(state.items) {
				state.cursor = digit - 1
				redrawSelectBlock(out, opts, state, colors, width, lines)
			}
		case selectKeyEnter:
			clearSelectBlock(out, lines)
			item := state.items[state.cursor]
			fmt.Fprintf(out, "%s %s: %s\n", colors.Green("?"), sanitizeSelectText(opts.Prompt), colors.Bold(sanitizeSelectText(item.Label)))
			return item.Value, nil
		case selectKeyAbort:
			clearSelectBlock(out, lines)
			return "", ErrSelectAborted
		}
	}
}

// selectNumbered is the pre-selector input shape: a printed list plus one
// line of input that accepts a number or the exact value/label.
func selectNumbered(opts SelectOptions, state *selectState) (string, error) {
	out := opts.IO.ErrOut
	colors := opts.IO.ColorScheme()

	fmt.Fprintf(out, "? %s:\n", sanitizeSelectText(opts.Prompt))
	for i, item := range state.items {
		fmt.Fprintf(out, "  %d. %s%s\n", i+1, sanitizeSelectText(item.Label), renderSelectNote(item, colors))
	}
	question := opts.ChoicePrompt
	if question == "" {
		question = fmt.Sprintf("Choose [1-%d]", len(state.items))
	}
	fmt.Fprintf(out, "%s: ", sanitizeSelectText(question))

	if opts.IO.In == nil {
		return "", ErrSelectUnavailable
	}
	line, err := bufio.NewReader(opts.IO.In).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", NewCLIError(ExitUsage, "failed to read selection", err)
	}
	choice := strings.TrimSpace(line)
	if err != nil && choice == "" {
		// A closed or empty stdin cannot answer the prompt; the caller
		// reports the "pass the value explicitly" usage error it has
		// always returned in that situation.
		return "", ErrSelectUnavailable
	}

	if n, convErr := strconv.Atoi(choice); convErr == nil && n >= 1 && n <= len(state.items) {
		return state.items[n-1].Value, nil
	}
	for _, item := range state.items {
		if item.Value == choice || item.Label == choice {
			return item.Value, nil
		}
	}
	return "", NewUsageError(fmt.Sprintf("invalid selection %q; choose 1-%d or one of: %s", choice, len(state.items), strings.Join(selectValues(state.items), ", ")))
}

// renderSelectBlock renders the whole arrow-key frame. It always emits
// exactly selectBlockLines lines so the redraw can move the cursor back by
// a fixed offset.
func renderSelectBlock(opts SelectOptions, state *selectState, colors *iostreams.ColorScheme, width int) string {
	var b strings.Builder
	b.WriteString(colors.Bold(truncateSelectText("? "+sanitizeSelectText(opts.Prompt), width)))
	b.WriteString("\n")
	for i, item := range state.items {
		b.WriteString(renderSelectRow(item, i == state.cursor, colors, width))
		b.WriteString("\n")
	}
	b.WriteString(colors.Gray(truncateSelectText(selectHintText, width)))
	b.WriteString("\n")
	return b.String()
}

// renderSelectRow renders one list row. Truncation happens on the plain
// text before any escape sequence is applied so the width math stays
// correct.
func renderSelectRow(item SelectItem, selected bool, colors *iostreams.ColorScheme, width int) string {
	plain := selectCursorWidth + len([]rune(item.Label))
	if item.Note != "" {
		plain += 3 + len([]rune(item.Note))
	}
	limit := width
	if plain < limit {
		limit = plain
	}
	label := truncateSelectText(sanitizeSelectText(item.Label), limit-selectCursorWidth)
	if selected {
		row := colors.Green("> ") + colors.Bold(label)
		if item.Note != "" {
			row += " " + colors.Gray("("+sanitizeSelectText(item.Note)+")")
		}
		return row
	}
	row := "  " + label
	if item.Note != "" {
		row += " " + colors.Gray("("+sanitizeSelectText(item.Note)+")")
	}
	return row
}

// renderSelectNote renders the trailing hint of a numbered row.
func renderSelectNote(item SelectItem, colors *iostreams.ColorScheme) string {
	if item.Note == "" {
		return ""
	}
	return " " + colors.Gray("("+sanitizeSelectText(item.Note)+")")
}

// redrawSelectBlock moves the cursor back over the previous frame and
// draws the new one in place.
func redrawSelectBlock(out io.Writer, opts SelectOptions, state *selectState, colors *iostreams.ColorScheme, width, lines int) {
	fmt.Fprintf(out, "\x1b[%dA", lines)
	fmt.Fprint(out, renderSelectBlock(opts, state, colors, width))
}

// clearSelectBlock erases the drawn frame, leaving the cursor at its top
// line.
func clearSelectBlock(out io.Writer, lines int) {
	for i := 0; i < lines; i++ {
		fmt.Fprint(out, "\x1b[2K")
		if i < lines-1 {
			fmt.Fprint(out, "\x1b[1B")
		}
	}
	if lines > 1 {
		fmt.Fprintf(out, "\x1b[%dA", lines-1)
	}
}

// selectBlockLines counts the lines renderSelectBlock emits: prompt, one
// row per item, and the hint.
func selectBlockLines(opts SelectOptions) int {
	return len(opts.Items) + 2
}

// readSelectKey decodes the next key press. Escape sequences arrive in one
// terminal write, so only the bytes already buffered after the leading ESC
// are considered; a bare ESC therefore reads as a cancel.
func readSelectKey(reader *bufio.Reader) (selectKey, int, error) {
	first, err := reader.ReadByte()
	if err != nil {
		return selectKeyAbort, 0, err
	}
	if first != 0x1b {
		key, digit, _ := parseSelectKey([]byte{first})
		return key, digit, nil
	}

	sequence := []byte{first}
	for reader.Buffered() > 0 && len(sequence) < selectMaxReadBytes {
		next, err := reader.ReadByte()
		if err != nil {
			break
		}
		sequence = append(sequence, next)
		if key, digit, consumed := parseSelectKey(sequence); consumed == len(sequence) && key != selectKeyUnknown {
			return key, digit, nil
		}
	}
	key, digit, _ := parseSelectKey(sequence)
	return key, digit, nil
}

// parseSelectKey maps raw bytes to a key. consumed reports how many bytes
// were part of the key; zero means "need more bytes" (incomplete escape
// sequence).
func parseSelectKey(input []byte) (key selectKey, digit int, consumed int) {
	if len(input) == 0 {
		return selectKeyUnknown, 0, 0
	}
	switch b := input[0]; {
	case b == 0x03 || b == 0x04: // Ctrl-C, Ctrl-D
		return selectKeyAbort, 0, 1
	case b == '\r' || b == '\n':
		return selectKeyEnter, 0, 1
	case b == 'j' || b == 'J':
		return selectKeyDown, 0, 1
	case b == 'k' || b == 'K':
		return selectKeyUp, 0, 1
	case b >= '1' && b <= '9':
		return selectKeyDigit, int(b - '0'), 1
	case b == 0x1b:
		return parseSelectEscape(input)
	}
	return selectKeyUnknown, 0, 1
}

// parseSelectEscape decodes the CSI/SS3 cursor sequences emitted by the
// common terminals (xterm, Windows Terminal, vt100 compatibles).
func parseSelectEscape(input []byte) (selectKey, int, int) {
	if len(input) == 1 {
		// A lone ESC: the reader decides whether more bytes follow.
		return selectKeyAbort, 0, 1
	}
	switch input[1] {
	case '[':
		i := 2
		for i < len(input) && (input[i] < 0x40 || input[i] > 0x7e) {
			i++
		}
		if i >= len(input) {
			return selectKeyUnknown, 0, 0
		}
		switch input[i] {
		case 'A':
			return selectKeyUp, 0, i + 1
		case 'B':
			return selectKeyDown, 0, i + 1
		case 'H':
			return selectKeyHome, 0, i + 1
		case 'F':
			return selectKeyEnd, 0, i + 1
		case '~':
			switch string(input[2:i]) {
			case "1", "7":
				return selectKeyHome, 0, i + 1
			case "4", "8":
				return selectKeyEnd, 0, i + 1
			}
		}
		return selectKeyUnknown, 0, i + 1
	case 'O':
		if len(input) < 3 {
			return selectKeyUnknown, 0, 0
		}
		switch input[2] {
		case 'A':
			return selectKeyUp, 0, 3
		case 'B':
			return selectKeyDown, 0, 3
		case 'H':
			return selectKeyHome, 0, 3
		case 'F':
			return selectKeyEnd, 0, 3
		}
		return selectKeyUnknown, 0, 3
	}
	// ESC followed by an unrelated byte: consume both and ignore.
	return selectKeyUnknown, 0, 2
}

// clampSelectIndex bounds a default index to the item count.
func clampSelectIndex(index, size int) int {
	if size <= 0 || index < 0 {
		return 0
	}
	if index >= size {
		return size - 1
	}
	return index
}

// wrapSelectIndex keeps the cursor inside the list, wrapping at the ends
// the way gh's selectors and readline menus do.
func wrapSelectIndex(index, size int) int {
	if size <= 0 {
		return 0
	}
	if index < 0 {
		return size - 1
	}
	if index >= size {
		return 0
	}
	return index
}

// selectWidth returns the truncation width for the list. It prefers the
// real terminal size reported for fd — the descriptor the frame is drawn
// on — so a console narrower than the default never wraps a truncated row
// onto a second physical line, which would desynchronize the fixed-line
// cursor arithmetic of redrawSelectBlock and clearSelectBlock. When fd is
// not a terminal (a pipe, a file, a closed descriptor) it honours COLUMNS,
// then falls back to the default.
func selectWidth(fd int) int {
	if fd >= 0 {
		if width, _, err := term.GetSize(fd); err == nil && width >= selectMinWidth {
			return width
		}
	}
	if raw := os.Getenv("COLUMNS"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n >= selectMinWidth {
			return n
		}
	}
	return selectDefaultWidth
}

// sanitizeSelectText strips control characters so a corrupted config
// cannot inject escape sequences into the listing.
func sanitizeSelectText(value string) string {
	return SanitizeTerminalText(value)
}

// truncateSelectText shortens text to width runes, marking the cut with an
// ellipsis. Rune-based truncation keeps the cursor arithmetic stable for
// wide characters, which occupy one column in this approximation.
func truncateSelectText(value string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= width {
		return value
	}
	if width == 1 {
		return string(runes[:1])
	}
	return string(runes[:width-1]) + "…"
}

// selectValues lists the selectable values for error hints.
func selectValues(items []SelectItem) []string {
	values := make([]string, 0, len(items))
	for _, item := range items {
		values = append(values, item.Value)
	}
	return values
}
