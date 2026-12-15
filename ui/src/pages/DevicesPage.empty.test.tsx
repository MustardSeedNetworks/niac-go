/**
 * DevicesPage.empty.test.tsx — a daemon that returns no devices for the running
 * session renders the device table's empty state, after actually asking that
 * session for its devices.
 */
import { screen } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { MemoryDataRouter } from '../test/MemoryDataRouter';
import { renderWithResources as render } from '../test/renderWithResources';
import '../i18n';
import { DevicesPage } from './DevicesPage';

const fetchDevices = vi.fn(() => Promise.resolve([]));

vi.mock('../contexts/AppContext', () => ({
  useAppContext: () => ({ sessionId: 'empty-scenario' }),
}));

vi.mock('../api/client', () => ({
  fetchDevices: () => fetchDevices(),
  fetchConfig: () =>
    Promise.resolve({
      content: 'devices: []',
      path: '/tmp/config.yaml',
      modifiedAt: '2026-01-01T00:00:00Z',
      sizeBytes: 12,
    }),
  updateConfig: vi.fn(),
}));
vi.mock('../api/library-client', () => ({ fetchLibraryWalks: () => Promise.resolve([]) }));
vi.mock('../components/config/YamlEditor', () => ({ YamlEditor: () => null }));

describe('DevicesPage with no devices', () => {
  it('renders the empty state once the session reports none', async () => {
    render(
      <MemoryDataRouter>
        <DevicesPage />
      </MemoryDataRouter>,
    );
    expect(await screen.findByTestId('device-table-empty')).toBeVisible();
    expect(fetchDevices).toHaveBeenCalled();
  });
});
