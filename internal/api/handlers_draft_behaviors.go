package api

import (
	"fmt"
	"net/http"
	"net/netip"
	"strings"
	"time"

	"github.com/MustardSeedNetworks/roots/pkg/apierr"

	"github.com/MustardSeedNetworks/niac-go/internal/config"
	"github.com/MustardSeedNetworks/niac-go/internal/devicestate"
	"github.com/MustardSeedNetworks/niac-go/internal/i18n"
	"github.com/MustardSeedNetworks/niac-go/internal/library"
)

type draftBehaviorsReplaceRequest struct {
	Timelines []draftBehaviorTimeline `json:"timelines"`
}

type draftBehaviorTimeline struct {
	Name          string               `json:"name"`
	StartOffsetMS int                  `json:"startOffsetMs"`
	RepeatCount   int                  `json:"repeatCount"`
	Phases        []draftBehaviorPhase `json:"phases"`
}

type draftBehaviorPhase struct {
	Name          string                 `json:"name"`
	StartOffsetMS int                    `json:"startOffsetMs"`
	DurationMS    int                    `json:"durationMs"`
	Reset         bool                   `json:"reset"`
	Traffic       []draftBehaviorTraffic `json:"traffic"`
	Faults        []draftBehaviorFault   `json:"faults"`
	Actions       []draftBehaviorAction  `json:"actions"`
	Roams         []draftBehaviorRoam    `json:"roams"`
}

type draftBehaviorRoam struct {
	Station    string                `json:"station"`
	From       string                `json:"from"`
	To         string                `json:"to"`
	Cause      devicestate.RoamCause `json:"cause"`
	TxPowerDBM int                   `json:"txPowerDbm"`
}

type draftBehaviorAction struct {
	Device string                       `json:"device"`
	Type   devicestate.DeviceActionType `json:"type"`
}

type draftBehaviorTraffic struct {
	Device      string `json:"device"`
	Interface   string `json:"interface"`
	Utilization int    `json:"utilization"`
}

type draftBehaviorFault struct {
	Device     string  `json:"device"`
	Interface  string  `json:"interface"`
	Type       string  `json:"type"`
	Value      *int    `json:"value"`
	Address    *string `json:"address"`
	PrefixBits *int    `json:"prefixBits"`
}

func (s *Server) handleLibraryDraftBehaviorsReplace(
	w http.ResponseWriter,
	r *http.Request,
	name string,
) {
	revision, ok := requireIfMatch(w, r, "draft")
	if !ok {
		return
	}
	var request draftBehaviorsReplaceRequest
	if !decodeRechecked(w, r, &request, MaxRequestBodySize) {
		return
	}
	if problem, found := request.faultProblem(); found {
		writeAPIError(w, r, i18n.RefusedDraftFaultInvalid.Refuse(apierr.InvalidInput, nil).
			WithDetails(problem))
		return
	}
	draft, err := s.library.ReadDraft(name)
	if err != nil {
		s.writeDraftStoreError(w, r, i18n.RefusedDraftNotRead, name, err)
		return
	}
	if draft.Revision != revision {
		s.writeDraftStoreError(w, r, i18n.RefusedDraftNotSaved, name, library.ErrRevisionMismatch)
		return
	}
	cfg, err := s.loadCallerScenario([]byte(draft.Content), s.unsavedScenarioDir())
	if err != nil {
		writeAPIError(w, r, errDraftConfigInvalid(err))
		return
	}
	cfg.BehaviorTimelines = behaviorTimelinesFromRequest(request.Timelines)
	content, err := config.MarshalConfigYAMLIn(cfg, s.unsavedScenarioDir())
	if err != nil {
		writeAPIError(w, r, fault(err, i18n.RefusedDraftNotWritten, nil))
		return
	}
	if !s.validateDraftContent(w, r, string(content)) {
		return
	}
	updated, err := s.library.ReplaceDraft(name, revision, string(content))
	if err != nil {
		s.writeDraftStoreError(w, r, i18n.RefusedDraftNotSaved, name, err)
		return
	}
	s.writeDraft(w, r, http.StatusOK, updated)
}

