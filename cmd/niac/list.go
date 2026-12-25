package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/capture"
	"github.com/MustardSeedNetworks/niac-go/internal/content"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
	"github.com/MustardSeedNetworks/niac-go/internal/templates"
	"github.com/MustardSeedNetworks/niac-go/internal/walkmeta"
)

type listOptions struct {
	root string
}

func addListCommand(root *cobra.Command, _ *serviceOptions) {
	options := new(listOptions)

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "List interfaces and demo content",
		Long: `List what this host can simulate with: network interfaces, runnable
scenarios, SNMP walks, and packet captures.

Scenario output includes built-in scenarios and installed library networks.
Walk and capture output reads the on-disk content library.`,
		Example: `  # List usable network interfaces
  niac list interfaces

  # List runnable scenarios
  niac list scenarios

  # List SNMP walks, optionally scoped by vendor/path prefix
  niac list walks
  niac list walks cisco

  # List packet captures
  niac list captures`,
	}

	listCmd.PersistentFlags().
		StringVar(&options.root, "root", "", "Library root (default: the installed service's for an administrator, else your own)")

	listCmd.AddCommand(newListInterfacesCmd())
	listCmd.AddCommand(newListScenariosCmd(options))
	listCmd.AddCommand(newListWalksCmd(options))
	listCmd.AddCommand(newListCapturesCmd(options))
	root.AddCommand(listCmd)
}

func newListInterfacesCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:   "interfaces",
		Short: "List available network interfaces",
		Long: `List every network interface libpcap sees on this host. Any of them can
carry a simulation: one no attachment policy approves yet is approved by an
administrator when a scenario first starts on it.`,
		Example: `  niac list interfaces`,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runListInterfaces()
		},
	}
	return cmd
}

func runListInterfaces() error {
	devices, err := capture.GetAllInterfaces()
	if err != nil {
		return interfaceListError(err)
	}

	if len(devices) == 0 {
		fmt.Fprintln(os.Stdout, "No interfaces found")
		return nil
	}

	fmt.Fprintf(os.Stdout, "%-24s %s\n", "Interface", "Description")
	for _, device := range devices {
		desc := device.Description
		if desc == "" {
			desc = "-"
		}
		fmt.Fprintf(os.Stdout, "%-24s %s\n", device.Name, desc)
		for _, addr := range device.Addresses {
			fmt.Fprintf(os.Stdout, "  IP: %s\n", addr.IP)
		}
	}
	return nil
}

// interfaceListError adds the remedy to a failure the operator can fix.
func interfaceListError(err error) error {
	if errors.Is(err, capture.ErrCaptureLibraryMissing) {
		return fmt.Errorf("%w. %s", err, capture.CaptureLibraryHint)
	}
	return err
}

func newListScenariosCmd(options *listOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "scenarios",
		Short: "List runnable scenarios",
		Long: `List runnable scenario sources. Built-in scenarios and scenario packs
are always available (generate a pack with "niac scenario generate"). Installed
library networks are shown when the content library can be opened.

Each library network's status is what "niac validate" reports for it; an
invalid one carries its first error. Networks are never rewritten.`,
		Example: `  # List built-in and installed scenarios
  niac list scenarios

  # Inspect a non-default library
  niac list scenarios --root /var/lib/niac/.niac/library`,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runListScenarios(options)
		},
	}
}

func runListScenarios(options *listOptions) error {
	fmt.Fprintln(os.Stdout, "Built-in scenarios:")
	for _, tmpl := range templates.List() {
		fmt.Fprintf(os.Stdout, "  %-24s %s\n", tmpl.Name, tmpl.Description)
	}
	fmt.Fprintln(os.Stdout)
	printScenarioPacks(os.Stdout)

	lib, err := openListLibrary(options.root)
	if err != nil {
		fmt.Fprintf(os.Stdout, "\nLibrary networks: unavailable (%v)\n", err)
		return nil
	}

	listed, err := lib.ListNetworks()
	if err != nil {
		return err
	}
	// The built-ins and packs above are the shipped examples the library also
	// lists; repeating them here would show every one twice.
	networks := slices.DeleteFunc(listed, func(n library.NetworkEntry) bool {
		return n.Source == library.SourceExample
	})
	fmt.Fprintf(os.Stdout, "\nLibrary networks: %s\n", lib.Root())
	if len(networks) == 0 {
		fmt.Fprintln(os.Stdout, "  none")
		return nil
	}
	for _, network := range networks {
		status := "ok"
		if !network.Valid {
			status = "invalid"
		}
		fmt.Fprintf(os.Stdout, "  %-24s devices=%d source=%s status=%s",
			network.Name, network.DeviceCount, network.Source, status)
		if network.Error != "" {
			fmt.Fprintf(os.Stdout, " error=%q", network.Error)
		}
		if network.Description != "" {
			fmt.Fprintf(os.Stdout, " - %s", network.Description)
		}
		fmt.Fprintln(os.Stdout)
	}
	return nil
}

func newListWalksCmd(options *listOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "walks [vendor-or-prefix]",
		Short: "List SNMP walk files",
		Long: `List SNMP walk files from the content library. If a prefix is
provided, only matching walk paths are shown. This mirrors the Java demo
wrapper's vendor browsing flow while preserving Go's library layout.`,
		Example: `  # List all SNMP walks
  niac list walks

  # List Cisco walks
  niac list walks cisco`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(_ *cobra.Command, args []string) error {
			prefix := ""
			if len(args) == 1 {
				prefix = args[0]
			}
			return runListFiles(options, library.KindWalks, prefix)
		},
	}
}

func newListCapturesCmd(options *listOptions) *cobra.Command {
	return &cobra.Command{
		Use:   "captures",
		Short: "List packet captures",
		Long: `List packet captures from the content library. Captures are the
PCAP/PCAPNG/CAP files used by replay, packet inspection, and offline analysis
workflows.`,
		Example: `  # List installed captures
  niac list captures`,
		RunE: func(_ *cobra.Command, _ []string) error {
			return runListFiles(options, library.KindPcaps, "")
		},
	}
}

func runListFiles(options *listOptions, kind library.Kind, prefix string) error {
	lib, err := openListLibrary(options.root)
	if err != nil {
		return err
	}

	files, err := lib.ListFiles(kind)
	if err != nil {
		return err
	}

	prefix = strings.Trim(filepath.ToSlash(prefix), "/")
	title := string(kind)
	if prefix != "" {
		title += " matching " + prefix
	}
	fmt.Fprintf(os.Stdout, "%s: %s\n", title, lib.SubDir(kind))

	count := 0
	for _, file := range files {
		if prefix != "" && !strings.HasPrefix(file.Name, prefix) {
			continue
		}
		count++
		// source= is where the file came from on this machine; content= is
		// what the walk says about its own content, and is the honest answer
		// to "is this a real capture?".
		line := fmt.Sprintf("  %-48s %10s source=%s",
			file.Name, content.HumanBytes(file.SizeBytes), file.Source)
		if file.Provenance != walkmeta.Unknown {
			line += " content=" + string(file.Provenance)
		}
		fmt.Fprintln(os.Stdout, line)
	}
	if count == 0 {
		fmt.Fprintln(os.Stdout, "  none")
	}
	return nil
}

func openListLibrary(root string) (*library.Library, error) {
	libRoot := commandLibrary(root)
	// Opening it adds the walks this release ships.
	if err := actAsOwner(libRoot); err != nil {
		return nil, err
	}
	return library.Open(libRoot)
}
