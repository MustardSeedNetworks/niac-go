package main

import (
	"errors"

	"github.com/spf13/cobra"
)

type simulationCLIOptions struct {
	api, caCert, iface, config, scenario, session, attachment, mode string
	accessVLAN                                                      uint16
	approveInterface                                                bool
	radios                                                          []string
}

func addSimulationCommand(root *cobra.Command, _ *serviceOptions) {
	options := new(simulationCLIOptions)
	command := &cobra.Command{
		Use:   "simulation",
		Short: "Control scenarios through the running NIAC daemon",
		Long:  "Preflight, start, select, stop, and forget scenarios through the running NIAC daemon.",
		Example: `  niac simulation start hospital -i eth0
  niac simulation start -i eth0 --config clinic.yaml --session clinic
  niac simulation stop clinic
  niac simulation forget clinic`,
		Args: cobra.NoArgs,
	}
	addSimulationConnectionFlags(command, options)
	command.AddCommand(newSimulationPreflightCommand(options))
	command.AddCommand(newSimulationStartCommand(options))
	command.AddCommand(newSimulationSelectCommand(options))
	command.AddCommand(newSimulationStopCommand(options))
	command.AddCommand(newSimulationForgetCommand(options))
	root.AddCommand(command)
}

func addSimulationConnectionFlags(command *cobra.Command, options *simulationCLIOptions) {
	command.PersistentFlags().StringVar(&options.api, "api", "",
		"Daemon API address (default: NIAC_API_URL, or the daemon on this host)")
	command.PersistentFlags().StringVar(&options.caCert, "cacert", "",
		"Daemon certificate to trust (default: the local daemon's own, when visible)")
}

func newSimulationPreflightCommand(options *simulationCLIOptions) *cobra.Command {
	command := &cobra.Command{
		Use: "preflight [scenario]", Short: "Validate a scenario through the daemon",
		Long: "Compile and validate a managed scenario without changing daemon state.",
		Example: "  niac simulation preflight hospital -i eth0\n" +
			"  niac simulation preflight -i eth0 --config clinic.yaml --session clinic",
		Args: cobra.MaximumNArgs(1),
	}
	addSimulationRequestFlags(command, options)
	command.RunE = func(cmd *cobra.Command, args []string) error {
		if err := nameScenario(options, args); err != nil {
			return err
		}
		return runSimulationPreflight(cmd.Context(), options)
	}
	return command
}

func newSimulationStartCommand(options *simulationCLIOptions) *cobra.Command {
	command := &cobra.Command{
		Use: "start [scenario]", Short: "Start a scenario through the daemon",
		Long: `Start a managed scenario through the daemon's simulation registry.

Name a scenario, a pack or a library network ("niac list scenarios" shows
them), or give a configuration file with --config. Without --session it runs as
the session "default". Without --interface it runs on the interface the daemon
approves, when that is only one. A scenario with several attachments needs
--attachment with the name of one.

An interface the daemon's attachment policy does not approve yet must be
approved by an administrator first. On a terminal you are asked once; a script
passes --approve-interface. Either way the approval is in the start's mode
(direct unless --attachment-mode names another), the daemon records it in its
policy file, and it holds across restarts. Only the administrator can approve
an interface: this command on the daemon's host (it uses the daemon's own
credential, which only its account or root can read), or the Simulation page
after re-entering the password. An API token cannot approve one.

On Linux, --radio puts a radio of a simulated access point on the air through
a Wi-Fi adapter of the daemon's host. Everyone in range sees the network and can
join it, since it has no password. The adapter must be free and needs the same
approval as an interface. It is given back as it was when the scenario stops.`,
		Example: `  niac simulation start hospital
  niac simulation start hospital -i en10 --approve-interface
  niac simulation start -i eth0 --config clinic.yaml --session clinic
  niac simulation start -i eth0 --config clinic.yaml --attachment-mode access --access-vlan 200
  niac simulation start -i eth0 --config clinic.yaml --radio clinic-ap-01/Dot11Radio0=wlan1`,
		Args: cobra.MaximumNArgs(1),
	}
	addSimulationRequestFlags(command, options)
	command.Flags().BoolVar(&options.approveInterface, "approve-interface", false,
		"Approve the interface for simulated traffic if the daemon does not yet (run on the daemon's host; an API token cannot)")
	command.RunE = func(cmd *cobra.Command, args []string) error {
		if err := nameScenario(options, args); err != nil {
			return err
		}
		return runSimulationStart(cmd.Context(), options)
	}
	return command
}

