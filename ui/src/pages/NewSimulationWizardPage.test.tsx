// This isolated component fixture represents an authenticated operator.
vi.mock('../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
  useScope: () => ({ isAdmin: true }),
}));

/**
 * NewSimulationWizardPage.test.tsx
 *
 * Covers draft-first authoring: the picked source is saved as a revisioned
 * draft, edits update that draft, and runtime does not start until the final
 * preflight succeeds.
 */
import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import type { ReactNode } from 'react';
import { Link } from 'react-router';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { fetchSimulationStatus } from '../api/client';
import { ApiError, NetworkError } from '../api/errors';
import type { ScenarioDraft } from '../api/library-client';
import type { ScenarioGenerateRequest } from '../api/scenario-client';
import type { LibraryNetwork, SimulationStatus } from '../api/types';
import { POLL_INTERVALS } from '../constants/polling';
import { AppProvider } from '../contexts/AppContext';
import { MemoryDataRouter } from '../test/MemoryDataRouter';
import '../i18n';
import { NewSimulationWizardPage } from './NewSimulationWizardPage';

const localStorageMock = (() => {
  let store: Record<string, string> = {};
  return {
    getItem: vi.fn((key: string) => store[key] ?? null),
    setItem: vi.fn((key: string, value: string) => {
      store[key] = value;
    }),
    removeItem: vi.fn((key: string) => {
      delete store[key];
    }),
    clear: vi.fn(() => {
      store = {};
    }),
    get length() {
      return Object.keys(store).length;
    },
    key: vi.fn((index: number) => Object.keys(store)[index] ?? null),
  };
})();
Object.defineProperty(globalThis, 'localStorage', { value: localStorageMock, writable: true });

const startSimulation = vi.fn<(payload: unknown) => Promise<SimulationStatus>>();
const preflightSimulation = vi.fn();
const fetchUsableInterfaces = vi.fn();
const fetchLibraryNetworks = vi.fn<() => Promise<LibraryNetwork[]>>();
const createScenarioDraft = vi.fn<(name: string, content: string) => Promise<ScenarioDraft>>();
const fetchLibraryNetworkContent = vi.fn<(name: string) => Promise<{ content: string }>>();
const deleteScenarioDraft = vi.fn<(name: string, revision: string) => Promise<void>>();
const replaceScenarioDraft =
  vi.fn<(name: string, revision: string, content: string) => Promise<ScenarioDraft>>();
const generateScenario =
  vi.fn<(request: ScenarioGenerateRequest) => Promise<{ content: string }>>();
// An empty start seeds no devices at all: the placeholder host it used to
// carry was indistinguishable from one the author had added.
const emptyDraftContent = 'devices: []\n';

vi.mock('../api/client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api/client')>();
  return {
    ...actual,
    // AppProvider's background polls — kept quiet/empty for this test.
    fetchSimulationStatus: vi
      .fn()
      .mockResolvedValue({ running: true, interface: 'lo0', deviceCount: 0 }),
    fetchStats: vi.fn(),
    fetchDevices: vi.fn().mockResolvedValue([]),
    fetchHistory: vi.fn(),
    fetchNeighbors: vi.fn(),
    fetchVersion: vi.fn(),
    fetchErrorTypes: vi.fn(),
    fetchInterfaces: vi.fn(),
    // Wizard-specific
    fetchUsableInterfaces: () => fetchUsableInterfaces(),
    startSimulation: (payload: unknown) => startSimulation(payload),
    preflightSimulation: (payload: unknown) => preflightSimulation(payload),
    // AP-0: the binding inputs read their choices from the daemon instead of
    // defaulting to a typed `tester` no generated scenario answers to.
    fetchAttachmentPolicies: () =>
      Promise.resolve({ policies: [{ interface: 'lo0', mode: 'access', accessVlan: 200 }] }),
    fetchSimulationAttachments: () =>
      Promise.resolve({ routed: true, attachments: ['cyberscope'] }),
  };
});

vi.mock('../api/library-client', () => ({
  fetchLibraryNetworks: () => fetchLibraryNetworks(),
  createScenarioDraft: (name: string, content: string) => createScenarioDraft(name, content),
  fetchLibraryNetworkContent: (name: string) => fetchLibraryNetworkContent(name),
  replaceScenarioDraft: (name: string, revision: string, content: string) =>
    replaceScenarioDraft(name, revision, content),
  deleteScenarioDraft: (name: string, revision: string) => deleteScenarioDraft(name, revision),
}));

