package api

import (
	"net/http"
	"slices"

	"github.com/MustardSeedNetworks/foundation/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/api/auth"
)

// AttachmentPolicy is one approved physical binding: from --attachment-policy
// flags, the policy file, or an administrator's approval through the API. It
// is also the body of that approval.
//
// The wire shape is named for the request it approves, not for the compiled
// binding it produces: a caller reads a policy to fill in SimulationRequest's
// interface / attachmentMode / accessVlan, so those are the names it carries.
type AttachmentPolicy struct {
	Interface string `json:"interface"`
	Mode      string `json:"mode"`
	// AccessVLAN is the one approved VLAN in access mode. Direct mode carries
	// no VLAN and a trunk's approved set is AllowedVLANs, so both leave it 0.
	AccessVLAN uint16 `json:"accessVlan,omitempty"`
	// AllowedVLANs is the trunk's approved tag set; empty in every other mode.
	AllowedVLANs []uint16 `json:"allowedVlans,omitempty"`
}

// AttachmentApproval is an administrator's request to approve one binding.
// Replace lets the approval replace what it contradicts in the policy file
// (attachpolicy.Transition): without it a contradiction is a conflict.
type AttachmentApproval struct {
	AttachmentPolicy

	Replace bool `json:"replace,omitempty"`
}

// AttachmentChange swaps one approval for another on the same interface.
type AttachmentChange struct {
	From AttachmentPolicy `json:"from"`
	To   AttachmentPolicy `json:"to"`
}

// ApprovedAttachment is one approval as the list reports it. FromFlag marks
// one from the daemon's --attachment-policy flags, which only the daemon's
// command line can change.
type ApprovedAttachment struct {
	AttachmentPolicy

	FromFlag bool `json:"fromFlag,omitempty"`
}

// AttachmentApprovalResponse is the approved set after an approval, and the
// approvals it replaced.
type AttachmentApprovalResponse struct {
	Policies []ApprovedAttachment `json:"policies"`
	Replaced []string             `json:"replaced"`
}

// AttachmentPoliciesResponse lists every binding the operator approved.
type AttachmentPoliciesResponse struct {
	Policies []ApprovedAttachment `json:"policies"`
}

// SimulationAttachments names the logical attachments a prepared configuration
// declares, so a caller offers the operator the scenario's own names instead of
// guessing one. Routed distinguishes a scenario with no attachments from a flat
// one, which has no binding to choose at all.
type SimulationAttachments struct {
	Routed      bool     `json:"routed"`
	Attachments []string `json:"attachments"`
}

// handleAttachmentPolicies publishes the approved physical bindings (GET),
// records an administrator's approval of one more (POST), changes one to
// another mode (PUT) and withdraws one (DELETE). Without the list a client has
// to guess a mode and a VLAN, and a guess that happens to match is
// indistinguishable from one the operator sanctioned. The route admits the
// writes only for admin scope, a valid CSRF token and a step-up; the daemon
// checks the interface against the host's own and persists the change.
func (s *Server) handleAttachmentPolicies(w http.ResponseWriter, r *http.Request) {
	if s.daemon == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	switch r.Method {
	case http.MethodPost:
		s.approveAttachment(w, r)
	case http.MethodPut:
		s.changeAttachment(w, r)
	case http.MethodDelete:
		s.removeAttachment(w, r)
	default:
		resolver().WriteJSON(w, r, http.StatusOK, AttachmentPoliciesResponse{Policies: s.approvedAttachments()})
	}
}

func (s *Server) approveAttachment(w http.ResponseWriter, r *http.Request) {
	var req AttachmentApproval
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}
	replaced, err := s.daemon.ApproveAttachment(req)
	if err != nil {
		if _, ok := apierr.As(err); ok {
			writeAPIError(w, r, daemonFailure(err))
			return
		}
		writeAPIError(w, r, daemonFailure(internalFault(err, "The daemon could not record the approval.")))
		return
	}
	s.logger.InfoContext(r.Context(), "Interface approved for simulated traffic",
		"event", "attachment.approved", "user", attachmentActor(r), "interface", req.Interface,
		"mode", req.Mode, "accessVlan", req.AccessVLAN, "allowedVlans", req.AllowedVLANs, "replaced", replaced)
	if replaced == nil {
		replaced = []string{}
	}
	resolver().WriteJSON(w, r, http.StatusOK,
		AttachmentApprovalResponse{Policies: s.approvedAttachments(), Replaced: replaced})
}

