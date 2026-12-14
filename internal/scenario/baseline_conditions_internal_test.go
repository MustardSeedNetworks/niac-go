package scenario

import "testing"

// fullVolume mirrors SEED's high-disk rule row for row: the volume types it
// judges, the threshold inclusive, and the rows it leaves out.
func TestStorageRowFullVolumeFollowsSEEDsHighDiskRule(t *testing.T) {
	const (
		fixedDisk   = "1.3.6.1.2.1.25.2.1.4"
		ramDisk     = "1.3.6.1.2.1.25.2.1.8"
		flash       = "1.3.6.1.2.1.25.2.1.9"
		networkDisk = "1.3.6.1.2.1.25.2.1.10"
		ram         = "1.3.6.1.2.1.25.2.1.2"
		virtual     = "1.3.6.1.2.1.25.2.1.3"
		other       = "1.3.6.1.2.1.25.2.1.1"
		removable   = "1.3.6.1.2.1.25.2.1.5"
	)
	for _, tc := range []struct {
		name       string
		typeOID    string
		size, used int64
		want       bool
	}{
		{"fixed disk at the threshold", fixedDisk, 100, 85, true},
		{"fixed disk just under", fixedDisk, 10000, 8499, false},
		{"fixed disk full", fixedDisk, 196576, 174219, true},
		{"RAM disk", ramDisk, 100, 90, true},
		{"flash", flash, 100, 90, true},
		{"network disk", networkDisk, 100, 90, true},
		{"RAM is memory, not a volume", ram, 100, 99, false},
		{"virtual memory is memory", virtual, 100, 99, false},
		{"other rows are kernel accounting", other, 100, 100, false},
		{"removable media reads full by design", removable, 100, 100, false},
		{"no size", fixedDisk, 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			row := storageRow{typeOID: tc.typeOID, size: tc.size, used: tc.used}
			if got := row.fullVolume(); got != tc.want {
				t.Errorf("fullVolume(%s %d/%d) = %v, want %v", tc.typeOID, tc.used, tc.size, got, tc.want)
			}
		})
	}
}
