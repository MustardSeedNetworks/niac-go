package main

import (
	"github.com/spf13/cobra"

	"github.com/MustardSeedNetworks/niac-go/internal/cliclient"
)

type simulationCLIOptions struct {
	api, caCert, iface, config, scenario, session, attachment, mode string
	accessVLAN                                                      uint16
	insecure, approveInterface                                      bool
}

func addSimulationCommand(root *cobra.Command, _ *serviceOptions) {
	options := new(simulationCLIOptions)
	command := &cobra.Command{
		Use:   "simulation",
		Short: "Control scenarios through the running NIAC daemon",
		Long:  "Preflight, start, select, stop, and forget scenarios through the running NIAC daemon.",
		Example: `  niac simulation start -i eth0 --config clinic.yaml --session clinic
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
		"Daemon API address (default: "+cliclient.DefaultBaseURL+", or NIAC_API_URL)")
	command.PersistentFlags().StringVar(&options.caCert, "cacert", "",
		"Daemon certificate to trust (default: the local daemon's own, when visible)")
	command.PersistentFlags().BoolVar(&options.insecure, "insecure", false,
		"Skip TLS verification, for a daemon whose certificate this host cannot see")
}

func newSimulationPreflightCommand(options *simulationCLIOptions) *cobra.Command {
	command := &cobra.Command{
		Use: "preflight", Short: "Validate a scenario through the daemon",
		Long:    "Compile and validate a managed scenario without changing daemon state.",
		Example: "  niac simulation preflight -i eth0 --config clinic.yaml --session clinic",
		Args:    cobra.NoArgs,
	}
	addSimulationRequestFlags(command, options)
	command.RunE = func(cmd *cobra.Command, _ []string) error {
		return runSimulationPreflight(cmd.Context(), options)
	}
	return command
}

func newSimulationStartCommand(options *simulationCLIOptions) *cobra.Command {
	command := &cobra.Command{
		Use: "start", Short: "Start a scenario through the daemon",
		Long: `Start a managed scenario through the daemon's simulation registry.

An interface the daemon's attachment policy does not approve yet must be
approved by an administrator first. On a terminal you are asked once; a script
passes --approve-interface. Either way the approval is in the start's mode
(direct unless --attachment-mode names another), the daemon records it in its
policy file, and it holds across restarts. Only the administrator can approve
an interface: this command on the daemon's host (it uses the daemon's own
credential, which only its account or root can read), or the Simulation page
after re-entering the password. An API token cannot approve one.`,
		Example: `  niac simulation start -i eth0 --config clinic.yaml --session clinic
  niac simulation start -i eth0 --config clinic.yaml --attachment-mode access --access-vlan 200
  niac simulation start -i en10 --scenario clinic --approve-interface`,
		Args: cobra.NoArgs,
	}
	addSimulationRequestFlags(command, options)
	command.Flags().BoolVar(&options.approveInterface, "approve-interface", false,
		"Approve the interface for simulated traffic if the daemon does not yet (run on the daemon's host; an API token cannot)")
	command.RunE = func(cmd *cobra.Command, _ []string) error {
		return runSimulationStart(cmd.Context(), options)
	}
	return command
}

func addSimulationRequestFlags(command *cobra.Command, options *simulationCLIOptions) {
	command.Flags().StringVarP(&options.iface, "interface", "i", "", "Physical network interface")
	command.Flags().StringVar(&options.config, "config", "", "Managed scenario configuration path")
	command.Flags().StringVar(&options.scenario, "scenario", "", "Built-in scenario name")
	command.Flags().StringVar(&options.session, "session", "", "Scenario session ID")
	command.Flags().StringVar(&options.attachment, "attachment", "", "Attachment name from the scenario")
	command.Flags().StringVar(&options.mode, "attachment-mode", "",
		"Physical binding mode: direct, access, or trunk (default: the interface's only approved policy)")
	command.Flags().Uint16Var(&options.accessVLAN, "access-vlan", 0, "The VLAN for access or trunk mode")
	_ = command.MarkFlagRequired("interface")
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
	return &cobra.Command{
		Use: "stop <session>", Short: "Stop one running scenario",
		Long:    "Stop one managed scenario by its session ID without restarting the daemon.",
		Example: "  niac simulation stop clinic", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSimulationStop(cmd.Context(), options, args[0])
		},
	}
}

func newSimulationForgetCommand(options *simulationCLIOptions) *cobra.Command {
	return &cobra.Command{
		Use: "forget <session>", Short: "Forget a saved scenario that failed to restart",
		Long: "Delete a saved scenario the daemon could not restore after a restart, for example because its " +
			"interface is unplugged, so it is no longer retried at every restart. Needs an admin-scoped token. " +
			"A scenario that is running is stopped with 'simulation stop', not forgotten.",
		Example: "  niac simulation forget modern", Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runSimulationForget(cmd.Context(), options, args[0])
		},
	}
}
