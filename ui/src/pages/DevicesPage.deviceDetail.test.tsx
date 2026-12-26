// This isolated component fixture represents an authenticated operator.
vi.mock('../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
}));

/**
 * DevicesPage.deviceDetail.test.tsx — the list + detail behaviour.
 *
 * The defect these cover is that selection used to mean nothing: the device
 * list and the YAML editor were two cards that did not talk to each other, so
 * the only way to change one device was to find it by eye in the whole config.
 * Selecting a device now opens that device's own block, and saving splices it
 * back into the config — which is still the only thing the daemon accepts.
 */
import { act, fireEvent, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { MemoryDataRouter } from '../test/MemoryDataRouter';
import { renderWithResources as render } from '../test/renderWithResources';
import '../i18n';
import { ApiError } from '../api/errors';
import { POLL_INTERVALS } from '../constants/polling';
import { DevicesPage } from './DevicesPage';

const CONFIG = `# operator's note, must survive an edit
devices:
  - name: api-router
    type: router
    ips:
      - "10.10.0.1"

  - name: core-switch
    type: switch
`;

const configDocument = {
  content: CONFIG,
  path: '/tmp/config.yaml',
  modifiedAt: '2026-01-01T00:00:00Z',
  sizeBytes: CONFIG.length,
  revision: 'opened',
};
const updateConfig = vi.fn();
const updateDevice = vi.fn();
const fetchConfig = vi.fn();

vi.mock('../contexts/AppContext', () => ({
  useAppContext: () => ({ sessionId: 'test-session' }),
}));

vi.mock('../api/client', () => ({
  fetchDevices: () =>
    Promise.resolve([
      { name: 'api-router', type: 'router', ips: ['10.10.0.1'], protocols: ['snmp'] },
      { name: 'core-switch', type: 'switch', ips: [], protocols: [] },
    ]),
  fetchConfig: () => fetchConfig(),
  updateConfig: (...args: unknown[]) => updateConfig(...args),
  updateDevice: (...args: unknown[]) => updateDevice(...args),
}));
vi.mock('../api/library-client', () => ({
  fetchLibraryWalks: () => Promise.resolve([]),
}));

vi.mock('../components/config/YamlEditor', () => ({
  YamlEditor: ({ value, onChange }: { value: string; onChange?: (v: string) => void }) => (
    <textarea
      aria-label="yaml-editor-stub"
      value={value}
      onChange={(e) => onChange?.(e.target.value)}
    />
  ),
}));

function renderPage() {
  return render(
    <MemoryDataRouter>
      <DevicesPage />
    </MemoryDataRouter>,
  );
}

const editor = () => screen.getByLabelText('yaml-editor-stub') as HTMLTextAreaElement;

describe('DevicesPage — device detail', () => {
  beforeEach(() => {
    fetchConfig.mockReset();
    fetchConfig.mockResolvedValue(configDocument);
    updateConfig.mockReset();
    updateDevice.mockReset();
    updateDevice.mockResolvedValue({ success: true });
    updateConfig.mockResolvedValue(configDocument);
  });
  afterEach(() => vi.useRealTimers());

  it.each([
    new Error('Config poll failed'),
    new ApiError('Config poll failed', 500, 'config_read_failed'),
  ])('keeps dirty edits and their navigation dialog accessible after %s', async (error) => {
    vi.useFakeTimers();
    await Promise.resolve(
      act(async () => {
        renderPage();
      }),
    );
    await vi.waitFor(() => expect(screen.getByTestId('device-select-api-router')).toBeVisible());
    fireEvent.click(screen.getByTestId('device-select-api-router'));
    const edited = 'name: api-router\ntype: firewall\n';
    fireEvent.change(editor(), { target: { value: edited } });
    fetchConfig.mockRejectedValue(error);
    await Promise.resolve(
      act(async () => {
        await vi.advanceTimersByTimeAsync(POLL_INTERVALS.verySlow);
      }),
    );
    expect(editor().value).toBe(edited);
    expect(screen.getByRole('alert')).toHaveTextContent('Config poll failed');
    fireEvent.click(screen.getByTestId('device-select-core-switch'));
    expect(screen.getByRole('dialog', { name: 'Unsaved changes' })).toBeInTheDocument();
    fireEvent.click(screen.getByTestId('unsaved-cancel'));
    expect(editor().value).toBe(edited);
  });

  it('shows the idle prompt, not an error, when no scenario is loaded', async () => {
    fetchConfig.mockRejectedValue(new ApiError('No simulation is running.', 422, 'precondition'));
    renderPage();
    expect(await screen.findByText(/No simulation is running/)).toBeVisible();
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
  });

  it('surfaces a real config read failure instead of the idle prompt', async () => {
    fetchConfig.mockRejectedValue(
      new ApiError('Failed to read configuration', 500, 'config_read_failed'),
    );
    renderPage();
    expect(await screen.findByText('Failed to read configuration')).toBeVisible();
    expect(screen.queryByText(/No simulation is running/)).not.toBeInTheDocument();
  });

  it('opens with the whole config, because nothing is selected yet', async () => {
    renderPage();
    await waitFor(() => expect(editor().value).toContain('devices:'));
    expect(editor().value).toContain('core-switch');
  });

  it('shows only the selected device once one is chosen', async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByTestId('device-select-api-router');

    await user.click(screen.getByTestId('device-select-api-router'));

    await waitFor(() => expect(editor().value).toContain('name: api-router'));
    expect(editor().value).not.toContain('core-switch');
    expect(editor().value).not.toContain('devices:');
  });

  it('sends only the edited device to the device route, never the whole config', async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByTestId('device-select-api-router');
    await user.click(screen.getByTestId('device-select-api-router'));
    await waitFor(() => expect(editor().value).toContain('name: api-router'));

    await user.clear(editor());
    await user.type(editor(), 'name: api-router{enter}type: firewall');
    await user.click(screen.getByRole('button', { name: /save|reload|guardar/i }));

    // #2173: a per-device edit goes to the device route, which stays at
    // read-write. It must NOT be spliced into the whole document and sent to
    // PUT /api/v1/config, which now replaces the topology and needs admin.
    await waitFor(() => expect(updateDevice).toHaveBeenCalledTimes(1));
    const [hostname, rawYaml] = updateDevice.mock.calls[0] as [string, string];
    expect(hostname).toBe('api-router');
    expect(rawYaml).toContain('name: api-router');
    expect(rawYaml).toContain('type: firewall');
    expect(rawYaml).not.toContain('10.10.0.1');
    // Only this device's block leaves the browser: no sibling, no whole file.
    expect(rawYaml).not.toContain('core-switch');
    expect(updateConfig).not.toHaveBeenCalled();
  });

  it('refuses a fragment that does not parse, instead of writing it to the config', async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByTestId('device-select-api-router');
    await user.click(screen.getByTestId('device-select-api-router'));
    await waitFor(() => expect(editor().value).toContain('name: api-router'));

    await user.clear(editor());
    await user.type(editor(), 'name: [[unclosed');
    await user.click(screen.getByRole('button', { name: /save|reload|guardar/i }));

    expect(updateConfig).not.toHaveBeenCalled();
  });

  it('refuses a fragment with no name, which would orphan the device', async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByTestId('device-select-api-router');
    await user.click(screen.getByTestId('device-select-api-router'));
    await waitFor(() => expect(editor().value).toContain('name: api-router'));

    await user.clear(editor());
    await user.type(editor(), 'type: firewall');
    await user.click(screen.getByRole('button', { name: /save|reload|guardar/i }));

    expect(updateConfig).not.toHaveBeenCalled();
  });

  it('returns to the whole config when the selection is cleared', async () => {
    const user = userEvent.setup();
    renderPage();
    await screen.findByTestId('device-select-api-router');
    await user.click(screen.getByTestId('device-select-api-router'));
    await waitFor(() => expect(editor().value).toContain('name: api-router'));

    await user.click(screen.getByTestId('edit-whole-config'));

    await waitFor(() => expect(editor().value).toContain('devices:'));
    expect(editor().value).toContain('core-switch');
  });

  // The pane edits a block of the whole file, so the file's revision moves when
  // any device changes. Only a change to this device refuses the edit.
  it.each([
    { change: 'another device', from: 'type: switch', saves: ['opened', 'theirs'] },
    { change: 'the same device', from: '10.10.0.1', saves: ['opened'] },
  ])('a save after someone changed $change', async ({ from, saves }) => {
    const user = userEvent.setup();
    renderPage();
    await user.click(await screen.findByTestId('device-select-api-router'));
    await waitFor(() => expect(editor().value).toContain('name: api-router'));
    const edited = 'name: api-router\ntype: firewall\n';
    fireEvent.change(editor(), { target: { value: edited } });
    fetchConfig.mockResolvedValue({
      ...configDocument,
      content: CONFIG.replace(from, from === '10.10.0.1' ? '10.10.0.9' : 'type: hub'),
      revision: 'theirs',
    });
    updateDevice.mockImplementation((_name, _yaml, revision) =>
      revision === 'theirs'
        ? Promise.resolve({})
        : Promise.reject(new ApiError('Someone else changed it', 409, 'conflict')),
    );

    await user.click(screen.getByRole('button', { name: /save|reload|guardar/i }));

    await waitFor(() => expect(updateDevice.mock.calls.map((call) => call[2])).toEqual(saves));
    if (saves.length === 1) {
      expect(await screen.findByText('Someone else changed it')).toBeInTheDocument();
      expect(editor().value).toBe(edited);
    }
  });

  it('goes on from the saved device when the configuration cannot be read back', async () => {
    const user = userEvent.setup();
    updateDevice.mockResolvedValue({ revision: 'kept' });
    renderPage();
    await user.click(await screen.findByTestId('device-select-api-router'));
    await waitFor(() => expect(editor().value).toContain('name: api-router'));
    const save = () => user.click(screen.getByRole('button', { name: /save|reload|guardar/i }));
    fireEvent.change(editor(), { target: { value: 'name: api-router\ntype: firewall\n' } });
    const reads = fetchConfig.mock.calls.length;
    let failRead: (error: Error) => void = () => undefined;
    fetchConfig.mockReturnValue(
      new Promise((_resolve, reject) => {
        failRead = reject;
      }),
    );

    await save();

    await waitFor(() => expect(fetchConfig.mock.calls.length).toBeGreaterThan(reads));
    expect(editor().value).toBe('name: api-router\ntype: firewall\n');
    fireEvent.change(editor(), { target: { value: 'name: api-router\ntype: hub\n' } });
    await act(async () => failRead(new Error('daemon unreachable')));
    expect(await screen.findByText('daemon unreachable')).toBeInTheDocument();
    expect(editor().value).toBe('name: api-router\ntype: hub\n');
    await save();
    await waitFor(() => expect(updateDevice).toHaveBeenCalledTimes(2));
    expect(updateDevice.mock.lastCall?.[2]).toBe('kept');
  });

  it.each(['cancel', 'discard', 'save', 'failed-save'])(
    'guards device switching: %s',
    async (choice) => {
      const user = userEvent.setup();
      renderPage();
      await user.click(await screen.findByTestId('device-select-api-router'));
      await waitFor(() => expect(editor().value).toContain('name: api-router'));
      const edited = 'name: api-router\ntype: firewall\n';
      fireEvent.change(editor(), { target: { value: edited } });
      await user.click(screen.getByTestId('device-select-core-switch'));
      expect(await screen.findByRole('dialog', { name: 'Unsaved changes' })).toBeInTheDocument();
      if (choice === 'failed-save') updateDevice.mockRejectedValueOnce(new Error('Save refused'));
      await user.click(screen.getByTestId(`unsaved-${choice === 'failed-save' ? 'save' : choice}`));
      if (choice === 'cancel' || choice === 'failed-save') {
        expect(editor().value).toBe(edited);
        expect(screen.queryByRole('dialog')).toBe(
          choice === 'cancel' ? null : screen.getByRole('dialog'),
        );
      } else {
        await waitFor(() => expect(editor().value).toContain('name: core-switch'));
        expect(updateDevice).toHaveBeenCalledTimes(choice === 'save' ? 1 : 0);
      }
    },
  );
});
