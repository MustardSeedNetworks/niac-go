import { screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, expect, it, vi } from 'vitest';
import type { ScenarioDraft } from '../../api/library-client';
import '../../i18n';
import { renderWithToasts } from '@mustardseednetworks/ui-shared/test/renderWithToasts';
import { DraftBehaviorComposer } from './DraftBehaviorComposer';

vi.mock('../../contexts/ScopeContext', () => ({
  useActionPermission: () => ({ disabled: false }),
}));
const replace = vi.hoisted(() => vi.fn());
vi.mock('../../api/library-client', async (original) => ({
  ...(await original<typeof import('../../api/library-client')>()),
  replaceScenarioDraftBehaviors: replace,
}));

// The station is authored on AP-01 (SNMP, 17 dBm); AP-02 serves the same SSID
// without SNMP, so a cause is only possible from AP-01.
const wifi = `devices:
  - name: AP-01
    type: ap
    snmp_agent: {community: public}
    wifi:
      radios:
        - interface: Dot11Radio0
          ssid: clinic-corp
          tx_power_dbm: 17
          clients:
            - {mac: "02:c0:17:a4:03:6b"}
  - name: AP-02
    type: ap
    wifi:
      radios:
        - {interface: Dot11Radio0, ssid: clinic-corp, tx_power_dbm: 20}
`;

const draft = (content: string): ScenarioDraft => ({
  name: 'roams',
  revision: 'r1',
  format: 'yaml',
  modifiedAt: '',
  sizeBytes: 0,
  content,
});

const render = (content: string) =>
  renderWithToasts(
    <DraftBehaviorComposer draft={draft(content)} onDraftUpdate={vi.fn()} onBusyChange={vi.fn()} />,
  );

beforeEach(() => {
  replace.mockReset();
  replace.mockResolvedValue(draft(wifi));
});

it('authors a roam-only phase with a power-drop cause and saves it', async () => {
  const user = userEvent.setup();
  render(wifi);
  await user.click(screen.getByTestId('add-timeline'));
  await user.click(screen.getByTestId('add-roam'));
  expect(screen.getByLabelText('From access point')).toHaveValue('AP-01');
  expect(screen.getByLabelText('To access point')).toHaveValue('AP-02');
  await user.selectOptions(screen.getByLabelText('Cause'), 'tx_power_drop');
  const power = screen.getByLabelText('Lowered transmit power (1–16 dBm)');
  expect(power).toHaveValue(16);
  await user.clear(power);
  await user.type(power, '17');
  expect(screen.getByTestId('roam-problem')).toHaveTextContent('below every AP-01 radio');
  expect(screen.getByTestId('save-behaviors')).toBeDisabled();
  await user.clear(power);
  await user.type(power, '8');
  expect(screen.queryByTestId('roam-problem')).toBeNull();
  await user.click(screen.getByTestId('save-behaviors'));
  await waitFor(() => expect(replace).toHaveBeenCalledTimes(1));
  const [, , timelines] = replace.mock.calls[0] ?? [];
  expect(timelines[0].phases[0].roams).toEqual([
    {
      station: '02:c0:17:a4:03:6b',
      from: 'AP-01',
      to: 'AP-02',
      cause: 'tx_power_drop',
      txPowerDbm: 8,
    },
  ]);
});

it('offers no cause from an access point without SNMP and clears one on the switch', async () => {
  const user = userEvent.setup();
  render(wifi);
  await user.click(screen.getByTestId('add-timeline'));
  await user.click(screen.getByTestId('add-roam'));
  await user.selectOptions(screen.getByLabelText('Cause'), 'radio_down');
  await user.selectOptions(screen.getByLabelText('From access point'), 'AP-02');
  expect(screen.getByLabelText('Cause')).toHaveValue('');
  expect(screen.getByLabelText('To access point')).toHaveValue('AP-01');
  expect(screen.getByRole('option', { name: 'Old radio down' })).toBeDisabled();
});

it('keeps imported roams through an unrelated edit and save', async () => {
  const user = userEvent.setup();
  render(`${wifi}behavior_timelines:
  - name: Rounds
    repeat_count: 1
    phases:
      - name: Walk
        duration_ms: 30000
        roams:
          - {station: "02:c0:17:a4:03:6b", from: AP-01, to: AP-02, cause: radio_down}
`);
  const repetitions = screen.getByLabelText('Repetitions');
  await user.clear(repetitions);
  await user.type(repetitions, '3');
  await user.click(screen.getByTestId('save-behaviors'));
  await waitFor(() => expect(replace).toHaveBeenCalledTimes(1));
  const [, , timelines] = replace.mock.calls[0] ?? [];
  expect(timelines[0].repeatCount).toBe(3);
  expect(timelines[0].phases[0].roams).toEqual([
    {
      station: '02:c0:17:a4:03:6b',
      from: 'AP-01',
      to: 'AP-02',
      cause: 'radio_down',
      txPowerDbm: 0,
    },
  ]);
});

it('says why a station cannot roam and shows nothing on a draft without Wi-Fi', async () => {
  const user = userEvent.setup();
  const { unmount } = render(wifi.replace(/ {2}- name: AP-02[\s\S]*$/, ''));
  await user.click(screen.getByTestId('add-timeline'));
  expect(screen.getByTestId('add-roam')).toBeDisabled();
  expect(screen.getByText(/author a second access point serving its SSID/)).toBeInTheDocument();
  unmount();
  render('devices:\n  - {name: switch-1, type: switch}\n');
  await user.click(screen.getByTestId('add-timeline'));
  expect(screen.queryByTestId('add-roam')).toBeNull();
});
