package scenario

import "slices"

// IsSparePort reports whether an interface name is in a switch's spare port
// block, which is where the port sits and not how it is described.
func IsSparePort(name string) bool {
	return slices.ContainsFunc([]string{"GigabitEthernet1/0/", "TenGigabitEthernet1/0/"}, func(prefix string) bool {
		return slices.Contains(sparePortNames(prefix), name)
	})
}
