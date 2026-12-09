import { render, screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import type { NetworkInterface } from '../../api/types';
import '../../i18n';
import { InterfacePicker } from './InterfacePicker';

const base = { description: '', addresses: [], approved: [], present: true, up: true, link: true };
const interfaces: NetworkInterface[] = [
  { ...base, name: 'feth0', approved: [{ interface: 'feth0', mode: 'direct' }] },
  {
    ...base,
    name: 'en16',
    approved: [{ interface: 'en16', mode: 'access', accessVlan: 200 }],
    present: false,
  },
  { ...base, name: 'en0' },
  { ...base, name: 'en1', link: false },
];

describe('InterfacePicker', () => {
  it('labels each interface with its approval and state', () => {
    render(
      <InterfacePicker
        interfaces={interfaces}
        loading={false}
        value=""
        onChange={vi.fn()}
        canApprove
      />,
    );

    expect(screen.getByTestId('interface-feth0')).toHaveTextContent('feth0 — approved (direct)');
    expect(screen.getByTestId('interface-en16')).toHaveTextContent(
      'en16 — approved (access:200), not found on this host',
    );
    expect(screen.getByTestId('interface-en0')).toHaveTextContent(
      'en0 — not approved yet, asks at start',
    );
    expect(screen.getByTestId('interface-en1')).toHaveTextContent('en1 — no link');
  });

  it.each([
    ['en0', 'An administrator is asked to allow it when starting'],
    ['en16', 'does not exist on this host'],
    ['en1', 'Bring it up and connect it'],
  ])('tells the operator what to do about %s', (name, want) => {
    render(
      <InterfacePicker
        interfaces={interfaces}
        loading={false}
        value={name}
        onChange={vi.fn()}
        canApprove
      />,
    );

    expect(screen.getByTestId('runtime-interface-hint')).toHaveTextContent(want);
  });

  it('tells an operator an unapproved interface needs an administrator', () => {
    render(
      <InterfacePicker
        interfaces={interfaces}
        loading={false}
        value="en0"
        onChange={vi.fn()}
        canApprove={false}
      />,
    );

    expect(screen.getByTestId('interface-en0')).toHaveTextContent(
      'en0 — needs administrator approval',
    );
    expect(screen.getByTestId('runtime-interface-hint')).toHaveTextContent(
      'only an administrator can allow NIAC to send simulated traffic on it',
    );
  });

  it('has nothing to add for an approved interface that is up', () => {
    render(
      <InterfacePicker
        interfaces={interfaces}
        loading={false}
        value="feth0"
        onChange={vi.fn()}
        canApprove
      />,
    );

    expect(screen.queryByTestId('runtime-interface-hint')).toBeNull();
  });
});
