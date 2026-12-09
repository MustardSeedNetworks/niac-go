package api

import (
	"errors"
	"net/http"
	"net/netip"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/protocols"
)

// errorInjectionRequest represents a request to inject an error.
type errorInjectionRequest struct {
	Device     string  `json:"device"`
	Interface  string  `json:"interface"`
	ErrorType  string  `json:"errorType"`
	Value      *int    `json:"value,omitempty"`
	Address    *string `json:"address,omitempty"`
	PrefixBits *int    `json:"prefixBits,omitempty"`
}

// validate validates the error injection request fields.
func (req *errorInjectionRequest) validate(w http.ResponseWriter, r *http.Request) bool {
	message := req.validationMessage()
	if message == "" {
		return true
	}
	writeAPIError(w, r, invalid("The fault request is not valid.",
		"Fix the problem listed and send it again.", apierr.Detail{Reason: message}))
	return false
}

func (s *Server) handleErrors(w http.ResponseWriter, r *http.Request) {
	s.configMu.RLock()
	stack := s.cfg.Stack
	s.configMu.RUnlock()

	if stack == nil {
		writeAPIError(w, r, errNoSimulation)
		return
	}

	switch r.Method {
	case http.MethodGet:
		resolver().WriteJSON(w, r, http.StatusOK, map[string]any{
			"available_types": availableErrorTypes(),
			"active_errors": interfaceFaultResponse(
				stack.ActiveInterfaceFaults(),
				stack.ActiveInterfaceAddressFaults(),
				stack.ActiveInterfacePrefixFaults(),
			),
			"targets":                interfaceFaultTargetsResponse(stack.InterfaceFaultTargets()),
			"available_device_types": availableDeviceErrorTypes(),
			"active_device_errors":   deviceFaultResponse(stack.ActiveDeviceFaults()),
			"device_targets":         deviceFaultTargetsResponse(stack.DeviceFaultTargets()),
			"available_actions":      availableDeviceActions(),
			"action_targets":         deviceActionTargetsResponse(stack.DeviceActionTargets()),
			"info":                   "Fault injection updates SNMP interface counters",
		})
	case http.MethodPost, http.MethodPut:
		s.handleErrorInjection(w, r, stack)
	case http.MethodDelete:
		s.handleErrorClear(w, r, stack)
	default:
		w.Header().Set("Allow", "GET, POST, PUT, DELETE")
		methodNotAllowed(w, r)
	}
}

// handleErrorInjection handles POST/PUT requests to inject errors.
func (s *Server) handleErrorInjection(
	w http.ResponseWriter,
	r *http.Request,
	stack *protocols.Stack,
) {
	var req errorInjectionRequest
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}

	if !req.validate(w, r) {
		return
	}

	err := s.applyFaultRequest(&req, stack)
	if err != nil {
		writeInterfaceFaultError(w, r, err)
		return
	}

	response := map[string]any{
		"success":   true,
		"message":   "error injected successfully",
		"device":    req.Device,
		"interface": req.Interface,
		"errorType": req.ErrorType,
	}
	switch {
	case req.PrefixBits != nil:
		response["prefixBits"] = *req.PrefixBits
	case req.Address != nil:
		response["address"] = *req.Address
	default:
		response["value"] = *req.Value
	}
	resolver().WriteJSON(w, r, http.StatusOK, response)
}

// applyFaultRequest routes one injection onto the axis its error type names.
func (s *Server) applyFaultRequest(
	req *errorInjectionRequest, stack *protocols.Stack,
) error {
	if req.ErrorType == devicestate.FaultBadMask.Label() {
		return stack.SetInterfacePrefixFault(req.Device, devicestate.InterfacePrefixFault{
			Interface: req.Interface, Type: devicestate.FaultBadMask, PrefixBits: *req.PrefixBits,
		})
	}
	if req.ErrorType == devicestate.FaultDuplicateIP.Label() {
		return stack.SetInterfaceAddressFault(req.Device, devicestate.InterfaceAddressFault{
			Interface: req.Interface, Type: devicestate.FaultDuplicateIP, Address: netip.MustParseAddr(*req.Address),
		})
	}
	if req.deviceScoped() {
		faultType, err := parseDeviceFaultType(req.ErrorType)
		if err != nil {
			return err
		}
		if faultType == devicestate.FaultDuplicateDHCPOffer {
			return stack.SetDeviceAddressFault(req.Device, faultType, netip.MustParseAddr(*req.Address))
		}
		return stack.SetDeviceFault(req.Device, faultType, *req.Value)
	}
	faultType, err := parseInterfaceFaultType(req.ErrorType)
	if err != nil {
		return err
	}
	return stack.SetInterfaceFault(req.Device, req.Interface, faultType, *req.Value)
}

