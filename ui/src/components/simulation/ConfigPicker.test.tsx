import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ApiError, NetworkError, TimeoutError } from '../../api/errors';
import type { LibraryNetwork } from '../../api/types';
import '../../i18n';
import { ConfigPicker } from './ConfigPicker';

// ConfigPicker reads/writes view-mode + favorites prefs via localStorage
// (useFavorites, readPref/writePref); jsdom in this project doesn't wire
// up a usable localStorage by default (see device-store.test.ts), so mock it.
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

Object.defineProperty(globalThis, 'localStorage', {
  value: localStorageMock,
  writable: true,
});

// This isolated component fixture represents an authenticated operator.
vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
}));

const fetchLibraryNetworks = vi.fn();
const duplicateLibraryNetwork = vi.fn();
const importConfig = vi.fn();

vi.mock('../../api/client', () => ({
  importConfig: (...args: unknown[]) => importConfig(...args),
}));
vi.mock('../../api/library-client', () => ({
  fetchLibraryNetworks: () => fetchLibraryNetworks(),
  duplicateLibraryNetwork: (...args: unknown[]) => duplicateLibraryNetwork(...args),
}));

const network = (
  name: string,
  description: string,
  source: LibraryNetwork['source'] = 'user',
): LibraryNetwork => ({
  name,
  description,
  deviceCount: 1,
  modifiedAt: '2026-10-04T00:00:00Z',
  sizeBytes: 64,
  source,
  valid: true,
});

// More than the twelve a short list shows as plain cards, so search and the
// view toggle appear.
const longList = (...first: LibraryNetwork[]) => [
  ...first,
  ...Array.from({ length: 13 - first.length }, (_, index) =>
    network(`lab-${String(index)}`, 'Filler'),
  ),
];

const renderPicker = (select = vi.fn()) =>
  render(
    <MemoryRouter>
      <ConfigPicker
        selection={{ source: null, name: '' }}
        onSelectUserConfig={select}
        onUpload={vi.fn()}
        uploadFile={null}
      />
    </MemoryRouter>,
  );

