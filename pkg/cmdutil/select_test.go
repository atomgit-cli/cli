package cmdutil

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"

	"gitcode.com/gitcode-cli/cli/pkg/iostreams"
)

func selectFixture() []SelectItem {
	return []SelectItem{
		{Value: "alice", Label: "alice"},
		{Value: "bob", Label: "bob", Note: "current"},
	}
}

func newSelectStreams(input string) (*iostreams.IOStreams, *bytes.Buffer) {
	io, _, _, errOut := iostreams.Test()
	io.In = strings.NewReader(input)
	return io, errOut
}

func TestSelectNumberedAcceptsNumber(t *testing.T) {
	io, _ := newSelectStreams("1\n")
	got, err := Select(SelectOptions{IO: io, Prompt: "Switch account on gitcode.com", Items: selectFixture()})
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	if got != "alice" {
		t.Fatalf("Select() = %q, want alice", got)
	}
}

func TestSelectNumberedAcceptsValueAndLabel(t *testing.T) {
	for _, input := range []string{"bob\n", "  bob  \n"} {
		io, _ := newSelectStreams(input)
		got, err := Select(SelectOptions{IO: io, Prompt: "pick", Items: selectFixture()})
		if err != nil {
			t.Fatalf("Select(%q) error = %v", input, err)
		}
		if got != "bob" {
			t.Fatalf("Select(%q) = %q, want bob", input, got)
		}
	}
}

// A label may differ from its value; typed input matches either.
func TestSelectNumberedAcceptsDistinctLabel(t *testing.T) {
	items := []SelectItem{{Value: "id-1", Label: "First account"}, {Value: "id-2", Label: "Second account"}}
	io, _ := newSelectStreams("Second account\n")
	got, err := Select(SelectOptions{IO: io, Prompt: "pick", Items: items})
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	if got != "id-2" {
		t.Fatalf("Select() = %q, want id-2", got)
	}
}

func TestSelectNumberedInvalidSelectionIsUsageError(t *testing.T) {
	for _, input := range []string{"zzz\n", "0\n", "9\n", "-1\n"} {
		io, _ := newSelectStreams(input)
		_, err := Select(SelectOptions{IO: io, Prompt: "pick", Items: selectFixture()})
		if err == nil {
			t.Fatalf("Select(%q) error = nil, want usage error", input)
		}
		if ExitCode(err) != ExitUsage {
			t.Fatalf("ExitCode(%q) = %d, want %d", input, ExitCode(err), ExitUsage)
		}
		for _, want := range []string{"invalid selection", "alice", "bob"} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("error(%q) = %q, want %q mentioned", input, err.Error(), want)
			}
		}
	}
}

// A closed or empty stdin cannot answer the prompt: callers turn
// ErrSelectUnavailable into their "pass the value explicitly" guidance
// instead of a misleading "invalid selection".
func TestSelectUnavailableOnEmptyInput(t *testing.T) {
	io, _ := newSelectStreams("")
	_, err := Select(SelectOptions{IO: io, Prompt: "pick", Items: selectFixture()})
	if !errors.Is(err, ErrSelectUnavailable) {
		t.Fatalf("Select() error = %v, want ErrSelectUnavailable", err)
	}

	io, _ = newSelectStreams("")
	io.In = nil
	if _, err := Select(SelectOptions{IO: io, Prompt: "pick", Items: selectFixture()}); !errors.Is(err, ErrSelectUnavailable) {
		t.Fatalf("Select(nil In) error = %v, want ErrSelectUnavailable", err)
	}
}

func TestSelectRejectsMissingStreamsAndItems(t *testing.T) {
	if _, err := Select(SelectOptions{Prompt: "pick", Items: selectFixture()}); err == nil {
		t.Fatal("Select(nil IO) error = nil, want usage error")
	} else if ExitCode(err) != ExitUsage {
		t.Fatalf("ExitCode() = %d, want %d", ExitCode(err), ExitUsage)
	}

	io, _ := newSelectStreams("1\n")
	if _, err := Select(SelectOptions{IO: io, Prompt: "pick"}); err == nil {
		t.Fatal("Select(no items) error = nil, want not-found error")
	} else if ExitCode(err) != ExitNotFound {
		t.Fatalf("ExitCode() = %d, want %d", ExitCode(err), ExitNotFound)
	}
}

