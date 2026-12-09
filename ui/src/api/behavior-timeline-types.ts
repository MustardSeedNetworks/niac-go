import type { DraftBehaviorFault } from './behavior-fault-types';

export interface DraftBehaviorTraffic {
  device: string;
  interface: string;
  utilization: number;
}

export interface DraftBehaviorPhase {
  name: string;
  startOffsetMs: number;
  durationMs: number;
  reset: boolean;
  traffic: DraftBehaviorTraffic[];
  faults: DraftBehaviorFault[];
  actions: DraftBehaviorAction[];
  roams: DraftBehaviorRoam[];
}

export const roamCauses = ['radio_down', 'tx_power_drop'] as const;

export type RoamCause = (typeof roamCauses)[number];

export const isRoamCause = (cause: string): cause is RoamCause =>
  (roamCauses as readonly string[]).includes(cause);

// One station reassociating from one access point to another at phase entry.
// An empty cause is a plain roam. txPowerDbm stays 0 unless the cause is
// tx_power_drop: the daemon refuses a power without the drop that uses it.
export interface DraftBehaviorRoam {
  station: string;
  from: string;
  to: string;
  cause: RoamCause | '';
  txPowerDbm: number;
}

export interface DraftBehaviorTimeline {
  name: string;
  startOffsetMs: number;
  repeatCount: number;
  phases: DraftBehaviorPhase[];
}

export interface DraftBehaviorAction {
  device: string;
  type: 'reboot' | 'stp_topology_change';
}

export const isBehaviorActionType = (type: string): type is DraftBehaviorAction['type'] =>
  type === 'reboot' || type === 'stp_topology_change';

export const validBehaviorActions = (actions: DraftBehaviorAction[]) =>
  actions.every(
    (action, index) =>
      Boolean(action.device) &&
      isBehaviorActionType(action.type) &&
      !actions
        .slice(0, index)
        .some((other) => other.device === action.device && other.type === action.type),
  );
