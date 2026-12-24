// Package logging provides colored console output and debug logging utilities
package logging

import (
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/fatih/color"
	"github.com/mattn/go-isatty"

	"github.com/MustardSeedNetworks/roots/pkg/redact"
)

var (
	// Color functions.
	errorColor    = color.New(color.FgRed, color.Bold)
	warningColor  = color.New(color.FgYellow)
	successColor  = color.New(color.FgGreen)
	infoColor     = color.New(color.FgBlue)
	protocolColor = color.New(color.FgCyan, color.Bold)
	deviceColor   = color.New(color.FgMagenta)
	debugColor    = color.New(color.FgWhite, color.Faint)

	// Control flags - protected by colorsMu.
	colorsEnabled           = true
	output        io.Writer = os.Stdout
	errOutput     io.Writer = os.Stderr
	colorsMu      sync.Mutex
)

// colored reports whether a line for w gets color codes: only on a terminal, so
// that a log file or the journal has none. Callers hold colorsMu.
func colored(w io.Writer) bool {
	f, ok := w.(*os.File)

	return colorsEnabled && ok && (isatty.IsTerminal(f.Fd()) || isatty.IsCygwinTerminal(f.Fd()))
}

// stringColored is colored for the functions that return a string, which goes to
// the output writer.
func stringColored() bool {
	colorsMu.Lock()
	defer colorsMu.Unlock()

	return colored(output)
}

// InitColors allows color codes, or not, for output that goes to a terminal.
func InitColors(enabled bool) {
	colorsMu.Lock()
	defer colorsMu.Unlock()

	colorsEnabled = enabled

	// Respect NO_COLOR environment variable (https://no-color.org/)
	if os.Getenv("NO_COLOR") != "" {
		colorsEnabled = false
	}

	setColorEnabled(colorsEnabled)
}

// SetOutput sets the output writer for log messages.
// Passing nil resets output to [os.Stdout].
func SetOutput(w io.Writer) {
	colorsMu.Lock()
	defer colorsMu.Unlock()

	if w == nil {
		output = os.Stdout
	} else {
		output = w
	}
}

// SetErrorOutput sets the writer for errors and warnings, which stay apart
// from [SetOutput]'s so a script piping niac's output still sees failures on
// stderr. Passing nil resets it to [os.Stderr].
func SetErrorOutput(w io.Writer) {
	colorsMu.Lock()
	defer colorsMu.Unlock()

	if w == nil {
		errOutput = os.Stderr
	} else {
		errOutput = w
	}
}

func setColorEnabled(enabled bool) {
	if enabled {
		errorColor.EnableColor()
		warningColor.EnableColor()
		successColor.EnableColor()
		infoColor.EnableColor()
		protocolColor.EnableColor()
		deviceColor.EnableColor()
		debugColor.EnableColor()
		return
	}

	errorColor.DisableColor()
	warningColor.DisableColor()
	successColor.DisableColor()
	infoColor.DisableColor()
	protocolColor.DisableColor()
	deviceColor.DisableColor()
	debugColor.DisableColor()
}

// AreColorsEnabled returns whether colors are currently enabled.
func AreColorsEnabled() bool {
	colorsMu.Lock()
	defer colorsMu.Unlock()

	return colorsEnabled
}

// stripControlChars removes CR, LF, and ESC from log format arguments to prevent log injection.
func stripControlChars(args []any) []any {
	cleaned := make([]any, len(args))
	for i, arg := range args {
		if s, ok := arg.(string); ok {
			cleaned[i] = strings.NewReplacer("\r", "", "\n", "", "\x1b", "").Replace(s)
		} else {
			cleaned[i] = arg
		}
	}
	return cleaned
}

// writeLine writes one already-formatted line to the package's output writer,
// uncoloured and redacted. Callers that want a colour or a prefix use the
// level helpers.
func writeLine(line string) {
	colorsMu.Lock()
	defer colorsMu.Unlock()

	_, _ = fmt.Fprintln(output, redact.String(line))
}

