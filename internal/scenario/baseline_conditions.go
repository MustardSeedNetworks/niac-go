package scenario

import (
	"cmp"
	"fmt"
	"maps"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/packwalks"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols/snmp"
)

// SEED's high-disk rule: the ID its anomaly catalog gives it, the hrStorage
// types it judges as volumes, and the used share it fires at (seed
// internal/polling/snmp/anomaly, storageDef and highPercent). Like the
// collector names, neither repository imports the other, so this is a
// written-down contract: a change to SEED's rule that is not made here leaves
// the manifest declaring conditions SEED no longer raises, or missing ones it
// does.
const (
	RuleHighDisk       = "snmp-high-disk"
	HighStoragePercent = 85
)

const (
	hrStorageEntry       = "1.3.6.1.2.1.25.2.3.1."
	hrStorageTypeColumn  = "2"
	hrStorageDescrColumn = "3"
	hrStorageSizeColumn  = "5"
	hrStorageUsedColumn  = "6"

	hrStorageFixedDisk   = "1.3.6.1.2.1.25.2.1.4"
	hrStorageRAMDisk     = "1.3.6.1.2.1.25.2.1.8"
	hrStorageFlashMemory = "1.3.6.1.2.1.25.2.1.9"
	hrStorageNetworkDisk = "1.3.6.1.2.1.25.2.1.10"
)

// BaselineCondition is a reading a pack serves from its first poll, with no
// fault injected, that a consumer's rule must report: the rule, the device,
// and the hrStorage row it is about. It comes from the real recording a
// walk-backed device replays, so it is the platform's own state, kept rather
// than edited out.
type BaselineCondition struct {
	Rule         string `json:"rule"`
	Device       string `json:"device"`
	StorageIndex int    `json:"storageIndex"`
	StorageDescr string `json:"storageDescr"`
}

// buildBaselineConditions reads every hrStorage row the shipped walks give a
// pack's SNMP agents and declares each volume at or past SEED's threshold.
// An empty list is a claim too: the baseline must raise nothing.
func buildBaselineConditions(runtime *config.Config, links baselineLinks) ([]BaselineCondition, error) {
	conditions := []BaselineCondition{}
	rowsByWalk := make(map[string][]storageRow)
	for i := range runtime.Devices {
		device := &runtime.Devices[i]
		walk := filepath.Base(device.SNMPConfig.WalkFile)
		if device.SNMPConfig.WalkFile == "" || !packwalks.Has(walk) ||
			(!config.SNMPv2Enabled(device.SNMPConfig) && !config.SNMPv3Enabled(device.SNMPv3Config)) {
			continue
		}
		if links.silent(device) {
			continue
		}
		rows, read := rowsByWalk[walk]
		if !read {
			var err error
			if rows, err = walkStorageRows(walk); err != nil {
				return nil, err
			}
			rowsByWalk[walk] = rows
		}
		for _, row := range rows {
			if row.fullVolume() {
				conditions = append(conditions, BaselineCondition{
					Rule: RuleHighDisk, Device: device.Name, StorageIndex: row.index, StorageDescr: row.descr,
				})
			}
		}
	}
	slices.SortFunc(conditions, func(a, b BaselineCondition) int {
		return cmp.Or(cmp.Compare(a.Device, b.Device), cmp.Compare(a.StorageIndex, b.StorageIndex))
	})
	return conditions, nil
}

type storageRow struct {
	index      int
	typeOID    string
	descr      string
	size, used int64
}

// fullVolume reports whether SEED's high-disk rule fires on the row. SEED
// judges fixed disks, RAM disks, flash and network disks as volumes a device
// writes to; RAM and virtual memory fall under its memory rule, and removable
// media and "other" rows under none. The allocation unit scales size and used
// alike, so the share needs neither.
func (r storageRow) fullVolume() bool {
	switch r.typeOID {
	case hrStorageFixedDisk, hrStorageRAMDisk, hrStorageFlashMemory, hrStorageNetworkDisk:
		return r.size > 0 && r.used*100 >= r.size*HighStoragePercent
	default:
		return false
	}
}

// walkStorageRows reads the hrStorage rows of a shipped walk, in index order.
func walkStorageRows(walk string) ([]storageRow, error) {
	content, err := packwalks.Content(walk)
	if err != nil {
		return nil, err
	}
	entries, err := snmp.ParseWalkContent(content)
	if err != nil {
		return nil, fmt.Errorf("parse %s: %w", walk, err)
	}
	rows := make(map[int]*storageRow)
	for _, entry := range entries {
		rest, inTable := strings.CutPrefix(strings.TrimPrefix(entry.OID, "."), hrStorageEntry)
		column, index, found := strings.Cut(rest, ".")
		if !inTable || !found {
			continue
		}
		n, convErr := strconv.Atoi(index)
		if convErr != nil {
			return nil, fmt.Errorf("%s: hrStorage index %q: %w", walk, index, convErr)
		}
		row := rows[n]
		if row == nil {
			row = &storageRow{index: n}
			rows[n] = row
		}
		value := fmt.Sprint(entry.Value)
		switch column {
		case hrStorageTypeColumn:
			row.typeOID = strings.TrimPrefix(value, ".")
		case hrStorageDescrColumn:
			row.descr = value
		case hrStorageSizeColumn:
			row.size, err = strconv.ParseInt(value, 10, 64)
		case hrStorageUsedColumn:
			row.used, err = strconv.ParseInt(value, 10, 64)
		}
		if err != nil {
			return nil, fmt.Errorf("%s: hrStorage %s.%s: %w", walk, column, index, err)
		}
	}
	out := make([]storageRow, 0, len(rows))
	for _, index := range slices.Sorted(maps.Keys(rows)) {
		out = append(out, *rows[index])
	}
	return out, nil
}
