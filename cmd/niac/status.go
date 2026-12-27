package main

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/update"
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
)

type statusOptions struct {
	jsonOutput bool
	api        string
	caCert     string
}

func addStatusCommand(root *cobra.Command, _ *serviceOptions) {
	options := new(statusOptions)

	statusCmd := &cobra.Command{
		Use:   "status",
		Short: "Query the status of a running NIAC simulation",
		Long: `Query the status of a running NIAC simulation.

This command connects to a running NIAC simulation and retrieves
current status information including:
  - Simulation state (running/stopped)
  - Scenarios that can no longer do everything, and why
  - Network interface in use
  - Configuration file path
  - Device count
  - Uptime
  - Packet statistics (RX/TX)
  - Active error injections

Exit codes:
  0 - A simulation is running
  1 - No simulation is running, or no daemon answers
  2 - The daemon could not be asked (certificate, credential or server error),
      so whether one is running is not known`,
		Example: `  # Check simulation status
  niac status

  # Output status as JSON
  niac status --json

  # Use in scripts
  niac status > /dev/null 2>&1
  case $? in
    0) echo "a simulation is running, or starting after a restart" ;;
    1) echo "nothing is running" ;;
    *) echo "could not tell" ;;
  esac`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runStatus(cmd.Context(), options)
		},
	}

	statusCmd.Flags().BoolVar(&options.jsonOutput, "json", false, "Output status as JSON")
	statusCmd.Flags().StringVar(&options.api, "api", "",
		"Daemon API address (default: NIAC_API_URL, or the daemon on this host)")
	statusCmd.Flags().StringVar(&options.caCert, "cacert", "",
		"Daemon certificate to trust (default: the local daemon's own, when visible)")

	root.AddCommand(statusCmd)
}

// Status exit codes.
const (
	exitCodeNotRunning = 1
	exitCodeSuccess    = 0
)

// statusResult holds the result of a status check operation.
type statusResult struct {
	status   *cliclient.Runtime
	sessions []cliclient.Session
	starting string // which saved scenarios are still starting, or empty
	exitCode int
	err      error
	noDaemon bool // none on this host gave an answer
}

func runStatus(ctx context.Context, options *statusOptions) error {
	result := checkStatus(ctx, options)

	outputResult(result, options.jsonOutput)

	switch {
	case result.exitCode == exitCodeSuccess:
		return nil
	case result.exitCode == exitCodeNotRunning || options.jsonOutput:
		return withExitCode(result.exitCode, errReported)
	default:
		// Whether anything runs is not known, so the error is the whole answer.
		return withExitCode(result.exitCode, result.err)
	}
}

// checkStatus asks the daemon what it is running.
//
// It used to open a unix socket whose server was removed in #1012, so this
// command reported NOT RUNNING no matter how many simulations were up.
func checkStatus(ctx context.Context, options *statusOptions) statusResult {
	thisHost := cmp.Or(options.api, os.Getenv("NIAC_API_URL")) == ""
	client, err := newCLIClient(options.api, options.caCert)
	if err != nil {
		return statusResult{exitCode: exitCodeError, err: err, noDaemon: thisHost}
	}
	runtime, err := client.Runtime(ctx)
	if err != nil {
		if errors.Is(err, cliclient.ErrDaemonUnreachable) {
			if thisHost {
				err = orPuttingBack(err)
			}
			return statusResult{exitCode: exitCodeNotRunning, err: err, noDaemon: thisHost}
		}

		return statusResult{exitCode: exitCodeError, err: err}
	}
	simulations, err := client.Simulations(ctx)
	if err != nil {
		return statusResult{exitCode: exitCodeError, err: err}
	}
	starting := simulations.Starting()
	if !runtime.Running && starting == "" {
		return statusResult{
			exitCode: exitCodeNotRunning,
			err:      errors.New("the daemon is up but no simulation is running"),
		}
	}

	return statusResult{
		status: runtime, sessions: simulations.Sessions, starting: starting, exitCode: exitCodeSuccess,
	}
}

// orPuttingBack is why no daemon answers on this host: an update or a rollback waits to be
// finished or is putting an earlier release back, which keeps the service down. Otherwise
// it is reason, also when this account may not read the outcome.
func orPuttingBack(reason error) error {
	last, _, err := update.LoadStatus(adminDataDir())
	if err != nil {
		return reason
	}
	if why, waits := last.Waiting(); waits {
		return errors.New(why)
	}
	version, back := last.PuttingBack()
	if !back {
		return reason
	}
	return fmt.Errorf("NIAC %s is being put back. The service is down meanwhile, for minutes if there is much data. "+
		"If that was cut short, %s finishes it", version, cliclient.AdminCommand(runtime.GOOS, "update"))
}

// outputResult formats and outputs the status result.
func outputResult(result statusResult, jsonOutput bool) {
	if result.err != nil {
		outputError(result.err, result.exitCode, jsonOutput)
		if result.noDaemon && !jsonOutput {
			// What stops the service can also keep the daemon from being looked for.
			fmt.Fprint(os.Stdout, whyNotRunning(result.exitCode == exitCodeNotRunning))
		}
		return
	}

	outputSuccess(result, jsonOutput)
}

