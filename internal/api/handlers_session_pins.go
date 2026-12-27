package api

import (
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"
)

// ErrAttachmentPoolRequired means the session's attachment is not a port pool,
// so there is no port to pin a client to.
var ErrAttachmentPoolRequired = errors.New("the session's attachment is not a port pool")

// ErrAttachmentPortOccupied means another client is plugged into the port a
// re-pin names. A move never unplugs someone else.
var ErrAttachmentPortOccupied = errors.New("another client is plugged into that port")

// ErrAttachmentPortShut means the port a re-pin names is administratively shut,
// so a client moved there would get no link.
var ErrAttachmentPortShut = errors.New("that port is administratively shut")

// AttachmentPin moves one observed client to one port of the session's
// attachment pool.
type AttachmentPin struct {
	MAC       string `json:"mac"`
	Device    string `json:"device"`
	Interface string `json:"interface"`
}

// handleSessionPins re-pins a client on the running session. Only that client
// moves; the session, its binding and every other client stay as they are.
func (s *Server) handleSessionPins(w http.ResponseWriter, r *http.Request, session sessionRuntime) {
	allowSlowResponse(w)
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		methodNotAllowed(w, r)
		return
	}
	if s.daemon == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	var req AttachmentPin
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}
	mac, err := net.ParseMAC(req.MAC)
	if err != nil || len(mac) != 6 {
		writeAPIError(w, r, apierr.Invalid("mac", "The client MAC address is not a 48-bit address.",
			"Send the MAC as six hex pairs, for example 00:c0:17:aa:bb:cc."))
		return
	}
	pin := AttachmentPin{
		MAC:       mac.String(),
		Device:    strings.TrimSpace(req.Device),
		Interface: strings.TrimSpace(req.Interface),
	}
	if pin.Device == "" || pin.Interface == "" {
		writeAPIError(w, r, apierr.Invalid("port", "A re-pin needs the device and the interface to move the client to.",
			"Name the switch and its port, for example device MED-ACC-SW01 and interface Gi1/0/20."))
		return
	}
	if err = s.daemon.PinAttachmentClient(session.id, pin); err != nil {
		if errors.Is(err, ErrAttachmentPoolRequired) {
			writeAPIError(w, r, apierr.Wrap(err, apierr.Conflict,
				"Scenario "+session.id+" does not attach through a port pool, so there is no port to pin "+
					pin.MAC+" to.",
				"Pin clients only on a scenario whose attachment is a port pool."))
			return
		}
		if errors.Is(err, ErrAttachmentPortOccupied) {
			writeAPIError(w, r, apierr.Wrap(err, apierr.Conflict,
				"Another client is already plugged into "+pin.Interface+" on "+pin.Device+", so "+pin.MAC+
					" cannot move there.",
				"Pin the client to a free port, or move the client on that port first."))
			return
		}
		if errors.Is(err, ErrAttachmentPortShut) {
			writeAPIError(w, r, apierr.Wrap(err, apierr.Conflict,
				pin.Interface+" on "+pin.Device+" is administratively shut, so "+pin.MAC+" would get no link there.",
				"Bring the port up in the scenario, or pin the client to another port."))
			return
		}
		s.handleSimulationStartError(w, r, err)
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, pin)
}
