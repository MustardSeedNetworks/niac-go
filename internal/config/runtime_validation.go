package config

import (
	"errors"
	"os"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
)

// ErrSSHPasswordUnavailable indicates that an enabled SSH service cannot load its password.
var ErrSSHPasswordUnavailable = errors.New("SSH password environment variable is not set")

// ValidateRuntimeRequirements checks external prerequisites needed to start a configuration.
func ValidateRuntimeRequirements(cfg *Config) error {
	for _, segment := range cfg.NormalizedSegments() {
		for index := range segment.Devices {
			device := &segment.Devices[index]
			if device.SSHConfig == nil || !device.SSHConfig.Enabled || device.SSHConfig.PasswordEnv == "" {
				continue
			}
			if password, found := os.LookupEnv(device.SSHConfig.PasswordEnv); !found || password == "" {
				return i18n.FoundSSHPasswordUnset.Err(ErrSSHPasswordUnavailable,
					apierr.Values{"device": device.Name, "name": device.SSHConfig.PasswordEnv})
			}
		}
	}
	return nil
}

// ValidateDeviceManagementRequirements checks management syntax and external prerequisites.
func ValidateDeviceManagementRequirements(device *Device) error {
	validator := NewValidator("")
	validator.validateSSH(device, "device")
	validator.validateSyslog(device, "device")
	validator.validateFlowExport(device, "device")
	if validation := validator.errors; validation.HasErrors() {
		return validation
	}
	cfg := &Config{Devices: []Device{*device}}
	if err := cfg.checkCredentialsPresent(); err != nil {
		return err
	}
	return ValidateRuntimeRequirements(cfg)
}
