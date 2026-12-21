import { fireEvent, render, screen, within } from '@testing-library/react';
import { MemoryRouter } from 'react-router';
import { expect, it, vi } from 'vitest';
import { request } from '../api/requestCore';
import '../i18n';
import { SettingsDrawer } from './SettingsDrawer';

vi.mock('../api/requestCore', () => ({ request: vi.fn().mockResolvedValue({}) }));
vi.mock('../contexts/ScopeContext', () => ({ useScope: () => ({ isAdmin: true }) }));

it('offers exactly Appearance, Account, Daemon, Interfaces and About, opening on Appearance', () => {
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
  expect(screen.getAllByRole('tab').map((tab) => tab.textContent)).toEqual([
    'Appearance',
    'Account',
    'Daemon',
    'Interfaces',
    'About',
  ]);
  expect(screen.getByRole('tab', { name: 'Appearance' })).toHaveAttribute('aria-selected', 'true');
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