func (s *Server) changeAttachment(w http.ResponseWriter, r *http.Request) {
	var req AttachmentChange
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}
	replaced, err := s.daemon.ChangeAttachment(req)
	if err != nil {
		writeAttachmentEditError(w, r, err, "The daemon could not change the approval.")
		return
	}
	s.logger.InfoContext(r.Context(), "Interface approval changed",
		"event", "attachment.changed", "user", attachmentActor(r), "interface", req.To.Interface,
		"mode", req.To.Mode, "accessVlan", req.To.AccessVLAN, "allowedVlans", req.To.AllowedVLANs, "replaced", replaced)
	resolver().WriteJSON(w, r, http.StatusOK,
		AttachmentApprovalResponse{Policies: s.approvedAttachments(), Replaced: replaced})
}

func (s *Server) removeAttachment(w http.ResponseWriter, r *http.Request) {
	var req AttachmentPolicy
	if !decodeJSONStrict(w, r, &req, MaxRequestBodySize) {
		return
	}
	if err := s.daemon.RemoveAttachment(req); err != nil {
		writeAttachmentEditError(w, r, err, "The daemon could not remove the approval.")
		return
	}
	s.logger.InfoContext(r.Context(), "Interface approval removed",
		"event", "attachment.removed", "user", attachmentActor(r), "interface", req.Interface,
		"mode", req.Mode, "accessVlan", req.AccessVLAN, "allowedVlans", req.AllowedVLANs)
	resolver().WriteJSON(w, r, http.StatusOK,
		AttachmentApprovalResponse{Policies: s.approvedAttachments(), Replaced: []string{}})
}

// writeAttachmentEditError answers a refused edit with the daemon's own
// apierr, or an internal fault naming what failed.
func writeAttachmentEditError(w http.ResponseWriter, r *http.Request, err error, what string) {
	if _, ok := apierr.As(err); ok {
		writeAPIError(w, r, daemonFailure(err))
		return
	}
	writeAPIError(w, r, daemonFailure(internalFault(err, what)))
}

// attachmentActor names who made an approval change, for the audit event.
func attachmentActor(r *http.Request) string {
	if user := auth.UserFromContext(r.Context()); user != "" {
		return user
	}
	return "api-token"
}

// attachmentPolicies is the daemon's approved bindings in wire form; none
// without a daemon.
func (s *Server) attachmentPolicies() []AttachmentPolicy {
	approved := s.approvedAttachments()
	out := make([]AttachmentPolicy, len(approved))
	for i, policy := range approved {
		out[i] = policy.AttachmentPolicy
	}
	return out
}

// approvedAttachments is the daemon's approved bindings with each one's
// source, for the list an administrator manages.
func (s *Server) approvedAttachments() []ApprovedAttachment {
	if s.daemon == nil {
		return []ApprovedAttachment{}
	}
	policies := s.daemon.AttachmentPolicies()
	flags := s.daemon.AttachmentPolicyFlags()
	out := make([]ApprovedAttachment, 0, len(policies))
	for _, policy := range policies {
		fromFlag := false
		for _, flag := range flags {
			if flag.Interface == policy.Interface && flag.Mode == policy.Mode &&
				flag.AccessVLAN == policy.AccessVLAN && slices.Equal(flag.AllowedVLANs, policy.AllowedVLANs) {
				fromFlag = true
				break
			}
		}
		out = append(out, ApprovedAttachment{
			Interface:    policy.Interface,
			Mode:         string(policy.Mode),
			AccessVLAN:   policy.AccessVLAN,
			AllowedVLANs: policy.AllowedVLANs,
			FromFlag:     fromFlag,
		})
	}
	return out
}

// handleSimulationAttachments answers which logical attachments the prepared
// configuration declares. It changes no runtime state; it takes a body because
// the configuration is identified the same way a start identifies it.
func (s *Server) handleSimulationAttachments(w http.ResponseWriter, r *http.Request) {
	allowSlowResponse(w)
	if s.daemon == nil {
		writeAPIError(w, r, errDaemonRequired)
		return
	}
	var req SimulationRequest
	if !decodeJSONStrict(w, r, &req, MaxScenarioRequestBodySize) {
		return
	}
	attachments, err := s.daemon.SimulationAttachments(req)
	if err != nil {
		if writeManagedConfigPathError(w, r, err) {
			return
		}
		writeAPIError(w, r, daemonFailure(apierr.Wrap(err, apierr.ConfigInvalid, "The configuration could not be read.",
			"Fix the problems listed, or pick another configuration from `niac list scenarios`.").
			WithDetails(preflightErrorDetails(err)...)))
		return
	}
	if attachments.Attachments == nil {
		attachments.Attachments = []string{}
	}
	resolver().WriteJSON(w, r, http.StatusOK, attachments)
}
