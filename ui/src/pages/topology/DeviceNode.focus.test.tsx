import type { DeviceNodeData } from '@mustardseednetworks/topology-map';
import {
  bubble,
  hover,
  installTooltipHarness,
  shown,
} from '@mustardseednetworks/ui-shared/test/tooltipTestUtils';
import { act, fireEvent, render, screen } from '@testing-library/react';
import { ReactFlowProvider } from '@xyflow/react';
import { I18nextProvider } from 'react-i18next';
import { describe, expect, it } from 'vitest';
import i18n from '../../i18n';
import { DeviceNode } from './DeviceNode';

installTooltipHarness();

const CORE: DeviceNodeData = {
  label: 'core-sw-01',
  type: 'switch',
  ips: ['10.44.0.2', '10.44.10.2', '10.44.20.2'],
  protocols: ['lldp', 'snmp', 'stp'],
};

const EDGE: DeviceNodeData = {
  label: 'edge-rtr-01',
  type: 'router',
  ips: ['10.44.0.1'],
  protocols: ['bgp'],
};

const expectedTooltip = (device: DeviceNodeData) =>
  [
    `${device.label} (${device.type})`,
    `IPs: ${device.ips?.join(', ')}`,
    `Protocols: ${device.protocols?.join(', ')}`,
  ].join('\n');

function renderNodes(...devices: DeviceNodeData[]) {
  return render(
    <I18nextProvider i18n={i18n}>
      <ReactFlowProvider>
        {devices.map((data) => (
          <DeviceNode key={data.label} id={data.label} data={data} />
        ))}
      </ReactFlowProvider>
    </I18nextProvider>,
  );
}

describe('DeviceNode — keyboard contract', () => {
  it('is one enabled, named tab stop that shows its details on focus and hides on Escape', () => {
    renderNodes(CORE);
    const node = screen.getByTestId('topology-device-node');

    expect(node.getAttribute('aria-label')).toBeTruthy();
    expect(node.tabIndex).toBeGreaterThanOrEqual(0);
    expect(node).toBeEnabled();

    act(() => node.focus());
    expect(node).toHaveFocus();
    expect(shown()).toBe(true);
    expect(node).toHaveAttribute('aria-describedby', bubble().id);
    expect(bubble().textContent).toBe(node.getAttribute('aria-label'));

    fireEvent.keyDown(document, { key: 'Escape' });
    expect(shown()).toBe(false);
    expect(node).toHaveFocus();
  });

  it('carries the full label, type, IPs and protocols, by value, on hover and in its name', () => {
    renderNodes(CORE, EDGE);
    for (const device of [CORE, EDGE]) {
      const node = screen.getByRole('button', { name: expectedTooltip(device) });
      hover(node);
      const bubbleId = node.getAttribute('aria-describedby') ?? '';
      expect(document.getElementById(bubbleId)?.textContent).toBe(expectedTooltip(device));
      expect(node).toHaveAttribute('aria-label', expectedTooltip(device));
    }
    // The card shows only a symbol and a name, so every IP must survive into the tooltip.
    const coreText = screen.getByRole('button', { name: expectedTooltip(CORE) }).ariaLabel;
    for (const ip of CORE.ips ?? []) {
      expect(coreText, `tooltip dropped ${ip}`).toContain(ip);
    }
  });
});
