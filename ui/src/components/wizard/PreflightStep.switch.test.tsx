import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import '../../i18n';
import { PreflightStep } from './PreflightStep';

const approveAttachment = vi.fn();
const preflightSimulation = vi.fn();
vi.mock('../../api/client', () => ({
  approveAttachment: (approval: unknown, password: string) => approveAttachment(approval, password),
  preflightSimulation: (payload: unknown) => preflightSimulation(payload),
  fetchAttachmentPolicies: () =>
    Promise.resolve({ policies: [{ interface: 'en10', mode: 'direct' }] }),
  fetchSimulationAttachments: () => Promise.resolve({ routed: true, attachments: ['cyberscope'] }),
}));

vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
  useScope: () => ({ isAdmin: true }),
}));

const request = { interface: 'en10', scenarioName: 'hospital' };
const denied = {
  safe: false,
  diagnostics: [{ code: 'attachment_policy_denied', field: 'interface', message: 'not approved' }],
  topology: { networks: [], binding: {} },
};
const safe = { safe: true, diagnostics: [], topology: { networks: [], binding: {} } };

// D-NIAC-86: with en10 approved for direct, the owner could only pick Direct.
// Picking access preflights it, and the approval it lacks is asked for in the
// same dialog, replacing direct.
describe('PreflightStep switching an approved interface to another mode', () => {
  it('asks for the access approval after preflight and replaces direct', async () => {
    const user = userEvent.setup();
    const onStart = vi.fn();
    preflightSimulation.mockResolvedValueOnce(denied).mockResolvedValue(safe);
    approveAttachment.mockResolvedValue({
      policies: [{ interface: 'en10', mode: 'access', accessVlan: 200 }],
      replaced: ['en10=direct'],
    });

    render(<PreflightStep request={request} onStart={onStart} />);
    await waitFor(() => expect(screen.getByTestId('wizard-attachment-mode')).toHaveValue('direct'));
    await user.selectOptions(screen.getByTestId('wizard-attachment-mode'), 'access');
    await user.click(screen.getByTestId('wizard-preflight-start'));

    expect(await screen.findByTestId('approve-interface-replaces')).toHaveTextContent(
      'en10 is approved now as en10=direct',
    );
    expect(screen.getByTestId('approve-interface-mode')).toHaveValue('access');
    await user.type(screen.getByTestId('step-up-password'), 'a password');
    await user.click(screen.getByTestId('approve-interface-confirm'));

    await waitFor(() => expect(onStart).toHaveBeenCalledTimes(1));
    expect(approveAttachment).toHaveBeenCalledWith(
      { interface: 'en10', mode: 'access', accessVlan: 200, replace: true },
      'a password',
    );
    expect(onStart).toHaveBeenCalledWith(
      expect.objectContaining({
        attachment: 'cyberscope',
        attachmentMode: 'access',
        accessVlan: 200,
      }),
    );
  });

  it('does not offer the approval when something else is wrong too', async () => {
    const user = userEvent.setup();
    preflightSimulation.mockReset().mockResolvedValue({
      ...denied,
      diagnostics: [
        ...denied.diagnostics,
        { code: 'unknown_attachment', field: 'attachment', message: 'no such attachment' },
      ],
    });

    render(<PreflightStep request={request} onStart={vi.fn()} />);
    await waitFor(() => expect(screen.getByTestId('wizard-attachment-mode')).toHaveValue('direct'));
    await user.selectOptions(screen.getByTestId('wizard-attachment-mode'), 'trunk');
    await user.click(screen.getByTestId('wizard-preflight-start'));

    expect(await screen.findAllByTestId('preflight-diagnostic')).toHaveLength(2);
    expect(screen.queryByTestId('approve-interface-dialog')).not.toBeInTheDocument();
  });
});
