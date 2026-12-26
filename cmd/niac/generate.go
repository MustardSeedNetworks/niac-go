package main

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/fatih/color"
	"github.com/spf13/cobra"
	"gopkg.in/yaml.v3"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/converter"
	"github.com/MustardSeedNetworks/niac-go/internal/safeconv"
)

func addGenerateCommand(configCmd *cobra.Command) {
	generateCmd := &cobra.Command{
		Use:   "generate [output-file]",
		Short: "Interactive configuration generator",
		Long: `Interactive configuration generator for NIAC.

Prompts you for all configuration details and generates a complete YAML
configuration file. More detailed than 'niac init' scenario wizard.

The generator will ask you for:
  - Network name and subnet
  - Number of devices
  - Device details (type, name, IP, MAC)
  - Protocols to enable (LLDP, CDP, SNMP, DHCP, DNS, etc.)
  - Protocol-specific configuration`,
		Example: `  # Generate configuration interactively
  niac config generate

  # Generate with specific output file
  niac config generate my-network.yaml

  # Validate and run
  niac config generate network.yaml && niac validate network.yaml`,
		RunE: func(_ *cobra.Command, args []string) error {
			return runGenerate(args)
		},
	}

	configCmd.AddCommand(generateCmd)
}

// generatedConfig is the scenario being built, plus the answers that only its
// header and the summary show. The scenario is the loader's own model, so what
// is written is spelled the way the loader reads it.
type generatedConfig struct {
	networkName string
	subnet      string
	scenario    converter.Config
}

const defaultGenerateOutputFile = "config.yaml"

// maxIPOctet is the maximum value for the last octet of an IPv4 address (avoiding broadcast).
const maxIPOctet = 254

type deviceTypeOption struct {
	key   string
	label string
}

func deviceTypeOptions() []deviceTypeOption {
	return []deviceTypeOption{
		{"1", "router"},
		{"2", "switch"},
		{"3", "access-point"},
		{"4", "server"},
		{"5", "workstation"},
		{"6", "firewall"},
	}
}

func runGenerate(args []string) error {
	reader := bufio.NewReader(os.Stdin)
	printGeneratorHeader()

	cfg, err := collectNetworkInfo(reader)
	if err != nil {
		return stopIfCancelled(err)
	}

	devices, err := collectDevices(reader, cfg)
	if err != nil {
		return stopIfCancelled(err)
	}
	cfg.scenario.Devices = devices

	outputFile, err := chooseOutputFile(args, reader)
	if err != nil {
		if errors.Is(err, errGenerateAborted) {
			return nil
		}
		return stopIfCancelled(err)
	}

	if writeErr := writeConfiguration(outputFile, cfg); writeErr != nil {
		return writeErr
	}

	printSummary(outputFile, cfg)

	return nil
}

func printGeneratorHeader() {
	_, _ = color.New(color.Bold, color.FgCyan).
		Println("\n╔════════════════════════════════════════════════════════════╗")
	_, _ = color.New(color.Bold, color.FgCyan).
		Println("║      NIAC Configuration Generator                         ║")
	_, _ = color.New(color.Bold, color.FgCyan).
		Print("╚════════════════════════════════════════════════════════════╝\n\n")

	color.Yellow("This wizard will guide you through creating a complete YAML")
	color.Yellow("configuration file for your network simulation.\n\n")
}

func collectNetworkInfo(reader *bufio.Reader) (*generatedConfig, error) {
	_, _ = color.New(color.Bold, color.FgCyan).Println("Step 1: Network Information")
	color.White("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n")

	cfg := new(generatedConfig)

	var err error
	cfg.networkName, err = promptString(reader, color.CyanString("Network name: "), "simulation-network")
	if err != nil {
		return nil, err
	}
	cfg.subnet, err = promptString(
		reader,
		color.CyanString("Network subnet (CIDR, e.g., 192.168.1.0/24): "),
		"192.168.1.0/24",
	)
	if err != nil {
		return nil, err
	}
	cfg.scenario.IncludePath, err = promptString(
		reader, color.CyanString("Path for SNMP walk files (leave empty for none): "), "",
	)
	if err != nil {
		return nil, err
	}
	fmt.Fprintln(os.Stdout)

	return cfg, nil
}

