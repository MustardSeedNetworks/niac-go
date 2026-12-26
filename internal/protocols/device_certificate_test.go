package protocols

import (
	"bytes"
	"crypto/x509"
	"net"
	"os"
	"runtime"
	"strings"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

func TestDeviceCertificatePersistsPerDevice(t *testing.T) {
	directory := t.TempDir()
	named := func(name string) *config.Device {
		return &config.Device{Name: name, MACAddress: net.HardwareAddr{2, 0, 0, 0, 0, 1}}
	}
	leafOf := func(device *config.Device) *x509.Certificate {
		t.Helper()
		certificate, err := loadOrCreateDeviceCertificateIn(directory, device)
		if err != nil {
			t.Fatal(err)
		}
		return certificate.Leaf
	}
	leaf := func(name string) *x509.Certificate { return leafOf(named(name)) }
	first := leaf("edge-1")
	if !bytes.Equal(first.Raw, leaf("edge-1").Raw) {
		t.Error("the certificate changed for the same device")
	}
	if bytes.Equal(first.Raw, leaf("edge-2").Raw) {
		t.Error("two devices share a certificate")
	}
	namesake := named("edge-1")
	namesake.MACAddress = net.HardwareAddr{2, 0, 0, 0, 0, 2}
	if bytes.Equal(first.Raw, leafOf(namesake).Raw) || !bytes.Equal(first.Raw, leaf("edge-1").Raw) {
		t.Error("two devices of the same name share a certificate, or one replaced the other's")
	}
	if first.Subject.CommonName != "edge-1" || first.CheckSignature(
		first.SignatureAlgorithm, first.RawTBSCertificate, first.Signature) != nil {
		t.Errorf("subject %v is not self-signed for edge-1", first.Subject)
	}
	info, err := os.Stat(deviceKeyPath(directory, deviceKeyName(named("edge-1")), "pem"))
	if err != nil {
		t.Fatal(err)
	}
	if mode := info.Mode().Perm(); runtime.GOOS != "windows" && mode != 0o600 {
		t.Errorf("the key can be read with mode %o", mode)
	}
	long := strings.Repeat("ñ", maxCommonName+10)
	if got := leaf(long).Subject.CommonName; got != strings.Repeat("ñ", maxCommonName) {
		t.Errorf("common name of a long name = %q", got)
	}
}

func TestDamagedDeviceCertificateIsKept(t *testing.T) {
	directory, device := t.TempDir(), &config.Device{Name: "edge-1"}
	path := deviceKeyPath(directory, deviceKeyName(device), "pem")
	const damaged = "-----BEGIN SECRET-----\nAAAA\n-----END SECRET-----\n"
	if err := os.WriteFile(path, []byte(damaged), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := loadOrCreateDeviceCertificateIn(directory, device)
	if err == nil || !strings.Contains(err.Error(), "delete it") || strings.Contains(err.Error(), "SECRET") {
		t.Errorf("error = %v; it names the file and nothing in it", err)
	}
	if content, readErr := os.ReadFile(path); readErr != nil || string(content) != damaged {
		t.Errorf("the damaged file was replaced: %q, %v", content, readErr)
	}
}
