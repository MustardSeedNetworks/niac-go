import type {
  AttachmentMode,
  AttachmentPolicy,
  SimulationPreflightReport,
} from '../../api/fabric-types';
import { bindingLabel } from '../simulation/InterfacePicker';

/**
 * Binding choices derived from the operator's approved policies for one host
 * interface. The daemon refuses any start outside them, so the picker offers
 * these instead of free input (AP-0).
 */
export interface BindingOptions {
  modes: AttachmentMode[];
  vlansByMode: Record<AttachmentMode, number[]>;
}

const emptyOptions = (): BindingOptions => ({
  modes: [],
  vlansByMode: { direct: [], access: [], trunk: [] },
});

/**
 * bindingOptions narrows the policy list to one interface. Modes keep the
 * operator's declared order so the picker reads the way the policy flags were
 * written. A trunk policy approves a VLAN set; every other mode approves one.
 */
export const bindingOptions = (
  policies: readonly AttachmentPolicy[],
  interfaceName: string,
): BindingOptions => {
  const options = emptyOptions();
  for (const policy of policies) {
    if (policy.interface !== interfaceName) continue;
    if (!options.modes.includes(policy.mode)) options.modes.push(policy.mode);
    const vlans = policy.mode === 'trunk' ? (policy.allowedVlans ?? []) : [policy.accessVlan ?? 0];
    for (const vlan of vlans) {
      if (vlan > 0 && !options.vlansByMode[policy.mode].includes(vlan)) {
        options.vlansByMode[policy.mode].push(vlan);
      }
    }
  }
  for (const mode of options.modes) {
    options.vlansByMode[mode].sort((a, b) => a - b);
  }
  return options;
};

/** Every mode a binding can take; the picker offers all of them (§30). */
export const ALL_MODES: readonly AttachmentMode[] = ['direct', 'access', 'trunk'];

/** Whether a policy approves this exact binding, as the daemon's check does. */
export const approvesBinding = (
  policies: readonly AttachmentPolicy[],
  interfaceName: string,
  mode: AttachmentMode,
  vlan: number,
): boolean =>
  policies.some((policy) => {
    if (policy.interface !== interfaceName || policy.mode !== mode) return false;
    if (mode === 'trunk') return (policy.allowedVlans ?? []).includes(vlan);
    if (mode === 'access') return policy.accessVlan === vlan;
    return true;
  });

/** The interface's approvals in the policy file's syntax: en10=access:200. */
export const interfaceApprovals = (
  policies: readonly AttachmentPolicy[],
  interfaceName: string,
): string[] =>
  policies
    .filter((policy) => policy.interface === interfaceName)
    .map((policy) => `${interfaceName}=${bindingLabel(policy)}`);

/** Preflight found nothing wrong except that the binding is not approved. */
export const onlyApprovalMissing = (report: SimulationPreflightReport): boolean => {
  const diagnostics = report.diagnostics ?? [];
  return (
    diagnostics.length > 0 &&
    diagnostics.every((diagnostic) => diagnostic.code === 'attachment_policy_denied')
  );
};