func collectDevices(reader *bufio.Reader, cfg *generatedConfig) ([]converter.Device, error) {
	_, _ = color.New(color.Bold, color.FgCyan).Println("Step 2: Device Configuration")
	color.White("━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━\n")

	deviceCount, err := mustPromptInt(reader, "How many devices to create (1-20): ", 1, maxDeviceCount)
	if err != nil {
		return nil, err
	}
	fmt.Fprintln(os.Stdout)

	devices := make([]converter.Device, 0, deviceCount)
	for i := range deviceCount {
		_, _ = color.New(color.Bold, color.FgYellow).Printf("Device %d/%d:\n", i+1, deviceCount)
		color.White("──────────────────────────────────────────────────────────────\n")

		var device converter.Device
		device.Type, err = promptDeviceType(reader)
		if err != nil {
			return nil, err
		}
		device.Name, err = promptDeviceName(reader, device.Type, i+1)
		if err != nil {
			return nil, err
		}
		address, addressErr := promptDeviceIP(reader, cfg.subnet, i+1)
		if addressErr != nil {
			return nil, addressErr
		}
		device.IPs = []string{address}
		device.MAC, err = promptDeviceMAC(reader, i+1)
		if err != nil {
			return nil, err
		}

		color.Cyan("Select protocols to enable for %s:\n", device.Name)
		if err = selectProtocols(reader, &device); err != nil {
			return nil, err
		}

		devices = append(devices, device)
		fmt.Fprintln(os.Stdout)
	}

	return devices, nil
}

func mapDeviceType(choice string) string {
	types := map[string]string{
		"1": "router",
		"2": "switch",
		"3": "access-point",
		"4": "server",
		"5": "workstation",
		"6": "firewall",
	}
	return types[choice]
}

func generateDefaultIP(subnet string, deviceNum int) string {
	// Parse subnet to extract base IP
	parts := strings.Split(subnet, "/")
	if len(parts) != cidrParts {
		return fmt.Sprintf("192.168.1.%d", deviceNum+baseIPOffset)
	}

	ip := net.ParseIP(parts[0])
	if ip == nil {
		return fmt.Sprintf("192.168.1.%d", deviceNum+baseIPOffset)
	}

	ip4 := ip.To4()
	if ip4 == nil {
		return fmt.Sprintf("192.168.1.%d", deviceNum+baseIPOffset)
	}

	// Increment last octet with overflow protection
	newOctet := int(ip4[3]) + deviceNum + baseIPOffset
	if newOctet > maxIPOctet {
		// Advance to next subnet for overflow
		ip4[2] = safeconv.Byte(int(ip4[2]) + newOctet/(maxIPOctet+1))
		ip4[3] = safeconv.Byte(newOctet % (maxIPOctet + 1))
	} else {
		ip4[3] = safeconv.Byte(newOctet)
	}

	return ip4.String()
}

func generateDefaultMAC(deviceNum int) string {
	return fmt.Sprintf("02:00:00:00:00:%02x", deviceNum)
}

// The settings a selected protocol starts with; the file is there to edit.
const (
	generatedDNSTTL        = 3600
	generatedDHCPMask      = "255.255.255.0"
	generatedHTTPServer    = config.SimulatorName
	generatedSNMPCommunity = "public"
)

func selectProtocols(reader *bufio.Reader, device *converter.Device) error {
	sections := []func(*bufio.Reader, *converter.Device) error{
		selectDiscoveryProtocols,
		selectManagementProtocols,
		selectNetworkServices,
		selectApplicationProtocols,
	}

	for _, section := range sections {
		if err := section(reader, device); err != nil {
			return err
		}
	}

	return nil
}

// selectDiscoveryProtocols prompts for LLDP/CDP.
func selectDiscoveryProtocols(reader *bufio.Reader, device *converter.Device) error {
	fmt.Fprintln(os.Stdout)
	color.Yellow("Discovery Protocols:")
	lldp, err := mustPromptYesNo(reader, "  Enable LLDP? (y/n): ")
	if err != nil {
		return err
	}
	if lldp {
		device.Lldp = &converter.LldpConfig{
			Enabled:           true,
			AdvertiseInterval: config.DefaultLLDPAdvertiseInterval,
			TTL:               config.DefaultLLDPTTL,
			SystemDescription: device.Type + " on " + device.Name,
		}
	}
	cdp, err := mustPromptYesNo(reader, "  Enable CDP? (y/n): ")
	if err != nil {
		return err
	}
	if cdp {
		device.Cdp = &converter.CdpConfig{
			Enabled:           true,
			AdvertiseInterval: config.DefaultCDPAdvertiseInterval,
			Holdtime:          config.DefaultCDPHoldtime,
			Platform:          "NIAC " + device.Type,
		}
	}

	return nil
}