// outputError reports why there is no status. In text, an error that leaves the
// status unknown is left to the command's own error.
func outputError(err error, exitCode int, jsonOutput bool) {
	known := exitCode == exitCodeNotRunning
	if jsonOutput {
		status := map[string]any{"running": nil, "error": err.Error()}
		if known {
			status["running"] = false
		}
		outputStatusJSON(status)
		return
	}

	if known {
		fmt.Fprintln(os.Stdout, "Status: NOT RUNNING")
		fmt.Fprintf(os.Stdout, "%v\n", err)
	}
}

// outputSuccess outputs successful status in the appropriate format.
func outputSuccess(result statusResult, jsonOutput bool) {
	degraded := degradedSessions(result.sessions)
	if jsonOutput {
		fields := buildStatusMap(result.status)
		if result.starting != "" {
			fields["starting"] = true
		}
		if len(degraded) > 0 {
			fields["degraded"] = degraded
		}
		outputStatusJSON(fields)
		return
	}

	if result.status.Running {
		printHumanStatus(result.status)
	} else {
		fmt.Fprintln(os.Stdout, "Status: STARTING")
	}
	if result.starting != "" {
		fmt.Fprintln(os.Stdout, result.starting)
	}
	for _, session := range slices.Sorted(maps.Keys(degraded)) {
		fmt.Fprintf(os.Stdout, "Degraded: %s: %s\n", session, degraded[session])
	}
}

// degradedSessions maps the scenarios that can no longer do everything to the
// reason.
func degradedSessions(sessions []cliclient.Session) map[string]string {
	degraded := make(map[string]string)
	for _, session := range sessions {
		if session.DegradedReason != "" {
			degraded[session.SessionID] = session.DegradedReason
		}
	}
	return degraded
}

// buildStatusMap creates a map representation of status data for JSON output.
func buildStatusMap(status *cliclient.Runtime) map[string]any {
	return map[string]any{
		"running":          status.Running,
		"interface":        status.Interface,
		"config":           status.ConfigName,
		"devices":          status.DeviceCount,
		"uptime_seconds":   status.Uptime,
		"uptime_formatted": formatDurationFromSeconds(status.Uptime),
		"packets_rx":       status.PacketsRX,
		"packets_tx":       status.PacketsTX,
		"version":          status.Version,
	}
}

// printHumanStatus prints the status in human-readable format.
func printHumanStatus(status *cliclient.Runtime) {
	statusStr := "STOPPED"
	if status.Running {
		statusStr = "RUNNING"
	}

	fmt.Fprintf(os.Stdout, "Status: %s\n", statusStr)
	fmt.Fprintf(os.Stdout, "Interface: %s\n", status.Interface)
	fmt.Fprintf(os.Stdout, "Config: %s\n", status.ConfigName)
	fmt.Fprintf(os.Stdout, "Devices: %d\n", status.DeviceCount)
	fmt.Fprintf(os.Stdout, "Uptime: %s\n", formatDurationFromSeconds(status.Uptime))
	fmt.Fprintf(os.Stdout, "Packets RX: %s\n", formatStatusNumber(status.PacketsRX))
	fmt.Fprintf(os.Stdout, "Packets TX: %s\n", formatStatusNumber(status.PacketsTX))
	fmt.Fprintf(os.Stdout, "Version: %s\n", status.Version)
}

// formatDurationFromSeconds formats a duration in seconds as "2h 15m 43s".
func formatDurationFromSeconds(seconds float64) string {
	d := time.Duration(seconds * float64(time.Second))
	return formatDurationHMS(d)
}

// formatDurationHMS formats a [time.Duration] as "2h 15m 43s".
func formatDurationHMS(d time.Duration) string {
	h := int(d.Hours())
	m := int(d.Minutes()) % secondsPerMinute
	s := int(d.Seconds()) % secondsPerMinute

	if h > 0 {
		return fmt.Sprintf("%dh %dm %ds", h, m, s)
	}
	if m > 0 {
		return fmt.Sprintf("%dm %ds", m, s)
	}
	return fmt.Sprintf("%ds", s)
}

// formatStatusNumber formats a number with thousand separators (e.g., 125432 -> "125,432").
func formatStatusNumber(n uint64) string {
	if n < millisecondsThreshold {
		return strconv.FormatUint(n, 10)
	}

	// Convert to string and add separators
	str := strconv.FormatUint(n, 10)
	length := len(str)

	var resultSb262 strings.Builder
	for i, char := range str {
		if i > 0 && (length-i)%3 == 0 {
			resultSb262.WriteString(",")
		}
		resultSb262.WriteRune(char)
	}

	return resultSb262.String()
}

// outputStatusJSON outputs data as formatted JSON.
func outputStatusJSON(data any) {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	_ = encoder.Encode(data)
}