func addSimulationRequestFlags(command *cobra.Command, options *simulationCLIOptions) {
	command.Flags().StringVarP(&options.iface, "interface", "i", "",
		"Physical network interface (default: the only one the daemon approves)")
	command.Flags().StringVar(&options.config, "config", "", "Managed scenario configuration path")
	command.Flags().StringVar(&options.scenario, "scenario", "", "Scenario, pack or library network name")
	command.Flags().StringVar(&options.session, "session", "", "Scenario session ID (default: default)")
	command.Flags().StringVar(&options.attachment, "attachment", "",
		"Attachment name from the scenario (default: its only one)")
	command.Flags().StringVar(&options.mode, "attachment-mode", "",
		"Physical binding mode: direct, access, or trunk (default: the interface's only approved policy)")
	command.Flags().Uint16Var(&options.accessVLAN, "access-vlan", 0, "The VLAN for access or trunk mode")
	command.Flags().StringArrayVar(&options.radios, "radio", nil,
		"Put an access point's radio on air: DEVICE/RADIO=HOST-INTERFACE, once per radio (Linux)")
}

// nameScenario takes the scenario given as an argument. It is the same choice
// as --scenario and --config, so only one of the three may be made.
func nameScenario(options *simulationCLIOptions, args []string) error {
	if len(args) == 0 {
		return nil
	}
	if options.scenario != "" || options.config != "" {
		return withExitCode(exitUsage, errors.New("name the scenario once: as an argument, --scenario or --config"))
	}
	options.scenario = args[0]
	return nil
}

func newSimulationSelectCommand(options *simulationCLIOptions) *cobra.Command {
	return &cobra.Command{
		Use: "select <session>", Short: "Select the scenario used by global status views",
		Long:    "Select which running scenario the daemon exposes through global status views.",
		Example: "  niac simulation select clinic", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSimulationSelect(cmd.Context(), options, args[0])
		},
	}
}

func newSimulationStopCommand(options *simulationCLIOptions) *cobra.Command {
	unsaved := &unsavedCLIOptions{}
	command := &cobra.Command{
		Use: "stop <session>", Short: "Stop one running scenario",
		Long: "Stop one managed scenario by its session ID without restarting the daemon. " +
			"A scenario that is not saved anywhere is not stopped without --save-as or --discard-unsaved.",
		Example: "  niac simulation stop clinic\n  niac simulation stop clinic --save-as clinic-changed",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSimulationStop(cmd.Context(), options, unsaved, args[0])
		},
	}
	addUnsavedFlags(command, unsaved)
	return command
}

func addUnsavedFlags(command *cobra.Command, unsaved *unsavedCLIOptions) {
	command.Flags().StringVar(&unsaved.saveAs, "save-as", "", "Save the scenario in the library under this name first")
	command.Flags().BoolVar(&unsaved.discard, "discard-unsaved", false,
		"Go on even if the scenario is not saved anywhere; it is lost")
	command.MarkFlagsMutuallyExclusive("save-as", "discard-unsaved")
}

func newSimulationForgetCommand(options *simulationCLIOptions) *cobra.Command {
	unsaved := &unsavedCLIOptions{}
	command := &cobra.Command{
		Use: "forget <session>", Short: "Forget a simulation that did not restart",
		Long: "Forget a simulation the daemon could not restore after a restart, for example because its " +
			"interface is unplugged, so it is no longer retried at every restart. Needs an admin-scoped token. " +
			"A scenario that is running is stopped with 'simulation stop', not forgotten. One that is not saved " +
			"anywhere is not forgotten without --save-as or --discard-unsaved.",
		Example: "  niac simulation forget modern", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSimulationForget(cmd.Context(), options, unsaved, args[0])
		},
	}
	addUnsavedFlags(command, unsaved)
	return command
}