vi.mock('../api/scenario-client', async (importOriginal) => {
  const actual = await importOriginal<typeof import('../api/scenario-client')>();
  return {
    ...actual,
    generateScenario: (request: ScenarioGenerateRequest) => generateScenario(request),
  };
});

vi.mock('../components/config/YamlEditor', () => ({
  YamlEditor: ({ value, onChange }: { value: string; onChange?: (value: string) => void }) => (
    <textarea
      data-testid="wizard-draft-editor"
      value={value}
      onChange={(event) => onChange?.(event.target.value)}
    />
  ),
}));

vi.mock('../components/wizard/DraftTopologyComposer', () => ({
  DraftTopologyComposer: ({ onBusyChange }: { onBusyChange: (busy: boolean) => void }) => (
    <div data-testid="wizard-topology-composer">
      <button type="button" onClick={() => onBusyChange(true)}>
        Begin topology mutation
      </button>
    </div>
  ),
}));

vi.mock('../components/wizard/ScenarioPackPicker', () => ({ ScenarioPackPicker: () => null }));

const wrapper = ({ children }: { children: ReactNode }) => (
  <MemoryDataRouter>
    <Link to="/devices">Leave wizard</Link>
    <AppProvider>{children}</AppProvider>
  </MemoryDataRouter>
);

function renderWizard() {
  return render(<NewSimulationWizardPage />, { wrapper });
}

async function openYamlEditor(user: ReturnType<typeof userEvent.setup>) {
  await user.click(await screen.findByRole('radio', { name: 'YAML' }));
  await waitFor(() => expect(screen.getByTestId('wizard-draft-editor')).toBeInTheDocument());
}

it('guards unsaved wizard edits when leaving through navigation', async () => {
  const user = userEvent.setup();
  await Promise.resolve(
    act(async () => {
      renderWizard();
    }),
  );
  await waitFor(() => expect(screen.getByTestId('wizard-interface-select')).not.toBeDisabled());
  await user.selectOptions(screen.getByTestId('wizard-interface-select'), 'lo0');
  await user.click(screen.getByTestId('wizard-start-empty'));
  await user.click(screen.getByTestId('wizard-next-button'));
  await openYamlEditor(user);
  fireEvent.change(screen.getByTestId('wizard-draft-editor'), {
    target: { value: 'devices: []\n# unsaved note' },
  });
  await user.click(screen.getByRole('link', { name: 'Leave wizard' }));
  expect(await screen.findByRole('dialog', { name: 'Unsaved changes' })).toBeInTheDocument();
  await user.click(screen.getByTestId('unsaved-cancel'));
  expect(screen.getByTestId('wizard-draft-editor')).toHaveValue('devices: []\n# unsaved note');
  expect(replaceScenarioDraft).not.toHaveBeenCalled();
});

beforeEach(() => {
  vi.clearAllMocks();
  vi.mocked(fetchSimulationStatus).mockResolvedValue({
    running: true,
    interface: 'lo0',
    deviceCount: 0,
    uptimeSeconds: 0,
  });
  fetchUsableInterfaces.mockResolvedValue({
    interfaces: [
      {
        name: 'lo0',
        description: '',
        addresses: ['127.0.0.1'],
        approved: [],
        present: true,
        up: true,
        link: true,
      },
    ],
  });
  fetchLibraryNetworks.mockResolvedValue([]);
  createScenarioDraft.mockResolvedValue({
    name: 'scenario-20260728-120000',
    content: emptyDraftContent,
    format: 'yaml',
    revision: 'revision-1',
    modifiedAt: '2026-07-28T12:00:00Z',
    sizeBytes: emptyDraftContent.length,
  });
  replaceScenarioDraft.mockResolvedValue({
    name: 'scenario-20260728-120000',
    content: 'devices:\n  - name: edge-1\n    type: router\n    mac: 02:00:00:00:00:01\n',
    format: 'yaml',
    revision: 'revision-2',
    modifiedAt: '2026-07-28T12:01:00Z',
    sizeBytes: 76,
  });
  generateScenario.mockResolvedValue({ content: 'devices:\n  - name: COS-CORE-SW01\n' });
  deleteScenarioDraft.mockResolvedValue(undefined);
  startSimulation.mockResolvedValue({
    sessionId: 'session-7f3a',
    running: true,
    interface: 'lo0',
    deviceCount: 0,
    uptimeSeconds: 0,
  });
  preflightSimulation.mockResolvedValue({
    safe: true,
    topology: {
      binding: {
        attachment: 'cyberscope',
        interface: 'lo0',
        mode: 'access',
        accessVlan: 200,
        network: 'lab-access',
        wireTagged: false,
      },
      networks: [],
      interfaces: [],
      routes: [],
      dhcpScopes: [],
      attachments: [],
    },
    diagnostics: [],
  });
});