// selectManagementProtocols prompts for SNMP.
func selectManagementProtocols(reader *bufio.Reader, device *converter.Device) error {
	fmt.Fprintln(os.Stdout)
	color.Yellow("Management Protocols:")
	snmp, err := mustPromptYesNo(reader, "  Enable SNMP? (y/n): ")
	if err != nil || !snmp {
		return err
	}
	community, err := promptString(reader, "    SNMP community [public]: ", generatedSNMPCommunity)
	if err != nil {
		return err
	}
	walkFile, err := promptString(reader, "    Walk file (leave empty for none): ", "")
	if err != nil {
		return err
	}
	device.SnmpAgent = &converter.SnmpAgent{Community: community, WalkFile: filepath.ToSlash(walkFile)}

	return nil
}

// selectNetworkServices prompts for DHCP/DNS on routers and servers.
func selectNetworkServices(reader *bufio.Reader, device *converter.Device) error {
	fmt.Fprintln(os.Stdout)
	color.Yellow("Network Services:")
	if device.Type != "router" && device.Type != "server" {
		return nil
	}
	dhcp, err := mustPromptYesNo(reader, "  Enable DHCP server? (y/n): ")
	if err != nil {
		return err
	}
	if dhcp {
		device.Dhcp = &converter.DhcpServer{SubnetMask: generatedDHCPMask}
	}
	dns, err := mustPromptYesNo(reader, "  Enable DNS server? (y/n): ")
	if err != nil {
		return err
	}
	if dns {
		device.DNS = &converter.DNSServer{ForwardRecords: []converter.DNSRecord{
			{Name: device.Name + ".local", IP: device.IPs[0], TTL: generatedDNSTTL},
		}}
	}

	return nil
}

// selectApplicationProtocols prompts for HTTP/FTP on servers and workstations.
func selectApplicationProtocols(reader *bufio.Reader, device *converter.Device) error {
	if device.Type != "server" && device.Type != "workstation" {
		return nil
	}
	fmt.Fprintln(os.Stdout)
	color.Yellow("Application Protocols:")
	http, err := mustPromptYesNo(reader, "  Enable HTTP server? (y/n): ")
	if err != nil {
		return err
	}
	if http {
		device.HTTP = &converter.HTTPConfig{Enabled: true, ServerName: generatedHTTPServer}
	}
	ftp, err := mustPromptYesNo(reader, "  Enable FTP server? (y/n): ")
	if err != nil {
		return err
	}
	if ftp {
		device.Ftp = &converter.FtpConfig{Enabled: true, AllowAnonymous: true}
	}

	return nil
}

func generateYAML(cfg *generatedConfig) ([]byte, error) {
	document, err := yaml.Marshal(cfg.scenario)
	if err != nil {
		return nil, fmt.Errorf("encoding configuration: %w", err)
	}
	header := fmt.Sprintf("# NIAC Configuration File\n# Network: %s\n# Generated: %s\n\n",
		cfg.networkName, time.Now().Format(time.DateTime))

	return append([]byte(header), document...), nil
}

// countEnabledProtocols counts what the generator can turn on.
func countEnabledProtocols(device *converter.Device) int {
	count := 0
	for _, enabled := range []bool{
		device.Lldp != nil, device.Cdp != nil, device.SnmpAgent != nil, device.Dhcp != nil,
		device.DNS != nil, device.HTTP != nil, device.Ftp != nil,
	} {
		if enabled {
			count++
		}
	}

	return count
}

// errGenerateAborted marks the operator declining to overwrite an existing
// file, so runGenerate can stop cleanly instead of treating it as a failure.
var errGenerateAborted = errors.New("generation aborted")

func chooseOutputFile(args []string, reader *bufio.Reader) (string, error) {
	var output string

	if len(args) > 0 {
		output = args[0]
	} else {
		fmt.Fprintln(os.Stdout)
		color.Yellow("Step 3: Save Configuration")

		var err error
		output, err = promptString(
			reader,
			fmt.Sprintf("  Output filename [%s]: ", defaultGenerateOutputFile),
			defaultGenerateOutputFile,
		)
		if err != nil {
			return "", err
		}
	}

	cleaned, pathErr := validateCLIPath(output)
	if pathErr != nil {
		return "", fmt.Errorf("invalid output path: %w", pathErr)
	}
	output = cleaned

	if _, statErr := statSafeFile(output); statErr == nil {
		fmt.Fprintln(os.Stdout)
		color.Yellow("Warning: %s already exists!", output)
		overwrite, err := mustPromptYesNo(reader, "Overwrite? (y/n): ")
		if err != nil {
			return "", err
		}
		if !overwrite {
			color.Red("Aborted.")
			return "", errGenerateAborted
		}
	}

	return output, nil
}