func behaviorTimelinesFromRequest(authored []draftBehaviorTimeline) []config.BehaviorTimeline {
	result := make([]config.BehaviorTimeline, len(authored))
	for timelineIndex, timeline := range authored {
		result[timelineIndex] = config.BehaviorTimeline{
			Name: timeline.Name, StartOffset: time.Duration(timeline.StartOffsetMS) * time.Millisecond,
			RepeatCount: timeline.RepeatCount, Phases: make([]config.BehaviorPhase, len(timeline.Phases)),
		}
		for phaseIndex, phase := range timeline.Phases {
			result[timelineIndex].Phases[phaseIndex] = config.BehaviorPhase{
				Name: phase.Name, StartOffset: time.Duration(phase.StartOffsetMS) * time.Millisecond,
				Duration: time.Duration(phase.DurationMS) * time.Millisecond, Reset: phase.Reset,
				Traffic: behaviorTrafficFromRequest(phase.Traffic),
				Faults:  behaviorFaultsFromRequest(phase.Faults),
				Actions: behaviorActionsFromRequest(phase.Actions),
				Roams:   behaviorRoamsFromRequest(phase.Roams),
			}
		}
	}
	return result
}

func behaviorActionsFromRequest(authored []draftBehaviorAction) []config.BehaviorAction {
	result := make([]config.BehaviorAction, len(authored))
	for index, action := range authored {
		result[index] = config.BehaviorAction{Device: action.Device, Type: action.Type}
	}
	return result
}

func behaviorRoamsFromRequest(authored []draftBehaviorRoam) []config.BehaviorRoam {
	result := make([]config.BehaviorRoam, len(authored))
	for index, roam := range authored {
		result[index] = config.BehaviorRoam{
			Station: roam.Station, From: roam.From, To: roam.To, Cause: roam.Cause, TxPowerDBM: roam.TxPowerDBM,
		}
	}
	return result
}

func behaviorTrafficFromRequest(authored []draftBehaviorTraffic) []config.BehaviorTraffic {
	result := make([]config.BehaviorTraffic, len(authored))
	for index, action := range authored {
		result[index] = config.BehaviorTraffic{
			Device: action.Device, Interface: action.Interface, Utilization: action.Utilization,
		}
	}
	return result
}

func behaviorFaultsFromRequest(authored []draftBehaviorFault) []config.BehaviorFault {
	result := make([]config.BehaviorFault, len(authored))
	for index, action := range authored {
		result[index] = config.BehaviorFault{
			Device: action.Device, Interface: action.Interface, Type: action.Type,
		}
		if action.Value != nil {
			result[index].Value = *action.Value
		}
		if action.Address != nil {
			result[index].Address = netip.MustParseAddr(*action.Address)
		}
		if action.PrefixBits != nil {
			result[index].PrefixBits = *action.PrefixBits
		}
	}
	return result
}

func (request draftBehaviorsReplaceRequest) faultProblem() (apierr.Detail, bool) {
	for i, timeline := range request.Timelines {
		for j, phase := range timeline.Phases {
			for k, fault := range phase.Faults {
				if problem, found := fault.problem(); found {
					at := fmt.Sprintf("timelines[%d].phases[%d].faults[%d]", i, j, k)
					problem.Field = strings.TrimSuffix(at+"."+problem.Field, ".")
					return problem, true
				}
			}
		}
	}
	return apierr.Detail{}, false
}

func (fault draftBehaviorFault) problem() (apierr.Detail, bool) {
	if fault.Type == string(devicestate.FaultBadMask) {
		return validateMaskPayload(fault.PrefixBits, fault.Value, fault.Address)
	}
	if fault.PrefixBits != nil {
		return apierr.Detail{Reason: "prefixBits requires a mask fault"}, true
	}
	return validateFaultPayload(
		fault.Type == string(devicestate.FaultDuplicateDHCPOffer) || fault.Type == string(devicestate.FaultDuplicateIP),
		fault.Value, fault.Address,
	)
}