// The numbered fallback keeps the pre-selector rendering: an ordinal per
// row, the current marker, and the caller's own question wording.
func TestSelectNumberedRendersListAndChoicePrompt(t *testing.T) {
	io, errOut := newSelectStreams("2\n")
	_, err := Select(SelectOptions{
		IO:           io,
		Prompt:       "Switch account on gitcode.com",
		Items:        selectFixture(),
		ChoicePrompt: "Choose an account [1-2]",
	})
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	rendered := errOut.String()
	for _, want := range []string{"Switch account on gitcode.com", "1. alice", "2. bob", "(current)", "Choose an account [1-2]"} {
		if !strings.Contains(rendered, want) {
			t.Fatalf("prompt output missing %q: %q", want, rendered)
		}
	}
}

func TestSelectNumberedDefaultChoicePrompt(t *testing.T) {
	io, errOut := newSelectStreams("1\n")
	if _, err := Select(SelectOptions{IO: io, Prompt: "pick", Items: selectFixture()}); err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	if !strings.Contains(errOut.String(), "Choose [1-2]") {
		t.Fatalf("default question missing: %q", errOut.String())
	}
}

func TestParseSelectKeyTable(t *testing.T) {
	tests := []struct {
		name  string
		input string
		want  selectKey
		digit int
		eaten int
	}{
		{name: "up CSI", input: "\x1b[A", want: selectKeyUp, eaten: 3},
		{name: "down CSI", input: "\x1b[B", want: selectKeyDown, eaten: 3},
		{name: "home CSI", input: "\x1b[H", want: selectKeyHome, eaten: 3},
		{name: "end CSI", input: "\x1b[F", want: selectKeyEnd, eaten: 3},
		{name: "home vt", input: "\x1b[1~", want: selectKeyHome, eaten: 4},
		{name: "home rxvt", input: "\x1b[7~", want: selectKeyHome, eaten: 4},
		{name: "end vt", input: "\x1b[4~", want: selectKeyEnd, eaten: 4},
		{name: "end rxvt", input: "\x1b[8~", want: selectKeyEnd, eaten: 4},
		{name: "up SS3", input: "\x1bOA", want: selectKeyUp, eaten: 3},
		{name: "down SS3", input: "\x1bOB", want: selectKeyDown, eaten: 3},
		{name: "home SS3", input: "\x1bOH", want: selectKeyHome, eaten: 3},
		{name: "end SS3", input: "\x1bOF", want: selectKeyEnd, eaten: 3},
		{name: "carriage return", input: "\r", want: selectKeyEnter, eaten: 1},
		{name: "newline", input: "\n", want: selectKeyEnter, eaten: 1},
		{name: "j moves down", input: "j", want: selectKeyDown, eaten: 1},
		{name: "k moves up", input: "k", want: selectKeyUp, eaten: 1},
		{name: "digit", input: "3", want: selectKeyDigit, digit: 3, eaten: 1},
		{name: "ctrl-c aborts", input: "\x03", want: selectKeyAbort, eaten: 1},
		{name: "ctrl-d aborts", input: "\x04", want: selectKeyAbort, eaten: 1},
		{name: "lone escape aborts", input: "\x1b", want: selectKeyAbort, eaten: 1},
		{name: "unknown CSI", input: "\x1b[Z", want: selectKeyUnknown, eaten: 3},
		{name: "escape plus letter ignored", input: "\x1bx", want: selectKeyUnknown, eaten: 2},
	}
	for _, tc := range tests {
		key, digit, eaten := parseSelectKey([]byte(tc.input))
		if key != tc.want || digit != tc.digit || eaten != tc.eaten {
			t.Fatalf("%s: parseSelectKey(%q) = (%v, %d, %d), want (%v, %d, %d)",
				tc.name, tc.input, key, digit, eaten, tc.want, tc.digit, tc.eaten)
		}
	}
}

