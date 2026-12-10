/**
 * DeviceListHeader.test.tsx — Device Library -> Running Devices cross-link
 * (naming-collision resolution, PR 2a).
 *
 * The Device Library (`/device-config`) previously had no way back to the
 * read-only Running Devices view (`/devices`). Pins the "Running devices"
 * action navigating there, and the one Export menu.
 */
import { fireEvent, render, screen } from '@testing-library/react';
import { afterEach, describe, expect, it, vi } from 'vitest';
import '../../i18n';
import { DeviceListHeader } from './DeviceListHeader';

const mockNavigate = vi.fn();
vi.mock('react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('react-router')>();
  return {
    ...actual,
    useNavigate: () => mockNavigate,
  };
});

const exports = vi.hoisted(() => ({
  exportDevicesAsYAML: vi.fn(),
  exportDevicesAsJSON: vi.fn(),
  exportDevicesAsCSV: vi.fn(),
}));
vi.mock('../../utils/export', () => exports);

afterEach(() => {
  vi.clearAllMocks();
});

describe('DeviceListHeader', () => {
  it('navigates to /devices when "Running devices" is clicked', () => {
    render(
      <DeviceListHeader deviceCount={0} filteredDevices={[]} loading={false} onRefresh={vi.fn()} />,
    );

    fireEvent.click(screen.getByTestId('view-running-state'));
    expect(mockNavigate).toHaveBeenCalledWith('/devices');
  });

  it('offers YAML, JSON and CSV from the one Export menu', () => {
    const devices = [{ name: 'r1' }] as unknown as Parameters<
      typeof DeviceListHeader
    >[0]['filteredDevices'];
    render(
      <DeviceListHeader
        deviceCount={1}
        filteredDevices={devices}
        loading={false}
        onRefresh={vi.fn()}
      />,
    );

    const menu = screen.getByTestId('device-export-menu');
    fireEvent.click(menu);
    expect(menu).toHaveAttribute('aria-expanded', 'true');
    fireEvent.click(screen.getByRole('button', { name: 'YAML (loads into NIAC)' }));
    expect(exports.exportDevicesAsYAML).toHaveBeenCalledWith(devices);
    expect(menu).toHaveAttribute('aria-expanded', 'false');
    expect(screen.queryByRole('button', { name: 'Download YAML' })).not.toBeInTheDocument();
  });
});
