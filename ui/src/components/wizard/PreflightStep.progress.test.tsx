import { render, screen } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it, vi } from 'vitest';
import '../../i18n';
import { PreflightStep } from './PreflightStep';

// The check stays unanswered, as a large pack's does for seconds.
vi.mock('../../api/client', () => ({
  preflightSimulation: () => new Promise(() => {}),
  fetchAttachmentPolicies: () =>
    Promise.resolve({ policies: [{ interface: 'eth0', mode: 'direct' }] }),
  fetchSimulationAttachments: () => Promise.resolve({ routed: true, attachments: ['cyberscope'] }),
}));
vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
  useScope: () => ({ isAdmin: true }),
}));

const request = { interface: 'eth0', scenarioName: 'hospital' };

describe('PreflightStep progress', () => {
  it('says it is checking while Start waits on the preflight', async () => {
    const user = userEvent.setup();
    render(<PreflightStep request={request} onStart={vi.fn()} />);
    const start = await screen.findByTestId('wizard-preflight-start');
    await vi.waitFor(() => expect(start).toBeEnabled());
    await user.click(start);
    expect(await screen.findByTestId('start-progress')).toHaveTextContent(
      'Checking the connection… a large scenario takes a few seconds.',
    );
  });

  it('says it is starting while the start is in flight', () => {
    render(<PreflightStep request={request} onStart={vi.fn()} starting />);
    expect(screen.getByTestId('start-progress')).toHaveTextContent(
      'Starting the simulated devices…',
    );
  });
});
