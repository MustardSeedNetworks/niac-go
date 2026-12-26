import { validBehaviorFault } from '../../api/behavior-fault-types';
import {
  type DraftBehaviorTimeline,
  validBehaviorActions,
} from '../../api/behavior-timeline-types';
import { validBehaviorRoams } from './behavior-roams';
import type { DraftTopologyModel } from './draft-topology';

export const validBehaviorTimelines = (timelines: DraftBehaviorTimeline[]) =>
  timelines.every(
    (timeline) =>
      timeline.name.trim() &&
      timeline.repeatCount >= 1 &&
      timeline.repeatCount <= 1000 &&
      timeline.startOffsetMs >= 0 &&
      timeline.phases.length > 0 &&
      timeline.phases.every(
        (phase) =>
          phase.name.trim() &&
          phase.startOffsetMs >= 0 &&
          phase.durationMs > 0 &&
          phase.traffic.length + phase.faults.length + phase.actions.length + phase.roams.length >
            0 &&
          phase.traffic.every(
            (action) =>
              action.device &&
              action.interface &&
              action.utilization >= 1 &&
              action.utilization <= 100,
          ) &&
          phase.faults.every(validBehaviorFault) &&
          validBehaviorActions(phase.actions),
      ),
  );

/** Whether the daemon would take the timelines for a scenario of this topology. */
export const behaviorsReady = (
  topology: DraftTopologyModel,
  timelines: DraftBehaviorTimeline[],
) => {
  const dhcpDevices = topology.devices
    .filter((device) => device.protocols.includes('DHCP'))
    .map((device) => device.name);
  return (
    validBehaviorTimelines(timelines) &&
    timelines.every((timeline) =>
      timeline.phases.every(
        (phase) =>
          phase.faults.every(
            (fault) => fault.type !== 'duplicate_dhcp_offer' || dhcpDevices.includes(fault.device),
          ) &&
          phase.actions.every((action) =>
            topology.deviceActions[action.device]?.includes(action.type),
          ) &&
          validBehaviorRoams(topology.wifi, phase.roams),
      ),
    )
  );
};
