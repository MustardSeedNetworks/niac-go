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

func simulationRequest(options *simulationCLIOptions) cliclient.SimulationRequest {
	return cliclient.SimulationRequest{
		SessionID: options.session, Interface: options.iface, ConfigPath: options.config,
		ScenarioName: options.scenario, Attachment: options.attachment,
		AttachmentMode: fabric.AttachmentMode(options.mode), AccessVLAN: options.accessVLAN,
	}
}

func runSimulationPreflight(ctx context.Context, options *simulationCLIOptions) error {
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
	report, err := client.PreflightSimulation(ctx, simulationRequest(options))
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
	client, err := simulationClient(options)
	if err != nil {
		return err
	}
	if err = approveInterfaceForStart(ctx, client, options, terminalPrompt(os.Stdin, os.Stderr)); err != nil {
		return err
	}
	status, err := client.StartSimulation(ctx, simulationRequest(options))
	if err != nil {
		return err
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

func runSimulationStop(ctx context.Context, options *simulationCLIOptions, session string) error {
	client, err := simulationClient(options)
	if err != nil {
		return err
	}
	if err = client.StopSimulation(ctx, session); err != nil {
		return err
	}
	_, err = fmt.Fprintf(os.Stdout, "Stopped scenario %s\n", session)
	return err
}

func runSimulationForget(ctx context.Context, options *simulationCLIOptions, session string) error {
	client, err := simulationClient(options)
	if err != nil {
		return err
	}
	if err = client.ForgetSavedSession(ctx, session); err != nil {
		return err
	}
	_, err = fmt.Fprintf(os.Stdout, "Forgot saved scenario %s\n", session)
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
