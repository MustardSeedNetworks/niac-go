package devicestate_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
)

// A client on the air is listed beside the modelled ones, without an address,
// and no saved state or checkpoint brings it back.
func TestOnAirStationsAreListedAndNeverSaved(t *testing.T) {
	store := newStationTestStore(t)
	if err := store.InstallStations([]devicestate.Station{testStation(stationMAC)}); err != nil {
		t.Fatal(err)
	}
	client := devicestate.Station{MAC: "02:C0:17:A4:03:6C", Radio: "Dot11Radio0"}
	if err := store.JoinOnAir(client); err != nil {
		t.Fatal(err)
	}
	both := []string{stationMAC, otherStationMAC}
	if got := stationMACs(store.Snapshot().Stations); !slices.Equal(got, both) {
		t.Errorf("listed = %v, want %v", got, both)
	}
	state := store.ExportState()
	if got := stationMACs(state.Stations); !slices.Equal(got, both[:1]) {
		t.Errorf("saved = %v, want the modelled one only", got)
	}
	resumed := newStationTestStore(t)
	if err := resumed.RestoreState(state); err != nil {
		t.Fatalf("a saved state with such a client's event is refused: %v", err)
	}

	modelled := devicestate.Station{MAC: stationMAC, Radio: "Dot11Radio0"}
	if err := store.JoinOnAir(modelled); !errors.Is(err, devicestate.ErrStationAssociated) {
		t.Errorf("a modelled client's address joined: %v", err)
	}
	if err := store.LeaveOnAir(
		stationMAC,
		devicestate.EventStationLeft,
	); !errors.Is(
		err,
		devicestate.ErrStationNotFound,
	) {
		t.Errorf("a modelled client left over the air: %v", err)
	}
	if err := store.LeaveOnAir(otherStationMAC, devicestate.EventStationLeft); err != nil {
		t.Fatal(err)
	}
	if got := stationMACs(store.Snapshot().Stations); !slices.Equal(got, both[:1]) {
		t.Errorf("after it left = %v", got)
	}
	events := store.Events()
	if last := events[len(events)-1]; last.Kind != devicestate.EventStationLeft || last.Target != otherStationMAC {
		t.Errorf("last event = %+v", last)
	}
}
