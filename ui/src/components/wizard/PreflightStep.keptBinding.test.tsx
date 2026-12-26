import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import '../../i18n';
import { PreflightStep } from './PreflightStep';

const topology = { networks: [], binding: {} };
const preflightSimulation = vi
  .fn()
  .mockResolvedValue({ safe: true, diagnostics: [], topology })
  .mockResolvedValueOnce({
    safe: false,
    diagnostics: [{ severity: 'error', code: 'attachment_policy_denied', message: 'Not approved' }],
    topology,
  });
vi.mock('../../api/client', () => ({
  fetchAttachmentPolicies: () =>
    Promise.resolve({ policies: [{ interface: 'en10', mode: 'access', accessVlan: 200 }] }),
  // The list as the daemon answers it, with the approval for access first.
  approveAttachment: () =>
    Promise.resolve({
      policies: [
        { interface: 'en10', mode: 'access', accessVlan: 200 },
        { interface: 'en10', mode: 'trunk', allowedVlans: [200] },
      ],
    }),
  fetchSimulationAttachments: () => Promise.resolve({ routed: false, attachments: [] }),
  preflightSimulation: () => preflightSimulation(),
}));
vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
  useScope: () => ({ isAdmin: true }),
}));

it('names the session after its VLAN until somebody types a name', async () => {
  const user = userEvent.setup();
  render(<PreflightStep request={{ interface: 'en11' }} onStart={vi.fn()} />);
  await user.selectOptions(await screen.findByTestId('wizard-attachment-mode'), 'access');
  fireEvent.change(screen.getByTestId('wizard-access-vlan'), { target: { value: '20' } });

  await user.selectOptions(screen.getByTestId('wizard-attachment-mode'), 'trunk');
  expect(screen.getByTestId('wizard-session-id')).toHaveValue('scenario-20');

  await user.clear(screen.getByTestId('wizard-session-id'));
  await user.type(screen.getByTestId('wizard-session-id'), 'night-shift');
  fireEvent.change(screen.getByTestId('wizard-access-vlan'), { target: { value: '30' } });
  expect(screen.getByTestId('wizard-session-id')).toHaveValue('night-shift');
});

it('keeps the chosen mode and session when an approval changes the list', async () => {
  const user = userEvent.setup();
  const onStart = vi.fn();
  render(<PreflightStep request={{ interface: 'en10' }} onStart={onStart} />);

  await user.selectOptions(await screen.findByTestId('wizard-attachment-mode'), 'trunk');
  const session = screen.getByTestId('wizard-session-id');
  await user.clear(session);
  await user.type(session, 'night-shift');
  await user.click(screen.getByTestId('wizard-preflight-start'));
  await user.type(await screen.findByTestId('step-up-password'), 'correct horse battery staple 42');
  await user.click(screen.getByTestId('approve-interface-confirm'));

  await waitFor(() =>
    expect(onStart).toHaveBeenCalledWith(expect.objectContaining({ sessionId: 'night-shift' })),
  );
  expect(screen.getByTestId('wizard-attachment-mode')).toHaveValue('trunk');
  expect(screen.getByTestId('wizard-session-id')).toHaveValue('night-shift');
});