describe('NewSimulationWizardPage — status', () => {
  afterEach(() => vi.useRealTimers());
  it('preserves mounted editor state through a failed background poll and recovery', async () => {
    vi.useFakeTimers();
    await Promise.resolve(
      act(async () => {
        renderWizard();
      }),
    );
    await vi.waitFor(() => expect(screen.getByTestId('wizard-interface-select')).toBeEnabled());
    const interfaceControl = screen.getByTestId('wizard-interface-select');
    fireEvent.change(interfaceControl, { target: { value: 'lo0' } });
    expect(interfaceControl).toHaveValue('lo0');
    fireEvent.click(screen.getByTestId('wizard-start-empty'));
    vi.mocked(fetchSimulationStatus).mockRejectedValueOnce(new ApiError('Poll failed', 503));
    await Promise.resolve(
      act(async () => {
        await vi.advanceTimersByTimeAsync(POLL_INTERVALS.fast);
      }),
    );
    expect(screen.getByRole('alert')).toHaveTextContent('Poll failed');
    expect(screen.getByTestId('wizard-interface-select')).toBe(interfaceControl);
    expect(interfaceControl).toHaveValue('lo0');
    await Promise.resolve(
      act(async () => {
        await vi.advanceTimersByTimeAsync(POLL_INTERVALS.fast);
      }),
    );
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(screen.getByTestId('wizard-interface-select')).toBe(interfaceControl);
  });
  it('waits for status without claiming the daemon is in the wrong mode', async () => {
    vi.mocked(fetchSimulationStatus).mockImplementation(() => new Promise(() => {}));
    renderWizard();
    await waitFor(() =>
      expect(screen.getByTestId('wizard-status-notice')).toHaveTextContent(
        'Checking simulation availability',
      ),
    );
    expect(screen.queryByText('Daemon Mode Not Detected')).not.toBeInTheDocument();
  });
  it.each([
    { error: new ApiError('Forbidden status request', 403), text: 'Forbidden status request' },
    { error: new NetworkError(), text: 'Cannot reach NIAC' },
    {
      error: new ApiError('This action needs NIAC running as a daemon.', 422, 'precondition'),
      text: 'Start NIAC in daemon mode',
    },
  ])('explains $text', async ({ error, text }) => {
    vi.mocked(fetchSimulationStatus).mockRejectedValue(error);
    renderWizard();
    expect(await screen.findByRole('alert')).toHaveTextContent(text);
    expect(screen.queryByTestId('wizard-next-button')).not.toBeInTheDocument();
  });
});

/**
 * Click Next until the named step is the active one.
 *
 * These journeys used to click Next a fixed number of times, which broke the
 * moment a step was inserted -- and broke as a confusing "element not found"
 * on the step they were aiming at rather than as "the count is stale".
 */
const advanceTo = async (user: ReturnType<typeof userEvent.setup>, step: string) => {
  for (let attempt = 0; attempt < 8; attempt += 1) {
    if (screen.getByTestId(`wizard-step-${step}`).getAttribute('data-status') === 'active') {
      return;
    }
    await user.click(screen.getByTestId('wizard-next-button'));
  }
  throw new Error(`wizard never reached the ${step} step`);
};

