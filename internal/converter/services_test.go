package converter

import (
	"strings"
	"testing"
)

func TestServicesNamesAreChecked(t *testing.T) {
	for services, want := range map[string]string{
		strings.Join(DeviceServices(), ", "): "",
		"telnet":                             `"telnet" is not a service; use https, ipp, ldap,`,
		"HTTPS":                              `"HTTPS" is not a service`,
		"https, smb, https":                  "https is listed twice",
	} {
		names := strings.Split(services, ", ")
		err := validateDeviceConfig(Device{Name: "a", MAC: "02:00:00:00:00:01", Services: names}, 0)
		if want == "" {
			if err != nil {
				t.Errorf("%s: %v", services, err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", services, err, want)
		}
	}
}
