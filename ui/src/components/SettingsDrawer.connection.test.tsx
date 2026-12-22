import { fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { expect, it, vi } from 'vitest';
import { fetchApiTokenStatus } from '../api/api-tokens';
import { request } from '../api/requestCore';
import '../i18n';
import { SettingsDrawer } from './SettingsDrawer';

vi.mock('../api/requestCore', () => ({ request: vi.fn().mockResolvedValue({}) }));
vi.mock('../api/api-tokens', () => ({
  fetchApiTokenStatus: vi.fn().mockResolvedValue({ notAccepted: 0 }),
}));
const scope = vi.hoisted(() => ({ isAdmin: true, signedIn: true }));
vi.mock('../contexts/ScopeContext', () => ({ useScope: () => scope }));

function renderDrawer() {
  render(
    <MemoryRouter>
      <SettingsDrawer
        isOpen
        onClose={vi.fn()}
        connectionStatus="connected"
        connectionError={null}
        onRecheckConnection={vi.fn()}
      />
    </MemoryRouter>,
  );
}

it('offers exactly Appearance, Account, Daemon, Interfaces and About, opening on Appearance', () => {
  renderDrawer();
  expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual([
    'Appearance',
    'Account',
    'Daemon',
    'Interfaces',
    'About',
  ]);
  expect(screen.getByRole('tab', { name: 'Appearance' })).toHaveAttribute('aria-selected', 'true');
});

it('offers no Account tab to the CLI credential or an API token, which have no account settings', () => {
  scope.signedIn = false;
  try {
    renderDrawer();
    expect(screen.queryByRole('tab', { name: 'Account' })).toBeNull();
  } finally {
    scope.signedIn = true;
  }
});

it('uses the shell connection state without starting another health poll', () => {
  render(
    <MemoryRouter>
      <SettingsDrawer
        isOpen
        onClose={vi.fn()}
        connectionStatus="disconnected"
        connectionError={null}
        onRecheckConnection={vi.fn()}
      />
    </MemoryRouter>,
  );
  fireEvent.click(screen.getByRole('tab', { name: 'Daemon' }));
  expect(request).not.toHaveBeenCalled();
  expect(screen.getByTestId('connection-status')).toHaveAccessibleName(
    'Backend unreachable Offline',
  );
});

it('says why the daemon is unreachable and rechecks on Retry', () => {
  const onRecheckConnection = vi.fn();
  render(
    <MemoryRouter>
      <SettingsDrawer
        isOpen
        onClose={vi.fn()}
        connectionStatus="disconnected"
        connectionError={{
          code: 'unreachable',
          message: 'The daemon did not answer in time.',
          hint: 'Check that the daemon is running.',
        }}
        onRecheckConnection={onRecheckConnection}
      />
    </MemoryRouter>,
  );
  fireEvent.click(screen.getByRole('tab', { name: 'Daemon' }));

  const shown = screen.getByTestId('daemon-connection-error');
  expect(shown).toHaveTextContent('The daemon did not answer in time.');
  expect(shown).toHaveTextContent('Check that the daemon is running.');
  fireEvent.click(within(shown).getByTestId('action-error-retry'));
  expect(onRecheckConnection).toHaveBeenCalledOnce();
});

it.each([
  [true, 1],
  [false, 0],
])('checks the API token file for an administrator only (admin %s)', (isAdmin, checks) => {
  vi.mocked(fetchApiTokenStatus).mockClear();
  scope.isAdmin = isAdmin;
  renderDrawer();
  scope.isAdmin = true;
  expect(fetchApiTokenStatus).toHaveBeenCalledTimes(checks);
});