func writeConfiguration(outputFile string, cfg *generatedConfig) error {
	if err := validateFilePath(outputFile, true); err != nil {
		return fmt.Errorf("invalid output path: %w", err)
	}

	document, err := generateYAML(cfg)
	if err != nil {
		return err
	}
	if err = writeSafeFile(outputFile, document); err != nil {
		return fmt.Errorf("writing configuration: %w", err)
	}

	return nil
}

func printSummary(outputFile string, cfg *generatedConfig) {
	fmt.Fprintln(os.Stdout)
	color.Green("✓ Configuration generated: %s", outputFile)
	fmt.Fprintf(os.Stdout, "  Network: %s\n", cfg.networkName)
	fmt.Fprintf(os.Stdout, "  Subnet: %s\n", cfg.subnet)
	fmt.Fprintf(os.Stdout, "  Devices: %d\n", len(cfg.scenario.Devices))
	if cfg.scenario.IncludePath != "" {
		fmt.Fprintf(os.Stdout, "  SNMP walk path: %s\n", cfg.scenario.IncludePath)
	}

	totalProtocols := 0
	for i := range cfg.scenario.Devices {
		totalProtocols += countEnabledProtocols(&cfg.scenario.Devices[i])
	}
	fmt.Fprintf(os.Stdout, "  Enabled protocols: %d\n", totalProtocols)
	fmt.Fprintln(os.Stdout)

	_, _ = color.New(color.Bold).Println("Next steps:")
	_, _ = fmt.Fprintf(
		os.Stdout,
		"  %s\n",
		color.CyanString("niac validate %s", outputFile),
	)
	_, _ = fmt.Fprintf(
		os.Stdout,
		"  %s\n",
		color.CyanString("%s", runOnceCommand(runtime.GOOS, outputFile)),
	)
}

func promptDeviceType(reader *bufio.Reader) (string, error) {
	fmt.Fprintln(os.Stdout, "    Select a device type:")
	options := deviceTypeOptions()
	for _, option := range options {
		fmt.Fprintf(os.Stdout, "      %s) %s\n", option.key, option.label)
	}

	keys := make([]string, len(options))
	for i, option := range options {
		keys[i] = option.key
	}

	choice, err := mustPromptChoice(reader, "    Choice (1-6): ", keys)
	if err != nil {
		return "", err
	}
	if devType := mapDeviceType(choice); devType != "" {
		return devType, nil
	}

	color.Red("Invalid device type selected")
	return promptDeviceType(reader)
}

func promptDeviceName(reader *bufio.Reader, devType string, deviceNum int) (string, error) {
	defaultName := fmt.Sprintf("%s-%d", devType, deviceNum)
	return promptString(reader, fmt.Sprintf("    Name [%s]: ", defaultName), defaultName)
}

func promptDeviceIP(reader *bufio.Reader, subnet string, deviceNum int) (string, error) {
	defaultIP := generateDefaultIP(subnet, deviceNum)
	for {
		ip, err := promptString(reader, fmt.Sprintf("    IP [%s]: ", defaultIP), defaultIP)
		if err != nil {
			return "", err
		}
		if net.ParseIP(ip) != nil {
			return ip, nil
		}
		color.Red("Please enter a valid IP address")
	}
}

func promptDeviceMAC(reader *bufio.Reader, deviceNum int) (string, error) {
	defaultMAC := generateDefaultMAC(deviceNum)
	for {
		mac, err := promptString(reader, fmt.Sprintf("    MAC [%s]: ", defaultMAC), defaultMAC)
		if err != nil {
			return "", err
		}
		if _, macErr := net.ParseMAC(mac); macErr == nil {
			return mac, nil
		}
		color.Red("Please enter a valid MAC address")
	}
}

func promptString(reader *bufio.Reader, prompt string, defaultValue string) (string, error) {
	fmt.Fprint(os.Stdout, prompt)
	input, err := readLine(reader)
	if err != nil {
		if errors.Is(err, io.EOF) && defaultValue != "" {
			return defaultValue, nil
		}
		return "", inputError(err)
	}
	if input == "" {
		return defaultValue, nil
	}
	return input, nil
}

// promptInt and promptChoice are already defined in init.go
// promptYesNo is already defined in init.go