describe('NewSimulationWizardPage — step navigation', () => {
  it('disables Next on step 1 until an interface and a source are picked', async () => {
    const user = userEvent.setup();
    renderWizard();

    await waitFor(() => expect(screen.getByTestId('wizard-next-button')).toBeInTheDocument());
    expect(screen.getByTestId('wizard-next-button')).toBeDisabled();

    await waitFor(() => expect(screen.getByTestId('wizard-interface-select')).not.toBeDisabled());
    await user.selectOptions(screen.getByTestId('wizard-interface-select'), 'lo0');
    expect(screen.getByTestId('wizard-next-button')).toBeDisabled();

    await user.click(screen.getByTestId('wizard-start-empty'));
    expect(screen.getByTestId('wizard-next-button')).not.toBeDisabled();
  });

  it('discards the draft when the wizard is cancelled', async () => {
    const user = userEvent.setup();
    renderWizard();

    await waitFor(() => expect(screen.getByTestId('wizard-interface-select')).not.toBeDisabled());
    await user.selectOptions(screen.getByTestId('wizard-interface-select'), 'lo0');
    await user.click(screen.getByTestId('wizard-start-empty'));
    await user.click(screen.getByTestId('wizard-next-button'));

    await waitFor(() => expect(createScenarioDraft).toHaveBeenCalledTimes(1));
    await user.click(await screen.findByTestId('wizard-cancel-button'));

    // Every abandoned wizard run used to leave its draft in the library.
    await waitFor(() =>
      expect(deleteScenarioDraft).toHaveBeenCalledWith('scenario-20260728-120000', 'revision-1'),
    );
    // ...and the wizard returns to its starting state.
    await waitFor(() => expect(screen.getByTestId('wizard-next-button')).toBeDisabled());
  });

  it('discards the superseded draft when the source changes mid-wizard', async () => {
    const user = userEvent.setup();
    renderWizard();

    await waitFor(() => expect(screen.getByTestId('wizard-interface-select')).not.toBeDisabled());
    await user.selectOptions(screen.getByTestId('wizard-interface-select'), 'lo0');
    await user.click(screen.getByTestId('wizard-start-empty'));
    await user.click(screen.getByTestId('wizard-next-button'));
    await waitFor(() => expect(createScenarioDraft).toHaveBeenCalledTimes(1));

    await user.click(screen.getByTestId('wizard-back-button'));
    await user.click(screen.getByTestId('wizard-select-fleet'));
    await user.click(screen.getByTestId('wizard-next-button'));

    await waitFor(() => expect(createScenarioDraft).toHaveBeenCalledTimes(2));
    // One draft per wizard session: changing your mind should not leave the
    // first one behind.
    await waitFor(() =>
      expect(deleteScenarioDraft).toHaveBeenCalledWith('scenario-20260728-120000', 'revision-1'),
    );
  });

  it('creates and edits a draft without starting or changing the active runtime', async () => {
    const user = userEvent.setup();
    renderWizard();

    await waitFor(() => expect(screen.getByTestId('wizard-interface-select')).not.toBeDisabled());
    await user.selectOptions(screen.getByTestId('wizard-interface-select'), 'lo0');
    await user.click(screen.getByTestId('wizard-start-empty'));
    await user.click(screen.getByTestId('wizard-next-button'));

    await openYamlEditor(user);
    expect(createScenarioDraft).toHaveBeenCalledWith(
      expect.stringMatching(/^scenario-/),
      emptyDraftContent,
    );
    expect(startSimulation).not.toHaveBeenCalled();
    expect(screen.getByTestId('wizard-draft-editor')).toHaveTextContent('devices: []');

    fireEvent.change(screen.getByTestId('wizard-draft-editor'), {
      target: {
        value: 'devices:\n  - name: edge-1\n    type: router\n    mac: 02:00:00:00:00:01\n',
      },
    });
    await user.click(screen.getByTestId('wizard-next-button'));
    await waitFor(() => expect(replaceScenarioDraft).toHaveBeenCalledTimes(1));
    expect(replaceScenarioDraft).toHaveBeenCalledWith(
      'scenario-20260728-120000',
      'revision-1',
      expect.stringContaining('edge-1'),
    );
    expect(startSimulation).not.toHaveBeenCalled();

    expect(screen.getByTestId('wizard-step-scenario')).toHaveAttribute('data-status', 'done');
    expect(screen.getByTestId('wizard-step-networks')).toHaveAttribute('data-status', 'active');

    await user.click(screen.getByTestId('wizard-back-button'));
    await openYamlEditor(user);
  });

  it('blocks navigation while a visual topology mutation is pending', async () => {
    const user = userEvent.setup();
    renderWizard();

    await waitFor(() => expect(screen.getByTestId('wizard-interface-select')).not.toBeDisabled());
    await user.selectOptions(screen.getByTestId('wizard-interface-select'), 'lo0');
    await user.click(screen.getByTestId('wizard-start-empty'));
    await user.click(screen.getByTestId('wizard-next-button'));
    await user.click(await screen.findByRole('button', { name: 'Begin topology mutation' }));

    expect(screen.getByTestId('wizard-next-button')).toBeDisabled();
    expect(screen.getByTestId('wizard-back-button')).toBeDisabled();
  });

  it('generates a validated fleet and saves it as an isolated draft', async () => {
    const user = userEvent.setup();
    renderWizard();

    await waitFor(() => expect(screen.getByTestId('wizard-interface-select')).not.toBeDisabled());
    await user.selectOptions(screen.getByTestId('wizard-interface-select'), 'lo0');
    await user.clear(screen.getByTestId('fleet-domain'));
    await user.type(screen.getByTestId('fleet-domain'), 'customer.lab');
    await user.click(screen.getByTestId('wizard-select-fleet'));
    await user.click(screen.getByTestId('wizard-next-button'));

    await waitFor(() => expect(generateScenario).toHaveBeenCalledTimes(1));
    expect(generateScenario).toHaveBeenCalledWith(
      expect.objectContaining({
        domain: 'customer.lab',
        sites: expect.arrayContaining([expect.objectContaining({ code: 'COS' })]),
      }),
    );
    expect(createScenarioDraft).toHaveBeenCalledWith(
      expect.stringMatching(/^scenario-/),
      'devices:\n  - name: COS-CORE-SW01\n',
    );
    expect(startSimulation).not.toHaveBeenCalled();
  });

  it('keeps a selected library network while generated fleet fields are edited', async () => {
    const user = userEvent.setup();
    const network: LibraryNetwork = {
      name: 'branch-router',
      description: 'Branch router',
      deviceCount: 1,
      modifiedAt: '2026-10-04T00:00:00Z',
      sizeBytes: 64,
      source: 'user',
      valid: true,
    };
    const content = 'devices:\n  - name: branch-1\n    type: router\n';
    fetchLibraryNetworks.mockResolvedValue([network]);
    fetchLibraryNetworkContent.mockResolvedValue({ content });
    renderWizard();

    await waitFor(() => expect(screen.getByTestId('wizard-interface-select')).not.toBeDisabled());
    await user.selectOptions(screen.getByTestId('wizard-interface-select'), 'lo0');
    await user.click(screen.getByTestId('wizard-source-tab-library'));
    await user.click(await screen.findByRole('button', { name: /^Select / }));
    expect(screen.getByTestId('wizard-selected-library')).toHaveTextContent(network.name);
    await user.click(screen.getByTestId('fleet-customize'));
    await user.clear(screen.getByTestId('fleet-domain'));
    await user.type(screen.getByTestId('fleet-domain'), 'edited.example');
    await user.click(screen.getByTestId('wizard-next-button'));

    await waitFor(() => expect(createScenarioDraft).toHaveBeenCalledTimes(1));
    expect(fetchLibraryNetworkContent).toHaveBeenCalledWith(network.name);
    expect(createScenarioDraft).toHaveBeenCalledWith(expect.stringMatching(/^scenario-/), content);
    expect(generateScenario).not.toHaveBeenCalled();
  });

  it('saves dirty edits before Back and resumes the same draft for an unchanged source', async () => {
    const user = userEvent.setup();
    renderWizard();

    await waitFor(() => expect(screen.getByTestId('wizard-interface-select')).not.toBeDisabled());
    await user.selectOptions(screen.getByTestId('wizard-interface-select'), 'lo0');
    await user.click(screen.getByTestId('wizard-start-empty'));
    await user.click(screen.getByTestId('wizard-next-button'));
    await openYamlEditor(user);

    fireEvent.change(screen.getByTestId('wizard-draft-editor'), {
      target: {
        value: 'devices:\n  - name: edge-1\n    type: router\n    mac: 02:00:00:00:00:01\n',
      },
    });
    await user.click(screen.getByTestId('wizard-back-button'));

    await waitFor(() => expect(replaceScenarioDraft).toHaveBeenCalledTimes(1));
    expect(await screen.findByTestId('wizard-interface-select')).toHaveValue('lo0');
    await user.click(screen.getByTestId('wizard-next-button'));

    await openYamlEditor(user);
    expect(createScenarioDraft).toHaveBeenCalledTimes(1);
    expect(screen.getByTestId('wizard-draft-editor')).toHaveTextContent('edge-1');
  });

  it('starts only after draft review and a successful preflight', async () => {
    const user = userEvent.setup();
    renderWizard();

    await waitFor(() => expect(screen.getByTestId('wizard-interface-select')).not.toBeDisabled());
    await user.selectOptions(screen.getByTestId('wizard-interface-select'), 'lo0');
    await user.click(screen.getByTestId('wizard-start-empty'));
    await user.click(screen.getByTestId('wizard-next-button'));
    await openYamlEditor(user);
    await advanceTo(user, 'preflight');
    await waitFor(() => expect(screen.getByTestId('wizard-preflight-check')).toBeInTheDocument());
    expect(startSimulation).not.toHaveBeenCalled();

    await user.click(screen.getByTestId('wizard-preflight-check'));
    await waitFor(() => expect(screen.getByTestId('wizard-preflight-start')).not.toBeDisabled());
    await user.click(screen.getByTestId('wizard-preflight-start'));

    await waitFor(() => expect(startSimulation).toHaveBeenCalledTimes(1));
    expect(startSimulation).toHaveBeenCalledWith(
      expect.objectContaining({
        interface: 'lo0',
        configData: emptyDraftContent,
        attachmentMode: 'access',
        accessVlan: 200,
      }),
    );
    expect(await screen.findByTestId('wizard-finish-draft-name')).toHaveTextContent(
      'scenario-20260728-120000',
    );
    // The session is what the author goes on to find on the runtime page; the
    // draft name alone left them matching timestamps by eye.
    expect(screen.getByTestId('wizard-finish-session-id')).toHaveTextContent('session-7f3a');
  });

  it('keeps the selected source and interface after a failed preflight and allows retry', async () => {
    const user = userEvent.setup();
    preflightSimulation.mockRejectedValueOnce(new Error('preflight unavailable'));
    renderWizard();

    await waitFor(() => expect(screen.getByTestId('wizard-interface-select')).not.toBeDisabled());
    await user.selectOptions(screen.getByTestId('wizard-interface-select'), 'lo0');
    await user.click(screen.getByTestId('wizard-start-empty'));
    await user.click(screen.getByTestId('wizard-next-button'));
    await openYamlEditor(user);
    await advanceTo(user, 'preflight');
    await user.click(await screen.findByTestId('wizard-preflight-check'));

    expect(await screen.findByRole('alert')).toHaveTextContent('preflight unavailable');
    // Start stays available: it runs preflight again and starts only on a pass.
    expect(screen.getByTestId('wizard-preflight-start')).not.toBeDisabled();

    // Back to the scenario step, however many steps that is.
    while (screen.queryByTestId('wizard-interface-select') === null) {
      await user.click(screen.getByTestId('wizard-back-button'));
    }

    expect(await screen.findByTestId('wizard-interface-select')).toHaveValue('lo0');
    expect(screen.getByTestId('wizard-start-empty')).toHaveAttribute('aria-pressed', 'true');
    expect(screen.getByTestId('wizard-next-button')).not.toBeDisabled();

    await user.click(screen.getByTestId('wizard-next-button'));
    await openYamlEditor(user);
    expect(createScenarioDraft).toHaveBeenCalledTimes(1);
    await advanceTo(user, 'preflight');
    await user.click(await screen.findByTestId('wizard-preflight-check'));

    await waitFor(() => expect(screen.getByTestId('wizard-preflight-start')).not.toBeDisabled());
    expect(preflightSimulation).toHaveBeenLastCalledWith(
      expect.objectContaining({ interface: 'lo0', configData: emptyDraftContent }),
    );
  });
});