// Incomplete sequences ask for more bytes (consumed == 0) so the reader
// keeps the buffered remainder instead of dropping it.
func TestParseSelectKeyIncompleteSequence(t *testing.T) {
	for _, input := range []string{"\x1b[", "\x1b[1", "\x1bO"} {
		if _, _, eaten := parseSelectKey([]byte(input)); eaten != 0 {
			t.Fatalf("parseSelectKey(%q) consumed = %d, want 0", input, eaten)
		}
	}
}

// Escape sequences arrive as one terminal write, so the reader must
// consume exactly the key's bytes and leave the rest buffered.
func TestReadSelectKeyDecodesStream(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("\x1b[B\x1b[B\r\x1b"))
	want := []selectKey{selectKeyDown, selectKeyDown, selectKeyEnter, selectKeyAbort}
	for i, expected := range want {
		key, _, err := readSelectKey(reader)
		if err != nil {
			t.Fatalf("readSelectKey() #%d error = %v", i, err)
		}
		if key != expected {
			t.Fatalf("readSelectKey() #%d = %v, want %v", i, key, expected)
		}
	}
}

func TestReadSelectKeyPropagatesReadError(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader(""))
	if _, _, err := readSelectKey(reader); err == nil {
		t.Fatal("readSelectKey() error = nil, want EOF")
	}
}

func TestClampSelectIndex(t *testing.T) {
	tests := []struct{ index, size, want int }{
		{0, 3, 0},
		{2, 3, 2},
		{5, 3, 2},
		{-1, 3, 0},
		{0, 0, 0},
	}
	for _, tc := range tests {
		if got := clampSelectIndex(tc.index, tc.size); got != tc.want {
			t.Fatalf("clampSelectIndex(%d, %d) = %d, want %d", tc.index, tc.size, got, tc.want)
		}
	}
}

func TestWrapSelectIndex(t *testing.T) {
	tests := []struct{ index, size, want int }{
		{1, 3, 1},
		{-1, 3, 2},
		{3, 3, 0},
		{0, 0, 0},
	}
	for _, tc := range tests {
		if got := wrapSelectIndex(tc.index, tc.size); got != tc.want {
			t.Fatalf("wrapSelectIndex(%d, %d) = %d, want %d", tc.index, tc.size, got, tc.want)
		}
	}
}

func TestTruncateSelectText(t *testing.T) {
	tests := []struct {
		value string
		width int
		want  string
	}{
		{"alice", 10, "alice"},
		{"alice", 5, "alice"},
		{"alice", 4, "ali…"},
		{"alice", 1, "a"},
		{"alice", 0, ""},
		{"账户名字", 2, "账…"},
	}
	for _, tc := range tests {
		if got := truncateSelectText(tc.value, tc.width); got != tc.want {
			t.Fatalf("truncateSelectText(%q, %d) = %q, want %q", tc.value, tc.width, got, tc.want)
		}
	}
}

// A corrupted auth.json must not push escape sequences through the list.
func TestSanitizeSelectTextStripsControlCharacters(t *testing.T) {
	if got := sanitizeSelectText("a\x1b[31mb\x00c"); got != "a[31mbc" {
		t.Fatalf("sanitizeSelectText() = %q, want a[31mbc", got)
	}
}

// Every frame is the same height so the in-place redraw arithmetic stays
// correct: prompt, one row per item, hint.
func TestRenderSelectBlockHasFixedHeight(t *testing.T) {
	io, _, _, _ := iostreams.Test()
	opts := SelectOptions{IO: io, Prompt: "pick", Items: selectFixture()}
	state := &selectState{items: opts.Items, cursor: 1}

	block := renderSelectBlock(opts, state, io.ColorScheme(), 80)
	if lines := strings.Count(block, "\n"); lines != len(opts.Items)+2 {
		t.Fatalf("frame has %d lines, want %d", lines, len(opts.Items)+2)
	}
	if !strings.Contains(block, "> bob") {
		t.Fatalf("selected row marker missing: %q", block)
	}
	if !strings.Contains(block, "up/down move") {
		t.Fatalf("hint line missing: %q", block)
	}
}

