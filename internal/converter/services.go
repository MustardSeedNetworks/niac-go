package converter

import (
	"fmt"
	"slices"
	"strings"

	"github.com/invopop/jsonschema"
)

// The services a device opens by naming them in `services`. Each has one TCP
// port; the services with settings of their own have a block instead.
const (
	ServiceHTTPS      = "https"
	ServiceIPP        = "ipp"
	ServiceLDAP       = "ldap"
	ServiceLDAPS      = "ldaps"
	ServiceMSSQL      = "mssql"
	ServiceMySQL      = "mysql"
	ServiceOPCUA      = "opcua"
	ServicePostgreSQL = "postgresql"
	ServiceRTSP       = "rtsp"
	ServiceSMB        = "smb"
)

// DeviceServices lists every name `services` takes.
func DeviceServices() []string {
	return []string{
		ServiceHTTPS, ServiceIPP, ServiceLDAP, ServiceLDAPS, ServiceMSSQL, ServiceMySQL,
		ServiceOPCUA, ServicePostgreSQL, ServiceRTSP, ServiceSMB,
	}
}

func validateServices(services []string) error {
	known := DeviceServices()
	for index, service := range services {
		if !slices.Contains(known, service) {
			return fmt.Errorf("services: %q is not a service; use %s", service, strings.Join(known, ", "))
		}
		if slices.Contains(services[:index], service) {
			return fmt.Errorf("services: %s is listed twice", service)
		}
	}
	return nil
}

// JSONSchemaExtend gives `services` its names, each at most once.
func (Device) JSONSchemaExtend(schema *jsonschema.Schema) {
	services, found := schema.Properties.Get("services")
	if !found {
		return
	}
	services.UniqueItems = true
	for _, name := range DeviceServices() {
		services.Items.Enum = append(services.Items.Enum, name)
	}
}
