package protocols

import (
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"os/user"
	"path/filepath"
	"strings"

	"golang.org/x/crypto/ssh"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/libraryroot"
	"github.com/MustardSeedNetworks/niac-go/internal/userdir"
)

const sshHostKeyDirectory = "ssh-host-keys"

func loadOrCreateSSHHostSigner(device *config.Device) (ssh.Signer, error) {
	directory, err := deviceKeyDirectory(sshHostKeyDirectory)
	if err != nil {
		return nil, err
	}
	return loadOrCreateSSHHostSignerIn(directory, deviceKeyName(device))
}

// deviceKeyDirectory is where NIAC keeps one kind of the simulated devices'
// private keys.
func deviceKeyDirectory(kind string) (string, error) {
	if libraryroot.InWindowsService() {
		return filepath.Join(libraryroot.Own(), kind), nil
	}
	configDir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config directory: %w", err)
	}
	current, err := user.Current()
	if err != nil {
		return "", fmt.Errorf("resolve current user: %w", err)
	}
	configDir = invokingUserConfigDir(current, os.Getenv("SUDO_USER"), configDir)
	return filepath.Join(configDir, "niac", kind), nil
}

// deviceKeyName tells a device from every other one whose key is kept, also in
// another scenario, where a device may have the same name.
func deviceKeyName(device *config.Device) string {
	return device.Name + " " + device.MACAddress.String()
}

func deviceKeyPath(directory, name, extension string) string {
	digest := sha256.Sum256([]byte(name))
	return filepath.Join(directory, fmt.Sprintf("%x.%s", digest, extension))
}

func invokingUserConfigDir(current *user.User, sudoUser, currentConfigDir string) string {
	home := userdir.ResolveHome(current, sudoUser)
	if home == current.HomeDir || pathWithinHome(currentConfigDir, home) {
		return currentConfigDir
	}
	relative, err := filepath.Rel(current.HomeDir, currentConfigDir)
	if err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return filepath.Join(home, relative)
	}
	return filepath.Join(home, ".config")
}

func pathWithinHome(path, home string) bool {
	relative, err := filepath.Rel(home, path)
	return err == nil && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator))
}

func loadOrCreateSSHHostSignerIn(directory, name string) (ssh.Signer, error) {
	path := deviceKeyPath(directory, name, "key")
	privateKey, err := readSSHHostPrivateKey(path)
	if err == nil {
		return ssh.NewSignerFromKey(privateKey)
	}
	if !errors.Is(err, os.ErrNotExist) {
		return nil, err
	}

	_, generated, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate SSH host key: %w", err)
	}
	if err = publishDeviceKey(directory, path, generated.Seed()); errors.Is(err, os.ErrExist) {
		privateKey, err = readSSHHostPrivateKey(path)
		if err != nil {
			return nil, err
		}
		return ssh.NewSignerFromKey(privateKey)
	}
	if err != nil {
		return nil, err
	}
	return ssh.NewSignerFromKey(generated)
}

// publishDeviceKey writes a private key that only the owner can read. The file
// appears whole or not at all; one that another caller wrote first stays, and
// the error is os.ErrExist.
func publishDeviceKey(directory, path string, content []byte) error {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return fmt.Errorf("create device key directory: %w", err)
	}
	file, err := os.CreateTemp(directory, ".device-key-*")
	if err != nil {
		return fmt.Errorf("create temporary device key: %w", err)
	}
	temporaryPath := file.Name()
	defer func() { _ = os.Remove(temporaryPath) }()

	if _, err = file.Write(content); err != nil {
		_ = file.Close()
		return fmt.Errorf("write device key: %w", err)
	}
	if err = file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync device key: %w", err)
	}
	if err = file.Close(); err != nil {
		return fmt.Errorf("close device key: %w", err)
	}
	if err = os.Link(temporaryPath, path); err != nil {
		return fmt.Errorf("publish device key: %w", err)
	}
	return nil
}

func readSSHHostPrivateKey(path string) (ed25519.PrivateKey, error) {
	encoded, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(encoded) != ed25519.SeedSize {
		return nil, fmt.Errorf("invalid SSH host key length in %q", path)
	}
	return ed25519.NewKeyFromSeed(encoded), nil
}
