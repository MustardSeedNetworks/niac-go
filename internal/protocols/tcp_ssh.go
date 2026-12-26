package protocols

import (
	"fmt"
	"net"
	"os"

	"github.com/gopacket/gopacket/layers"
	"golang.org/x/crypto/ssh"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicecli"
)

// sshTCPHandler serves the command line of devices with SSH enabled.
type sshTCPHandler struct {
	*tcpSessionTable

	servers map[*config.Device]*devicecli.SSHServer
	hostKey func(*config.Device) (ssh.Signer, error)
}

func newSSHTCPHandler(stack *Stack) *sshTCPHandler {
	return &sshTCPHandler{
		tcpSessionTable: newTCPSessionTable(stack),
		servers:         make(map[*config.Device]*devicecli.SSHServer), hostKey: loadOrCreateSSHHostSigner,
	}
}

func (h *sshTCPHandler) HandlePacket(
	packet *Packet,
	ip *layers.IPv4,
	tcp *layers.TCP,
	devices []*config.Device,
) {
	device := sshDevice(devices)
	if device == nil {
		h.stack.tcpHandler.sendRST(packet, ip, tcp, devices)
		return
	}
	h.handle(packet, tcpFlow{client: ip.SrcIP, server: ip.DstIP}, tcp, device, func() (tcpService, error) {
		server, err := h.server(device)
		if err != nil {
			return nil, err
		}
		return func(connection net.Conn) { _ = server.ServeConn(connection) }, nil
	})
}

func sshDevice(devices []*config.Device) *config.Device {
	for _, device := range devices {
		if device.SSHConfig != nil && device.SSHConfig.Enabled {
			return device
		}
	}
	return nil
}

func (h *sshTCPHandler) server(device *config.Device) (*devicecli.SSHServer, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if server := h.servers[device]; server != nil {
		return server, nil
	}
	var credentials *devicecli.Credentials
	if device.SSHConfig.PasswordEnv != "" {
		password, found := os.LookupEnv(device.SSHConfig.PasswordEnv)
		if !found || password == "" {
			return nil, fmt.Errorf("SSH password environment variable %q is not set", device.SSHConfig.PasswordEnv)
		}
		credentials = &devicecli.Credentials{Username: device.SSHConfig.Username, Password: password}
	}
	hostSigner, err := h.hostKey(device)
	if err != nil {
		return nil, err
	}
	var version string
	if device.OSFingerprintConfig != nil {
		version = device.OSFingerprintConfig.SSHBanner
	}
	server, err := devicecli.NewSSHServer(
		h.stack.deviceStates[device],
		credentials,
		hostSigner,
		version,
		h.stack.staticRouteValidator(device),
	)
	if err != nil {
		return nil, err
	}
	h.servers[device] = server
	return server, nil
}

// Reset ends every session and forgets the servers, which belong to the devices
// of the configuration before.
func (h *sshTCPHandler) Reset() {
	h.tcpSessionTable.Reset()
	h.mu.Lock()
	h.servers = make(map[*config.Device]*devicecli.SSHServer)
	h.mu.Unlock()
}