// handleErrorClear handles DELETE requests to clear errors.
func (s *Server) handleErrorClear(
	w http.ResponseWriter,
	r *http.Request,
	stack *protocols.Stack,
) {
	query := r.URL.Query()
	device := query.Get("device")
	iface := query.Get("interface")
	errorType := query.Get("errorType")

	switch {
	case device == "" && iface == "" && errorType == "":
		stack.ClearAllInterfaceFaults()
		stack.ClearAllDeviceFaults()
		resolver().WriteJSON(w, r, http.StatusOK, map[string]any{"success": true, "message": "all errors cleared"})
	case device != "" && iface == "":
		s.clearDeviceFaults(w, r, stack, device, errorType)
	case device != "" && iface != "":
		var err error
		switch errorType {
		case "":
			err = stack.ClearInterfaceFaults(device, iface)
		case devicestate.FaultDuplicateIP.Label():
			err = stack.ClearInterfaceAddressFault(device, iface, devicestate.FaultDuplicateIP)
		case devicestate.FaultBadMask.Label():
			err = stack.ClearInterfacePrefixFault(device, iface, devicestate.FaultBadMask)
		default:
			var faultType devicestate.FaultType
			faultType, err = parseInterfaceFaultType(errorType)
			if err == nil {
				err = stack.SetInterfaceFault(device, iface, faultType, 0)
			}
		}
		if err != nil {
			writeInterfaceFaultError(w, r, err)
			return
		}
		resolver().WriteJSON(
			w, r, http.StatusOK,
			map[string]any{
				"success":   true,
				"message":   "error cleared",
				"device":    device,
				"interface": iface,
				"errorType": errorType,
			},
		)
	default:
		writeAPIError(w, r, apierr.Invalid("device",
			"An interface can only be cleared together with its device.",
			"Add the device name to the request, or clear every fault by sending neither device nor interface."))
	}
}

// clearDeviceFaults clears the device-scoped axis for one device: every
// service fault, or one named type.
func (s *Server) clearDeviceFaults(
	w http.ResponseWriter,
	r *http.Request,
	stack *protocols.Stack,
	device, errorType string,
) {
	var err error
	if errorType == "" {
		err = stack.ClearDeviceFaults(device)
	} else {
		var faultType devicestate.DeviceFaultType
		faultType, err = parseDeviceFaultType(errorType)
		if err == nil {
			err = stack.ClearDeviceFault(device, faultType)
		}
	}
	if err != nil {
		writeInterfaceFaultError(w, r, err)
		return
	}
	resolver().WriteJSON(w, r, http.StatusOK, map[string]any{
		"success": true, "message": "error cleared",
		"device": device, "errorType": errorType,
	})
}

// faultRefusal says why a fault request was refused, in the terms an operator
// can act on. The sentinels come from the stack and the fault store; anything
// else is a fault inside the daemon.
func faultRefusal(err error) *apierr.Error {
	switch {
	case errors.Is(err, protocols.ErrFaultDeviceNotFound):
		return apierr.Wrap(err, apierr.NotFound,
			"The fault target is not a device in the running simulation.",
			"Pick a device from the list on the Error Injection page.")
	case errors.Is(err, protocols.ErrFaultDeviceAmbiguous):
		return apierr.Wrap(err, apierr.Conflict,
			"The fault target address belongs to more than one device.",
			"Target the device by name instead of by address.")
	case errors.Is(err, protocols.ErrFaultUnobservable):
		return apierr.Wrap(err, apierr.InvalidInput,
			"The target device has no SNMP interface counters, so a fault on it could not be seen.",
			"Pick a device that answers SNMP interface queries, such as a switch or router.").WithField("device")
	case errors.Is(err, protocols.ErrFaultNoPSEPort):
		return apierr.Wrap(err, apierr.InvalidInput,
			"PoE loss can only be armed on a synthesized PoE port, one whose POWER-ETHERNET-MIB row NIAC serves. "+
				"This port supplies no power, or its PSE table comes from a capture.",
			"Pick a port on a device configured with a PoE budget and no captured PSE table.").WithField("interface")
	case errors.Is(err, protocols.ErrFaultServiceAbsent):
		return apierr.Wrap(err, apierr.InvalidInput,
			"The target device does not run the service this fault would disrupt.",
			"Pick a device that runs the service; the Error Injection page lists the faults each device supports.").
			WithField("device")
	case errors.Is(err, protocols.ErrFaultConflictAbsent):
		return apierr.Wrap(err, apierr.InvalidInput,
			"The fault address must belong to an active peer on the target's segment.",
			"Use the address of a device in the same segment as the target.").WithField("address")
	case errors.Is(err, devicestate.ErrInterfaceNotFound):
		return apierr.Wrap(err, apierr.InvalidInput,
			"The target device has no interface with that name.",
			"Pick an interface from the list on the Error Injection page.").WithField("interface")
	case errors.Is(err, errInterfaceFaultTypeInvalid),
		errors.Is(err, devicestate.ErrDeviceFaultTypeInvalid),
		errors.Is(err, devicestate.ErrFaultTypeInvalid):
		return apierr.Wrap(err, apierr.InvalidInput,
			"The fault type is not one NIAC supports.",
			"Pick a type from the list on the Error Injection page.").WithField("errorType")
	case errors.Is(err, devicestate.ErrFaultValueInvalid):
		return apierr.Wrap(err, apierr.InvalidInput,
			"The fault value is outside the range its type accepts.",
			"Send a value between 0 and 100.").WithField("value")
	case errors.Is(err, devicestate.ErrFaultAddressInvalid):
		return apierr.Wrap(err, apierr.InvalidInput,
			"The fault address is not a unicast IPv4 address.",
			"Send an address such as 192.0.2.10.").WithField("address")
	}
	return internalFault(err, "The fault could not be applied.")
}

func writeInterfaceFaultError(w http.ResponseWriter, r *http.Request, err error) {
	writeAPIError(w, r, faultRefusal(err))
}
