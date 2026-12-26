import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { expect, it, vi } from 'vitest';
import '../../i18n';
import { renderWithResources as render } from '../../test/renderWithResources';
import { StandaloneCaptureStarter } from './StandaloneCaptureStarter';

const fetchUsableInterfaces = vi.fn();
const startStandaloneCapture = vi.fn().mockResolvedValue(undefined);
vi.mock('../../api/client', async (importOriginal) => ({
  ...(await importOriginal<typeof import('../../api/client')>()),
  fetchUsableInterfaces: () => fetchUsableInterfaces(),
  startStandaloneCapture: (request: unknown) => startStandaloneCapture(request),
}));
vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
}));

const offered = (...names: string[]) => ({
  interfaces: names.map((name) => ({
    name,
    description: '',
    addresses: [],
    approved: [],
    present: true,
    up: true,
    link: true,
  })),
});

async function openStarter() {
  const client = new QueryClient();
  fetchUsableInterfaces.mockResolvedValue(offered('eth0', 'eth1'));
  render(
    <QueryClientProvider client={client}>
      <StandaloneCaptureStarter onStarted={vi.fn()} navigateToSim={vi.fn()} />
    </QueryClientProvider>,
  );
  const select = await screen.findByLabelText('Interface');
  await waitFor(() => expect(select).toHaveValue('eth0'));
  return { client, select };
}

it('captures on the interface shown when the list changed before one was chosen', async () => {
  const { client, select } = await openStarter();
  fetchUsableInterfaces.mockResolvedValue(offered('eth1', 'eth2'));
  await client.refetchQueries();
  await waitFor(() => expect(select).toHaveValue('eth1'));

  await userEvent.click(screen.getByRole('button', { name: 'Start capture' }));
  expect(startStandaloneCapture).toHaveBeenCalledWith(
    expect.objectContaining({ interface: 'eth1' }),
  );
});

it('keeps the chosen interface when the list changes', async () => {
  const { client, select } = await openStarter();
  await userEvent.selectOptions(select, 'eth1');
  fetchUsableInterfaces.mockResolvedValue(offered('eth2', 'eth1'));
  await client.refetchQueries();
  await waitFor(() => expect(within(select).getAllByRole('option')[0]).toHaveTextContent('eth2'));
  expect(select).toHaveValue('eth1');
});
