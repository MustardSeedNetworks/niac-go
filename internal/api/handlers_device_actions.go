package api

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

const deviceActionIDBytes = 16

type deviceActionRequest struct {
	Device string `json:"device"`
	Action string `json:"action"`
}

// handleDeviceAction runs one operation against one device, now, the way the
// fault routes arm one condition. Before this existed the only caller of
// Stack.ExecuteDeviceAction was the behavior timeline runner, so a reboot or a
// spanning-tree topology change could be scheduled and waited for but never
// triggered by hand -- two problems from the NetAlly cross-reference that every
// other problem's screen could not reach.
func (s *Server) handleDeviceAction(w http.ResponseWriter, r *http.Request) {
	s.configMu.RLock()
	stack := s.cfg.Stack
	s.configMu.RUnlock()

	if stack == nil {
		writeAPIError(w, r, errNoSimulation)
		return
	}

	var request deviceActionRequest
	if !decodeJSONStrict(w, r, &request, MaxRequestBodySize) {
		return
	}
	if request.Device == "" || request.Action == "" {
		writeAPIError(w, r, invalid("The device action request is incomplete.",
			"Name both the device and the action to run.",
			missingDetails(request)...))
		return
	}

	// Each request is a fresh intent, so it carries a fresh identity. The
	// store's identity map exists to keep a replayed timeline phase from
	// firing twice, not to collapse two deliberate operator actions into one.
	id, err := newDeviceActionID()
	if err != nil {
		writeAPIError(w, r, internalFault(err, "The device action could not be started."))
		return
	}

	if err = stack.ExecuteDeviceAction(
		request.Device, devicestate.DeviceActionType(request.Action), id,
	); err != nil {
		writeAPIError(w, r, deviceActionRefusal(err, request))
		return
	}

	resolver().WriteJSON(w, r, http.StatusOK, map[string]string{
		"device": request.Device, "action": request.Action, "status": "executed",
	})
}

func missingDetails(request deviceActionRequest) []apierr.Detail {
	var details []apierr.Detail
	if request.Device == "" {
		details = append(details, apierr.Detail{Field: "device", Reason: "is required"})
	}
	if request.Action == "" {
		details = append(details, apierr.Detail{Field: "action", Reason: "is required"})
	}
	return details
}

func deviceActionRefusal(err error, request deviceActionRequest) *apierr.Error {
	switch {
	case errors.Is(err, devicestate.ErrDeviceActionInvalid):
		return apierr.Wrap(err, apierr.InvalidInput,
			"Action "+request.Action+" is not one NIAC can run on a device.",
			"Pick an action from the list on the Error Injection page.").WithField("action")
	case errors.Is(err, protocols.ErrDeviceActionUnobservable):
		// The device cannot publish the effect, so running it would report
		// success while nothing anywhere changed.
		return apierr.Wrap(err, apierr.Conflict,
			"Device "+request.Device+" cannot show the effect of "+request.Action+", so it was not run.",
			"Pick a device the Error Injection page lists as a target for this action.")
	case errors.Is(err, devicestate.ErrDeviceActionLimit):
		return apierr.Wrap(err, apierr.RateLimited,
			"Too many device actions have run recently.",
			"Wait a moment, then run the action again.")
	default:
		return apierr.Wrap(err, apierr.NotFound,
			"Device "+request.Device+" does not exist in the running simulation.",
			"Pick a device from the list on the Error Injection page.").WithField("device")
	}
}

func newDeviceActionID() (string, error) {
	var bytes [deviceActionIDBytes]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", err
	}

	return hex.EncodeToString(bytes[:]), nil
}
