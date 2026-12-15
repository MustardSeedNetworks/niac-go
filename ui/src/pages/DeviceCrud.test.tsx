/**
 * DeviceCrud.test.tsx — the Add Device contract: the button on the device list
 * routes to /device-config/new, and that route renders the editable form.
 */
import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { createMemoryRouter, RouterProvider } from 'react-router';
import { describe, expect, it, vi } from 'vitest';
import { renderWithResources as render } from '../test/renderWithResources';
import '../i18n';
import { DeviceEditorPage } from './DeviceEditorPage';
import { DeviceListPage } from './DeviceListPage';

vi.mock('../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
}));

vi.mock('../api/client', () => ({
  fetchConfigDevices: () =>
    Promise.resolve({ devices: [], totalCount: 0, configurationLoaded: true }),
  fetchConfigDevice: vi.fn(),
  fetchDeviceEditorSchema: () => Promise.resolve({ visibleSections: ['basic'] }),
  createDevice: vi.fn(),
  updateDevice: vi.fn(),
  deleteDevice: vi.fn(),
  deleteDevices: vi.fn(),
  cloneDevice: vi.fn(),
}));
vi.mock('../api/library-client', () => ({
  fetchLibraryWalks: () => Promise.resolve([]),
}));

function renderAt(path: string) {
  const router = createMemoryRouter(
    [
      { path: '/device-config', element: <DeviceListPage /> },
      { path: '/device-config/:hostname', element: <DeviceEditorPage /> },
    ],
    { initialEntries: [path] },
  );
  render(<RouterProvider router={router} />);
  return router;
}

describe('Device CRUD', () => {
  it('Add Device button routes to /device-config/new', async () => {
    const router = renderAt('/device-config');
    await userEvent.click(await screen.findByTestId('device-add'));
    await waitFor(() => expect(router.state.location.pathname).toBe('/device-config/new'));
  });

  it('/device-config/new renders text inputs', async () => {
    renderAt('/device-config/new');
    const inputs = await screen.findAllByRole('textbox');
    expect(inputs.length).toBeGreaterThan(0);
    expect(inputs[0]).toBeVisible();
  });
});
