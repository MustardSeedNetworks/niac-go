package config

import (
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/converter"
)

// ServiceLabel is how the device list names one of a device's services.
func ServiceLabel(service string) string {
	switch service {
	case converter.ServiceMySQL:
		return "MySQL"
	case converter.ServiceOPCUA:
		return "OPC UA"
	case converter.ServicePostgreSQL:
		return "PostgreSQL"
	default:
		return strings.ToUpper(service)
	}
}
