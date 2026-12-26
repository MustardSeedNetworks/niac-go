import { act, renderHook, waitFor } from '@testing-library/react';
import { createContext, type ReactNode, useContext } from 'react';
import { createMemoryRouter, RouterProvider } from 'react-router';
import { expect, it, vi } from 'vitest';
import { ResourceProvider } from '../../contexts/ResourceProvider';
import { useDeviceEditor } from './useDeviceEditor';

vi.mock('../../api/client', () => ({
  fetchConfigDevice: (hostname: string) =>
    Promise.resolve({
      hostname,
      type: 'router',
      rawYaml: `name: ${hostname}\ntype: router\n`,
      revision: 'opened',
    }),
  fetchDeviceEditorSchema: () => Promise.resolve({ visibleSections: [] }),
}));
vi.mock('../../api/library-client', () => ({ fetchLibraryWalks: () => Promise.resolve([]) }));

const Page = createContext<ReactNode>(null);
const ShownPage = () => useContext(Page);

// One route serves every device, so the editor stays mounted from one to the next.
it('gives the edit up with the device when the next device is opened', async () => {
  const router = createMemoryRouter(
    [{ path: '/device-config/:hostname', element: <ShownPage /> }],
    { initialEntries: ['/device-config/first'] },
  );
  const { result } = renderHook(() => useDeviceEditor(), {
    wrapper: ({ children }) => (
      <ResourceProvider>
        <Page value={children}>
          <RouterProvider router={router} />
        </Page>
      </ResourceProvider>
    ),
  });
  await waitFor(() => expect(result.current.device.name).toBe('first'));
  act(() => result.current.updateField('type', 'switch'));

  act(() => void router.navigate('/device-config/second'));
  await waitFor(() => expect(result.current.pendingLeavePath).toBe('/device-config/second'));
  act(() => result.current.confirmLeave());

  await waitFor(() => expect(result.current.hostname).toBe('second'));
  await waitFor(() =>
    expect(result.current.device).toMatchObject({ name: 'second', type: 'router' }),
  );
  expect(result.current.isDirty).toBe(false);
});
