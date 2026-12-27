import { render, screen, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import { ApiError } from '../../api/errors';
import { parseApiError } from '../../api/parseApiError';
import i18n from '../../i18n';
import { PreflightStep } from './PreflightStep';

const preflightSimulation = vi.fn();
vi.mock('../../api/client', () => ({
  preflightSimulation: (payload: unknown) => preflightSimulation(payload),
  fetchAttachmentPolicies: () =>
    Promise.resolve({ policies: [{ interface: 'eth0', mode: 'direct' }] }),
  fetchSimulationAttachments: () => Promise.resolve({ routed: true, attachments: ['cyberscope'] }),
}));
vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
  useScope: () => ({ isAdmin: true }),
}));

const request = { interface: 'eth0', configData: 'devices: []\n' } as never;

/**
 * The owner's Start "just flashed" and vanished: a refused start must stay
 * beside Start, saying what happened and what to do, until the operator
 * changes something it was about.
 */
describe('PreflightStep start refusal', () => {
  it('shows the reason, the fix and the request ID beside Start', async () => {
    const refusal = new ApiError(
      'Interface feth0 does not exist on this host.',
      404,
      'interface_not_found',
      [{ field: 'interface', reason: 'does not exist' }],
      'REQ-42',
      "Pick one of this host's interfaces: en0, lo0.",
    );

    render(<PreflightStep request={request} onStart={vi.fn()} startError={refusal} />);

    const shown = await screen.findByTestId('start-error');
    expect(shown).toHaveTextContent('Interface feth0 does not exist on this host.');
    expect(within(shown).getByTestId('action-error-hint')).toHaveTextContent(
      "What to do Pick one of this host's interfaces: en0, lo0.",
    );
    expect(within(shown).getByTestId('action-error-request-id')).toHaveTextContent('REQ-42');
    expect(within(shown).getByTestId('action-error-details')).toHaveTextContent(
      'interface does not exist',
    );
  });

  it('renders the same refusal from the apierr body shape', async () => {
    const refusal = parseApiError(
      JSON.stringify({
        code: 'interface_not_found',
        message: 'Interface feth0 does not exist on this host.',
        hint: "Pick one of this host's interfaces: en0, lo0.",
        details: [{ field: 'interface', reason: 'does not exist' }],
        requestId: 'REQ-42',
      }),
      422,
    );

    render(<PreflightStep request={request} onStart={vi.fn()} startError={refusal} />);

    const shown = await screen.findByTestId('start-error');
    expect(shown).toHaveTextContent('Interface feth0 does not exist on this host.');
    expect(within(shown).getByTestId('action-error-details')).toHaveTextContent(
      'interface does not exist',
    );
    expect(within(shown).getByTestId('action-error-request-id')).toHaveTextContent('REQ-42');
    expect(within(shown).getByTestId('action-error-code')).toHaveTextContent('interface_not_found');
  });

  it('tells the parent when the operator changes the binding, so the refusal can clear', async () => {
    const user = userEvent.setup();
    const onBindingChange = vi.fn();
    render(
      <PreflightStep
        request={request}
        onStart={vi.fn()}
        startError={new ApiError('refused', 409, 'session_conflict')}
        onBindingChange={onBindingChange}
      />,
    );

    await user.selectOptions(await screen.findByTestId('wizard-attachment-name'), 'cyberscope');

    expect(onBindingChange).toHaveBeenCalled();
  });

  it('shows the fix for each preflight finding', async () => {
    const user = userEvent.setup();
    preflightSimulation.mockResolvedValue({
      safe: false,
      topology: {},
      diagnostics: [
        {
          code: 'attachment_policy_denied',
          field: 'interface',
          message: 'interface "en0" is not approved for a direct binding by the attachment policy',
          hint: 'Approve it with `sudo niac attachment-policy add en0=direct`, then restart the daemon.',
        },
      ],
    });

    render(<PreflightStep request={request} onStart={vi.fn()} />);
    await user.click(await screen.findByTestId('wizard-preflight-check'));

    expect(await screen.findByTestId('preflight-diagnostic-hint')).toHaveTextContent(
      'sudo niac attachment-policy add en0=direct',
    );
  });

  it('names the setting at fault and says what is wrong in the language of the page', async () => {
    const user = userEvent.setup();
    preflightSimulation.mockResolvedValue({
      safe: false,
      topology: {},
      diagnostics: [
        {
          code: 'overlapping_networks',
          field: 'networks[1].subnet',
          message: 'network prefixes must not overlap',
          text: { code: 'networks_overlap' },
        },
        {
          code: 'newer',
          field: 'mode',
          message: 'words of a newer daemon',
          text: { code: 'newer' },
        },
      ],
    });
    await i18n.changeLanguage('es');
    try {
      render(<PreflightStep request={request} onStart={vi.fn()} />);
      await user.click(await screen.findByTestId('wizard-preflight-check'));

      const shown = await screen.findAllByTestId('preflight-diagnostic');
      expect(shown.map((line) => line.textContent)).toEqual([
        'networks[1].subnet: los prefijos de las redes no deben solaparse',
        'mode: words of a newer daemon',
      ]);
    } finally {
      await i18n.changeLanguage('en');
    }
  });
});
