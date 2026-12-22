/**
 * StartingPointStep.library.test.tsx — the starting point and the library are
 * two tabs: arrow keys move between them, the library lists every saved
 * network, and choosing one returns to the starting point with it selected.
 */
import { screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { useState } from 'react';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import type { LibraryNetwork } from '../../api/types';
import '../../i18n';
import { renderWithResources } from '../../test/renderWithResources';
import { StartingPointStep } from './StartingPointStep';
import { initialWizardState, type WizardState } from './wizard-types';

const networks: LibraryNetwork[] = ['basic-network', 'campus', 'warehouse'].map((name) => ({
  name,
  description: `${name} lab`,
  deviceCount: 3,
  modifiedAt: '2026-10-04T00:00:00Z',
  sizeBytes: 64,
  source: 'user',
  valid: true,
}));

vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
}));
vi.mock('../../api/client', () => ({
  fetchUsableInterfaces: () => Promise.resolve({ interfaces: [] }),
  fetchHistory: () => Promise.resolve([]),
  importConfig: vi.fn(),
}));
vi.mock('../../api/library-client', () => ({
  fetchLibraryNetworks: () => Promise.resolve(networks),
  duplicateLibraryNetwork: vi.fn(),
}));
vi.mock('../../api/scenario-client', async (importOriginal) => ({
  ...(await importOriginal<Record<string, unknown>>()),
  fetchScenarioPacks: () => Promise.resolve([]),
}));

function Harness() {
  const [state, setState] = useState<WizardState>(initialWizardState);
  return (
    <MemoryRouter>
      <StartingPointStep
        state={state}
        activeSimulation={null}
        onSelectUserConfig={(userConfig) =>
          setState((s) => ({ ...s, source: 'userConfig', userConfig }))
        }
        onUpload={vi.fn()}
        onSelectEmpty={vi.fn()}
        onSelectFleet={vi.fn()}
        onSelectPack={vi.fn()}
        onFleetChange={vi.fn()}
        onInterfaceChange={vi.fn()}
      />
    </MemoryRouter>
  );
}

beforeEach(() => {
  window.localStorage.clear();
});

/** The radio behind a source option; its test id sits on the clickable label. */
function source(value: 'start' | 'library'): HTMLElement {
  return within(screen.getByTestId(`wizard-source-tab-${value}`)).getByRole('radio');
}

describe('starting point and library tabs', () => {
  it('opens on the starting point, with the library and its search out of the way', async () => {
    renderWithResources(<Harness />);

    expect(source('start')).toBeChecked();
    expect(await screen.findByTestId('wizard-source-panel')).toBeVisible();
    expect(screen.queryByTestId('config-picker-search')).not.toBeInTheDocument();
    expect(screen.queryByTestId(/^config-item-/)).not.toBeInTheDocument();
  });

  it('moves to the library with the arrow key, lists every saved network, and offers the upload next', async () => {
    const user = userEvent.setup();
    renderWithResources(<Harness />);
    const start = source('start');
    const library = source('library');

    start.focus();
    await user.keyboard('{ArrowRight}');
    expect(library).toHaveFocus();
    expect(library).toBeChecked();
    expect(start).not.toBeChecked();

    const cards = await screen.findAllByTestId(/^config-item-/);
    const byName = (a: string | null, b: string | null) => (a ?? '').localeCompare(b ?? '');
    expect(cards.map((card) => card.getAttribute('data-testid')).sort(byName)).toEqual(
      networks.map((network) => `config-item-saved:${network.name}`).sort(byName),
    );

    await user.tab();
    expect(screen.getByTestId('config-upload')).toHaveFocus();
    // A short library is plain cards: no search box between the upload and them.
    expect(screen.queryByTestId('config-picker-search')).not.toBeInTheDocument();
  });

  it('returns to the starting point, focused, once a network is chosen', async () => {
    const user = userEvent.setup();
    renderWithResources(<Harness />);
    await user.click(screen.getByTestId('wizard-source-tab-library'));

    await user.click(await screen.findByTestId('config-select-saved:basic-network'));

    const start = source('start');
    expect(start).toBeChecked();
    expect(start).toHaveFocus();
    const selected = screen.getByTestId('wizard-selected-library');
    expect(selected).toHaveTextContent('basic-network');
    const panel = screen.getByTestId('wizard-source-panel');
    expect(within(panel).queryByTestId('config-picker-search')).not.toBeInTheDocument();
    expect(panel.querySelectorAll('[data-wizard-source][aria-pressed="true"]')).toHaveLength(1);
  });
});
