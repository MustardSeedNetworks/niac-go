import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { NetworkInterface } from '../../api/api-response-types';
import { interfaceReadiness } from './interfaceReadiness';

const fetchInterfaces = vi.hoisted(() => vi.fn());
const approveAttachment = vi.hoisted(() => vi.fn());
vi.mock('../../api/client', () => ({ fetchInterfaces, approveAttachment }));

const nic = (name: string, over: Partial<NetworkInterface> = {}): NetworkInterface => ({
  name,
  description: '',
  addresses: [],
  approved: [],
  present: true,
  up: true,
  link: true,
  kind: 'wired',
  ...over,
});
const readiness = interfaceReadiness({ title: (name) => `Traffic on ${name}`, detail: 'Why.' });
const load = async (...interfaces: NetworkInterface[]) => {
  fetchInterfaces.mockResolvedValue({ interfaces });
  const { ready, items } = await readiness.load(new AbortController().signal);
  return { ready, items: items.map(({ id, state }) => `${id}:${state}`) };
};

beforeEach(() => approveAttachment.mockReset());

describe('interfaceReadiness', () => {
  it('offers every connected interface until one is approved', async () => {
    expect(
      await load(
        nic('lo', { kind: 'loopback' }),
        nic('eth0'),
        nic('eth1'),
        nic('eth2', { link: false }),
      ),
    ).toEqual({ ready: false, items: ['interface-eth0:approve', 'interface-eth1:approve'] });
  });

  it('offers the unconnected ones when no other is there', async () => {
    expect((await load(nic('eth0', { link: false }))).items).toEqual(['interface-eth0:approve']);
  });

  it('is ready once one is approved, or when the host has none', async () => {
    const approved = nic('eth1', { approved: [{ interface: 'eth1', mode: 'direct' }] });
    expect(await load(nic('eth0'), approved)).toEqual({
      ready: true,
      items: ['interface-eth1:ready'],
    });
    expect(await load(nic('lo', { kind: 'loopback' }))).toEqual({ ready: true, items: [] });
  });

  it('approves the interface the item names, and nothing else', async () => {
    fetchInterfaces.mockResolvedValue({ interfaces: [nic('Ethernet 2')] });
    const signal = new AbortController().signal;
    const { items } = await readiness.load(signal);
    const route = items[0]?.action?.route ?? '';
    await readiness.approve({ route }, 'the password', signal);
    expect(approveAttachment).toHaveBeenCalledWith(
      { interface: 'Ethernet 2', mode: 'direct' },
      'the password',
    );
    await expect(readiness.approve({ route: '/other' }, 'x', signal)).rejects.toThrow();
  });
});