func TestRenderSelectRowSignalsCurrentNote(t *testing.T) {
	io, _, _, _ := iostreams.Test()
	colors := io.ColorScheme()
	row := renderSelectRow(SelectItem{Value: "bob", Label: "bob", Note: "current"}, false, colors, 80)
	if !strings.HasPrefix(row, "  bob") || !strings.Contains(row, "(current)") {
		t.Fatalf("unselected row = %q, want a plain row with the note", row)
	}
}

func TestClearSelectBlockErasesEveryLine(t *testing.T) {
	var b bytes.Buffer
	clearSelectBlock(&b, 4)
	got := b.String()
	if count := strings.Count(got, "\x1b[2K"); count != 4 {
		t.Fatalf("erase-line count = %d, want 4: %q", count, got)
	}
	if !strings.Contains(got, "\x1b[3A") {
		t.Fatalf("cursor should return to the first line: %q", got)
	}
}

// The width comes from the terminal when it reports one, so the list is
// truncated to the real console width. A descriptor without a terminal
// (a null device, a pipe, a file) has nothing to report and falls back to
// COLUMNS, then to the default.
func TestSelectWidthFallsBackToColumnsWithoutTerminal(t *testing.T) {
	null, err := os.OpenFile(os.DevNull, os.O_RDONLY, 0)
	if err != nil {
		t.Fatalf("open %s: %v", os.DevNull, err)
	}
	defer null.Close()
	fd := int(null.Fd())

	t.Setenv("COLUMNS", "42")
	if width := selectWidth(fd); width != 42 {
		t.Fatalf("selectWidth(%s) = %d, want 42", os.DevNull, width)
	}
	// Below the usable minimum, or not a number: keep the default.
	for _, raw := range []string{"5", "abc", "", "-3"} {
		t.Setenv("COLUMNS", raw)
		if width := selectWidth(fd); width != selectDefaultWidth {
			t.Fatalf("selectWidth(COLUMNS=%q) = %d, want %d", raw, width, selectDefaultWidth)
		}
	}
}

// An invalid descriptor and an unset COLUMNS still yield a usable width.
func TestSelectWidthDefaultsOnClosedDescriptor(t *testing.T) {
	if width := selectWidth(-1); width != selectDefaultWidth {
		t.Fatalf("selectWidth(-1) = %d, want %d", width, selectDefaultWidth)
	}
}

// The frame is drawn on ErrOut, so its descriptor is the one to measure;
// an in-memory stream (tests) falls back to the input descriptor.
func TestSelectOutputFDPrefersErrOut(t *testing.T) {
	io, _, _, _ := iostreams.Test()
	if got := selectOutputFD(io, 7); got != 7 {
		t.Fatalf("selectOutputFD(buffer) = %d, want fallback 7", got)
	}
	io.ErrOut = os.Stderr
	if got := selectOutputFD(io, 7); got != int(os.Stderr.Fd()) {
		t.Fatalf("selectOutputFD(os.Stderr) = %d, want %d", got, int(os.Stderr.Fd()))
	}
}

// A pipe is never a legacy console: only a real Windows console handle
// without VT processing is. TERM=dumb is honoured on every platform.
func TestSelectDumbTerminalDetection(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe() error = %v", err)
	}
	defer reader.Close()
	defer writer.Close()
	if selectLegacyConsole(int(reader.Fd())) {
		t.Fatal("selectLegacyConsole(pipe) = true, want false")
	}

	io, _, _, _ := iostreams.Test()
	t.Setenv("TERM", "xterm")
	if selectDumbTerminal(io, int(reader.Fd())) {
		t.Fatal("selectDumbTerminal(pipe) = true, want false")
	}
	t.Setenv("TERM", "dumb")
	if !selectDumbTerminal(io, int(reader.Fd())) {
		t.Fatal("selectDumbTerminal(TERM=dumb) = false, want true")
	}
}
