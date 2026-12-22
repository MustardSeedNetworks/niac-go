import type { ReadinessCapability } from '@mustardseednetworks/auth-ui/setup';
import { approveAttachment, fetchInterfaces } from '../../api/client';

const APPROVAL_ROUTE = '/api/v1/attachment-policies';

interface InterfaceReadinessCopy {
  title: (name: string) => string;
  detail: string;
}

/**
 * NIAC's host readiness in first-run setup: an interface approved for simulated
 * traffic. A fresh install approves none, so without one the first simulation
 * is refused. The operator picks which, because a simulation answers on the
 * network that interface is on. The approval is untagged (direct); VLANs are a
 * choice for Settings > Interfaces.
 */
export function interfaceReadiness(copy: InterfaceReadinessCopy): ReadinessCapability {
  return {
    async load() {
      const present = (await fetchInterfaces()).interfaces.filter(
        (iface) => iface.present && iface.kind !== 'loopback',
      );
      const item = (name: string) => ({
        id: `interface-${name}`,
        title: copy.title(name),
        detail: copy.detail,
      });
      const approved = present.filter((iface) => iface.approved.length > 0);
      if (approved.length > 0 || present.length === 0) {
        return {
          ready: true,
          items: approved.map(({ name }) => ({ ...item(name), state: 'ready' })),
        };
      }
      // Hosts list many interfaces with nothing plugged in; offer those only
      // when no other is there.
      const linked = present.filter((iface) => iface.up && iface.link);
      return {
        ready: false,
        items: (linked.length > 0 ? linked : present).map(({ name }) => ({
          ...item(name),
          state: 'approve',
          action: { route: `${APPROVAL_ROUTE}?interface=${encodeURIComponent(name)}` },
        })),
      };
    },
    async approve(target, password) {
      const [route, query] = (target.route ?? '').split('?');
      const name = new URLSearchParams(query).get('interface');
      if (route !== APPROVAL_ROUTE || name === null) {
        throw new Error('NIAC has no such readiness approval.');
      }
      await approveAttachment({ interface: name, mode: 'direct' }, password);
    },
  };
}