// emit writes one message: control characters an argument could use to
// forge a line are stripped, then credentials are removed with scrub before
// the prefix and colour go on, so a secret in a device config, an error or a
// recovered panic never reaches the console or the daemon's log file.
// colorAll colours the whole line; otherwise only the prefix is coloured.
// toErr sends the line to the error writer instead of the output writer.
func emit(c *color.Color, colorAll, toErr bool, prefix string, scrub func(string) string, format string, args []any) {
	colorsMu.Lock()
	defer colorsMu.Unlock()

	w := output
	if toErr {
		w = errOutput
	}
	text := scrub(fmt.Sprintf(format, stripControlChars(args)...))
	switch {
	case !colored(w):
		_, _ = fmt.Fprintln(w, prefix+text)
	case colorAll:
		_, _ = fmt.Fprintln(w, c.Sprint(prefix+text))
	default:
		_, _ = fmt.Fprintln(w, c.Sprint(prefix)+text)
	}
}

// Errorf prints an error message in red on the error writer. Error text can name a credential in
// prose ("community public refused"), so it is scrubbed as a cause.
func Errorf(format string, args ...any) {
	emit(errorColor, true, true, "ERROR: ", redact.Cause, format, args)
}

// Warningf prints a warning message in yellow on the error writer, scrubbed
// like [Errorf].
func Warningf(format string, args ...any) {
	emit(warningColor, true, true, "WARN: ", redact.Cause, format, args)
}

// Successf prints a success message in green.
func Successf(format string, args ...any) {
	emit(successColor, true, false, "✓ ", redact.String, format, args)
}

// Infof prints an info message in blue.
func Infof(format string, args ...any) {
	emit(infoColor, true, false, "", redact.String, format, args)
}

// Debugf prints a debug message in faint white.
func Debugf(format string, args ...any) {
	emit(debugColor, true, false, "", redact.String, format, args)
}

// Protocolf prints a protocol-specific message with the protocol name in cyan.
func Protocolf(protocol string, format string, args ...any) {
	emit(protocolColor, false, false, "["+protocol+"] ", redact.String, format, args)
}

// Devicef prints a device-specific message with the device name in magenta.
func Devicef(device string, format string, args ...any) {
	emit(deviceColor, false, false, "["+device+"] ", redact.String, format, args)
}

// ProtocolDebugf prints a debug message for a specific protocol.
func ProtocolDebugf(protocol string, debugLevel int, minLevel int, format string, args ...any) {
	if debugLevel >= minLevel {
		Protocolf(protocol, format, args...)
	}
}

// DeviceDebugf prints a debug message for a specific device.
func DeviceDebugf(device string, debugLevel int, minLevel int, format string, args ...any) {
	if debugLevel >= minLevel {
		Devicef(device, format, args...)
	}
}

// Sprintf returns a colored string without printing (useful for building messages).
func Sprintf(colorType string, format string, args ...any) string {
	var c *color.Color

	switch colorType {
	case "error":
		c = errorColor
	case "warning":
		c = warningColor
	case "success":
		c = successColor
	case "info":
		c = infoColor
	case "protocol":
		c = protocolColor
	case "device":
		c = deviceColor
	case "debug":
		c = debugColor
	default:
		return fmt.Sprintf(format, args...)
	}

	if stringColored() {
		return c.Sprintf(format, args...)
	}

	return fmt.Sprintf(format, args...)
}

// ErrorString returns a colored error string.
func ErrorString(s string) string {
	if stringColored() {
		return errorColor.Sprint(s)
	}

	return s
}

// WarningString returns a colored warning string.
func WarningString(s string) string {
	if stringColored() {
		return warningColor.Sprint(s)
	}

	return s
}

// SuccessString returns a colored success string.
func SuccessString(s string) string {
	if stringColored() {
		return successColor.Sprint(s)
	}

	return s
}

// InfoString returns a colored info string.
func InfoString(s string) string {
	if stringColored() {
		return infoColor.Sprint(s)
	}

	return s
}

// ProtocolString returns a colored protocol string.
func ProtocolString(s string) string {
	if stringColored() {
		return protocolColor.Sprint(s)
	}

	return s
}

// DeviceString returns a colored device string.
func DeviceString(s string) string {
	if stringColored() {
		return deviceColor.Sprint(s)
	}

	return s
}