describe('ConfigPicker', () => {
  beforeEach(() => {
    fetchLibraryNetworks.mockReset();
    duplicateLibraryNetwork.mockReset();
    importConfig.mockReset();
  });

  // The library is the one list of networks, shipped examples included: there is no second,
  // built-in listing that an installed host could not fill (#2131).
  it('lists the library networks, searches names and descriptions, and selects one', async () => {
    const user = userEvent.setup();
    const networks = longList(
      network('small-office', 'Branch office'),
      network('data-center', 'Spine and leaf'),
    );
    fetchLibraryNetworks.mockResolvedValue(networks);
    const select = vi.fn();
    render(
      <MemoryRouter>
        <ConfigPicker
          selection={{ source: null, name: '' }}
          onSelectUserConfig={select}
          onUpload={vi.fn()}
          uploadFile={null}
        />
      </MemoryRouter>,
    );
    await screen.findByTestId('config-item-saved:small-office');
    expect(screen.getAllByTestId(/^config-item-/)).toHaveLength(13);
    expect(screen.queryByTestId('config-picker-family')).not.toBeInTheDocument();

    const search = screen.getByTestId('config-picker-search');
    for (const query of ['SMALL', 'branch']) {
      await user.clear(search);
      await user.type(search, query);
      expect(screen.getAllByTestId(/^config-item-/)).toHaveLength(1);
      expect(screen.getByTestId('config-item-saved:small-office')).toBeVisible();
    }
    // The whole card is the target.
    await user.click(screen.getByTestId('config-select-saved:small-office'));
    expect(select).toHaveBeenCalledExactlyOnceWith(networks[0]);
  });

  // The shipped library is eight scenarios: cards, with no search or view toggle.
  it('shows a short list as cards with no search or view toggle', async () => {
    fetchLibraryNetworks.mockResolvedValue([network('small-office', 'Branch office')]);
    renderPicker();
    await screen.findByTestId('config-item-saved:small-office');
    expect(screen.queryByTestId('config-picker-search')).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Compact list' })).not.toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Select' })).not.toBeInTheDocument();
    expect(screen.getByTestId('config-select-saved:small-office')).toHaveAttribute(
      'aria-pressed',
      'false',
    );
  });

  describe('shipped examples', () => {
    const mixed = () => [
      network('basic-network', 'Router and switch', 'example'),
      network('my-lab', 'Mine'),
    ];

    it('badges an example and offers Duplicate on it alone', async () => {
      fetchLibraryNetworks.mockResolvedValue(mixed());
      renderPicker();

      await screen.findByTestId('config-item-saved:basic-network');
      expect(screen.getByTestId('config-example-badge-basic-network')).toHaveTextContent('Example');
      expect(screen.getByTestId('config-duplicate-basic-network')).toBeEnabled();
      expect(screen.queryByTestId('config-example-badge-my-lab')).not.toBeInTheDocument();
      expect(screen.queryByTestId('config-duplicate-my-lab')).not.toBeInTheDocument();
    });

    it('still selects an example like any other network', async () => {
      const user = userEvent.setup();
      const networks = mixed();
      fetchLibraryNetworks.mockResolvedValue(networks);
      const select = vi.fn();
      renderPicker(select);

      await screen.findByTestId('config-item-saved:basic-network');
      await user.click(
        within(screen.getByTestId('config-item-saved:basic-network')).getByRole('button', {
          name: 'Select basic-network',
        }),
      );
      expect(select).toHaveBeenCalledExactlyOnceWith(networks[0]);
    });

    it('duplicates server-side, reloads the list and reports the saved name', async () => {
      const user = userEvent.setup();
      fetchLibraryNetworks
        .mockResolvedValueOnce(mixed())
        .mockResolvedValueOnce([...mixed(), network('basic-network-copy', 'Router and switch')]);
      duplicateLibraryNetwork.mockResolvedValue({ success: true, name: 'basic-network-copy' });
      renderPicker();

      await user.click(await screen.findByTestId('config-duplicate-basic-network'));

      expect(duplicateLibraryNetwork).toHaveBeenCalledExactlyOnceWith({
        copyFrom: 'basic-network',
      });
      expect(await screen.findByTestId('config-item-saved:basic-network-copy')).toBeVisible();
      expect(screen.getByTestId('config-duplicate-saved')).toHaveTextContent('basic-network-copy');
      expect(screen.queryByTestId('config-duplicate-basic-network-copy')).not.toBeInTheDocument();
    });

    it('reports a failed duplicate and keeps the list as it was', async () => {
      const user = userEvent.setup();
      fetchLibraryNetworks.mockResolvedValue(mixed());
      duplicateLibraryNetwork.mockRejectedValue(new Error('already exists'));
      renderPicker();

      await user.click(await screen.findByTestId('config-duplicate-basic-network'));

      expect(await screen.findByTestId('config-duplicate-failed')).toHaveTextContent(
        'already exists',
      );
      expect(screen.getAllByTestId(/^config-item-/)).toHaveLength(2);
      expect(fetchLibraryNetworks).toHaveBeenCalledTimes(1);
    });

    it('lists the daemon findings when a Java DSL import is refused', async () => {
      const user = userEvent.setup();
      fetchLibraryNetworks.mockResolvedValue(mixed());
      importConfig.mockRejectedValue(
        new ApiError(
          'The Java DSL could not be converted.',
          400,
          'invalid_input',
          [{ field: 'device r1', issue: 'unknown keyword "snmpv9"', line: 4 }],
          'REQ-IMPORT',
          'Fix the line and upload the file again.',
        ),
      );
      renderPicker();
      const dsl = new File(['device r1 {\n  snmpv9 on\n}'], 'lab.cfg');

      await user.upload(await screen.findByTestId('config-upload'), dsl);

      const shown = await screen.findByTestId('config-convert-error');
      expect(shown).toHaveTextContent('The Java DSL could not be converted.');
      expect(within(shown).getByTestId('action-error-details')).toHaveTextContent(
        'device r1 line 4: unknown keyword "snmpv9"',
      );
      expect(within(shown).getByTestId('action-error-hint')).toHaveTextContent(
        'upload the file again',
      );
      expect(within(shown).getByTestId('action-error-request-id')).toHaveTextContent('REQ-IMPORT');
    });

    it('offers Duplicate in the compact list too', async () => {
      const user = userEvent.setup();
      fetchLibraryNetworks.mockResolvedValue(longList(...mixed()));
      renderPicker();

      await screen.findByTestId('config-item-saved:basic-network');
      await user.click(screen.getByRole('button', { name: 'Compact list' }));

      expect(screen.getByTestId('config-example-badge-basic-network')).toBeVisible();
      expect(screen.getByTestId('config-duplicate-basic-network')).toBeVisible();
    });
  });

  // A list that failed used to fall through to "Nothing matches", which reads as an empty
  // library: the operator had nothing to pick and no idea why (#3207).
  describe('when the list does not load', () => {
    it.each([
      {
        name: 'a daemon error',
        error: new ApiError('Failed to list networks', 500, 'library_list_failed', [], 'REQ123'),
        shows: 'Failed to list networks',
        requestId: 'REQ123',
      },
      {
        name: 'a timeout',
        error: new TimeoutError(),
        shows: "The daemon didn't answer in time.",
        requestId: null,
      },
      {
        name: 'an unreachable daemon',
        error: new NetworkError(),
        shows: 'Could not reach the daemon.',
        requestId: null,
      },
    ])('reports $name with a retry, not an empty list', async ({ error, shows, requestId }) => {
      fetchLibraryNetworks.mockRejectedValue(error);
      renderPicker();

      const panel = await screen.findByTestId('config-picker-load-error');
      expect(panel).toHaveTextContent("Couldn't load the scenario list.");
      expect(panel).toHaveTextContent(shows);
      if (requestId) {
        expect(within(panel).getByTestId('action-error-request-id')).toHaveTextContent(requestId);
      } else {
        expect(within(panel).queryByTestId('action-error-request-id')).not.toBeInTheDocument();
      }
      expect(within(panel).getByTestId('action-error-retry')).toBeVisible();
      expect(screen.queryByTestId('config-picker-empty')).not.toBeInTheDocument();
      expect(screen.queryByText(/Nothing matches/)).not.toBeInTheDocument();
    });

    it('loads the list on retry', async () => {
      const user = userEvent.setup();
      fetchLibraryNetworks
        .mockRejectedValueOnce(new TimeoutError())
        .mockResolvedValueOnce([network('small-office', 'Branch office')]);
      renderPicker();

      await user.click(await screen.findByTestId('action-error-retry'));

      expect(await screen.findByTestId('config-item-saved:small-office')).toBeVisible();
      expect(screen.queryByTestId('config-picker-load-error')).not.toBeInTheDocument();
      expect(fetchLibraryNetworks).toHaveBeenCalledTimes(2);
    });

    it('still shows a local upload, the one thing that can run without the list', async () => {
      fetchLibraryNetworks.mockRejectedValue(new TimeoutError());
      render(
        <MemoryRouter>
          <ConfigPicker
            selection={{ source: 'upload', name: 'mine.yaml' }}
            onSelectUserConfig={vi.fn()}
            onUpload={vi.fn()}
            uploadFile={new File(['devices: []'], 'mine.yaml')}
          />
        </MemoryRouter>,
      );

      expect(await screen.findByTestId('config-picker-load-error')).toBeVisible();
      expect(screen.getByTestId('config-item-local:current')).toBeVisible();
    });
  });

  describe('when the list loads', () => {
    it('says the library is empty when it is', async () => {
      fetchLibraryNetworks.mockResolvedValue([]);
      renderPicker();

      expect(await screen.findByTestId('config-picker-empty')).toHaveTextContent(
        'The library has no scenarios yet.',
      );
      expect(screen.queryByTestId('config-picker-load-error')).not.toBeInTheDocument();
    });

    it('says nothing matches only for a search that filters everything out', async () => {
      const user = userEvent.setup();
      fetchLibraryNetworks.mockResolvedValue(longList(network('small-office', 'Branch office')));
      renderPicker();
      await screen.findByTestId('config-item-saved:small-office');

      await user.type(screen.getByTestId('config-picker-search'), 'no-such-network');

      expect(screen.getByTestId('config-picker-empty')).toHaveTextContent(/^Nothing matches/);
    });
  });
});
