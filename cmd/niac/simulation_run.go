package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
	"github.com/MustardSeedNetworks/niac-go/internal/fabric"
)

var errUnsafePreflight = errors.New("scenario preflight is unsafe")

func simulationClient(options *simulationCLIOptions) (*cliclient.Client, error) {
	return newCLIClient(options.api, options.caCert)
}

func simulationRequest(options *simulationCLIOptions, radios []cliclient.RadioBinding) cliclient.SimulationRequest {
	return cliclient.SimulationRequest{
		Radios:    radios,
		SessionID: options.session, Interface: options.iface, ConfigPath: options.config,
		ScenarioName: options.scenario, Attachment: options.attachment,
		AttachmentMode: fabric.AttachmentMode(options.mode), AccessVLAN: options.accessVLAN,
	}
}

func runSimulationPreflight(ctx context.Context, options *simulationCLIOptions) error {
	radios, err := parseRadios(options.radios)
	if err != nil {
		return err
	}
	client, err := simulationClient(options)
	if err != nil {
		return err
	}
	policies, err := client.AttachmentPolicies(ctx)
	if err != nil {
		return err
	}
	if err = defaultInterface(options, policies); err != nil {
		return err
	}
	report, err := client.PreflightSimulation(ctx, simulationRequest(options, radios))
	if err != nil {
		return err
	}
	if options.mode == "" && reportsUnsetMode(report) {
		_, _ = fmt.Fprintln(os.Stderr, unsetModeHint)
	}
	if len(report.Warnings) > 0 {
		_, _ = fmt.Fprintln(os.Stderr, "Warning:"+describeDiagnostics(report.Warnings))
	}
	return writePreflightReport(os.Stdout, report)
}

// parseRadios reads the --radio values. The host interface follows the last
// equals sign and the radio the last slash before it, since a device or a
// radio name may contain either.
func parseRadios(values []string) ([]cliclient.RadioBinding, error) {
	radios := make([]cliclient.RadioBinding, 0, len(values))
	for _, value := range values {
		equals := strings.LastIndex(value, "=")
		slash := strings.LastIndex(value[:max(equals, 0)], "/")
		if slash < 1 || slash+1 == equals || equals+1 == len(value) {
			return nil, withExitCode(
				exitUsage,
				fmt.Errorf(
					"--radio %q: expected DEVICE/RADIO=HOST-INTERFACE, such as clinic-ap-01/Dot11Radio0=wlan1",
					value,
				),
			)
		}
		radios = append(radios, cliclient.RadioBinding{
			Device: value[:slash], Interface: value[slash+1 : equals], HostInterface: value[equals+1:],
		})
	}
	return radios, nil
}

// unsetModeHint names the flags behind the daemon's surface-neutral
// "attachment mode is required" diagnostic.
const unsetModeHint = "The daemon's policy for this interface approves no single binding, so name one: " +
	"--attachment-mode direct|access|trunk, plus --access-vlan for access or trunk."

func reportsUnsetMode(report *fabric.Report) bool {
	for _, diagnostic := range report.Diagnostics {
		if diagnostic.Code == fabric.CodeInvalidAttachmentMode {
			return true
		}
	}
	return false
}

func runSimulationStart(ctx context.Context, options *simulationCLIOptions) error {
	radios, err := parseRadios(options.radios)
	if err != nil {
		return err
	}
	client, err := simulationClient(options)
	if err != nil {
		return err
	}
	ask := terminalPrompt(os.Stdin, os.Stderr)
	if err = approveInterfaceForStart(ctx, client, options, ask); err != nil {
		return err
	}
	for _, radio := range radios {
		host := &simulationCLIOptions{
			iface: radio.HostInterface, mode: string(fabric.ModeDirect), approveInterface: options.approveInterface,
		}
		if err = approveInterfaceForStart(ctx, client, host, ask); err != nil {
			return err
		}
	}
	status, err := client.StartSimulation(ctx, simulationRequest(options, radios))
	if err != nil {
		return err
	}
	if len(status.Warnings) > 0 {
		_, _ = fmt.Fprintln(os.Stderr, "Warning:"+describeDiagnostics(status.Warnings))
	}
	return writeSimulationJSON(status)
}

func runSimulationSelect(ctx context.Context, options *simulationCLIOptions, session string) error {
	client, err := simulationClient(options)
	if err != nil {
		return err
	}
	status, err := client.SelectSimulation(ctx, session)
	if err != nil {
		return err
	}
	return writeSimulationJSON(status)
}

// An unsavedCLIOptions says what happens to a scenario that is saved nowhere when its
// session ends. Without either the daemon refuses to end it.
type unsavedCLIOptions struct {
	saveAs  string
	discard bool
}

func (o *unsavedCLIOptions) save(ctx context.Context, client *cliclient.Client, session string) error {
	if o.saveAs == "" {
		return nil
	}
	problems, err := client.SaveSessionScenario(ctx, session, o.saveAs)
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(os.Stdout, "Saved scenario %s as %s\n", session, o.saveAs); err != nil {
		return err
	}
	if len(problems) == 0 {
		return nil
	}
	lines := []string{"It has problems to fix before it can start:"}
	for _, problem := range problems {
		lines = append(lines, "  "+problem.Field+": "+problem.Reason)
	}
	_, err = fmt.Fprintln(os.Stdout, strings.Join(lines, "\n"))
	return err
}

func runSimulationStop(
	ctx context.Context, options *simulationCLIOptions, unsaved *unsavedCLIOptions, session string,
) error {
	client, err := simulationClient(options)
	if err != nil {
		return err
	}
	if err = unsaved.save(ctx, client, session); err != nil {
		return err
	}
	if err = client.StopSimulation(ctx, session, unsaved.discard); err != nil {
		return err
	}
	_, err = fmt.Fprintf(os.Stdout, "Stopped scenario %s\n", session)
	return err
}

func runSimulationForget(
	ctx context.Context, options *simulationCLIOptions, unsaved *unsavedCLIOptions, session string,
) error {
	client, err := simulationClient(options)
	if err != nil {
		return err
	}
	if err = unsaved.save(ctx, client, session); err != nil {
		return err
	}
	if err = client.ForgetSavedSession(ctx, session, unsaved.discard); err != nil {
		return err
	}
	_, err = fmt.Fprintf(os.Stdout, "Forgot scenario %s\n", session)
	return err
}

func writeSimulationJSON(value any) error {
	encoder := json.NewEncoder(os.Stdout)
	encoder.SetIndent("", "  ")
	return encoder.Encode(value)
}

func writePreflightReport(output io.Writer, report *fabric.Report) error {
	encoder := json.NewEncoder(output)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(report); err != nil {
		return err
	}
	if !report.Safe {
		return fmt.Errorf("%w:%s", errUnsafePreflight, describeDiagnostics(report.Diagnostics))
	}
	return nil
}

// describeDiagnostics is the preflight findings as the operator reads them,
// each with its fix when the daemon gave one.
func describeDiagnostics(diagnostics []fabric.Diagnostic) string {
	var text strings.Builder
	for _, diagnostic := range diagnostics {
		text.WriteString("\n  - " + diagnostic.Message)
		if diagnostic.Hint != "" {
			text.WriteString("\n    Fix: " + diagnostic.Hint)
		}
	}
	return text.String()
}
