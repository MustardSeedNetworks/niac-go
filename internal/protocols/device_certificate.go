package protocols

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
)

const (
	deviceCertificateDirectory = "device-certificates"
	deviceCertificateYears     = 10

	// X.520 allows a common name this long.
	maxCommonName = 64
)

// deviceCertificates finds the certificate of a device.
type deviceCertificates func(device *config.Device) (tls.Certificate, error)

// serverConfig is the device's end of a TLS connection. The certificate is
// looked up when a client connects.
func (c deviceCertificates) serverConfig(device *config.Device) *tls.Config {
	return &tls.Config{
		MinVersion: tls.VersionTLS12, SessionTicketsDisabled: true,
		GetCertificate: func(*tls.ClientHelloInfo) (*tls.Certificate, error) {
			certificate, err := c(device)
			if err != nil {
				slog.Error("A device has no TLS certificate", "device", device.Name, "error", err)
				return nil, err
			}
			return &certificate, nil
		},
	}
}

// loadOrCreateDeviceCertificate returns the certificate of a device's TLS
// services. It is kept as the SSH host key is, so a client that accepted it
// once sees the same one after a restart.
func loadOrCreateDeviceCertificate(device *config.Device) (tls.Certificate, error) {
	directory, err := deviceKeyDirectory(deviceCertificateDirectory)
	if err != nil {
		return tls.Certificate{}, err
	}
	return loadOrCreateDeviceCertificateIn(directory, device)
}

func loadOrCreateDeviceCertificateIn(directory string, device *config.Device) (tls.Certificate, error) {
	path := deviceKeyPath(directory, deviceKeyName(device), "pem")
	content, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		if content, err = newDeviceCertificate(device.Name, time.Now()); err != nil {
			return tls.Certificate{}, err
		}
		if err = publishDeviceKey(directory, path, content); errors.Is(err, os.ErrExist) {
			content, err = os.ReadFile(path)
		}
	}
	if err != nil {
		return tls.Certificate{}, fmt.Errorf("certificate of %s: %w", device.Name, err)
	}
	certificate, err := tls.X509KeyPair(content, content)
	if err != nil {
		// The cause is left out, because it can quote the file.
		return tls.Certificate{}, fmt.Errorf("%q is damaged; delete it to get a new certificate", path)
	}
	return certificate, nil
}

// newDeviceCertificate returns a key and a certificate that the device signed
// itself, as network gear does when it leaves the factory. Like there, only the
// common name says whose it is.
func newDeviceCertificate(deviceName string, now time.Time) ([]byte, error) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return nil, fmt.Errorf("generate key: %w", err)
	}
	name := []rune(deviceName)
	template := &x509.Certificate{
		Subject:   pkix.Name{CommonName: string(name[:min(len(name), maxCommonName)])},
		NotBefore: now.AddDate(0, 0, -1), NotAfter: now.AddDate(deviceCertificateYears, 0, 0),
		KeyUsage: x509.KeyUsageDigitalSignature, ExtKeyUsage: []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}
	certificate, err := x509.CreateCertificate(rand.Reader, template, template, key.Public(), key)
	if err != nil {
		return nil, fmt.Errorf("create certificate: %w", err)
	}
	private, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		return nil, fmt.Errorf("encode key: %w", err)
	}
	var content bytes.Buffer
	for _, block := range []*pem.Block{
		{Type: "PRIVATE KEY", Bytes: private}, {Type: "CERTIFICATE", Bytes: certificate},
	} {
		if err = pem.Encode(&content, block); err != nil {
			return nil, fmt.Errorf("encode certificate: %w", err)
		}
	}
	return content.Bytes(), nil
}
