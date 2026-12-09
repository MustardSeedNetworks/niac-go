import { describe, expect, it } from 'vitest';
import type { DraftBehaviorRoam } from '../../api/behavior-timeline-types';
import {
  highestDropDbm,
  roamableStations,
  roamProblem,
  validBehaviorRoams,
} from './behavior-roams';
import { parseDraftTopology } from './draft-topology';

// AP-01 serves SNMP and carries the station on clinic-corp at 17 and 14 dBm;
// AP-02 serves clinic-corp without SNMP; AP-03 serves only clinic-guest.
const { wifi } = parseDraftTopology(`
devices:
  - name: AP-01
    type: ap
    snmp_agent: {community: public}
    wifi:
      radios:
        - interface: Dot11Radio0
          ssid: clinic-corp
          tx_power_dbm: 17
          clients:
            - {mac: "02:C0:17:A4:03:6B"}
        - {interface: Dot11Radio1, ssid: clinic-corp, tx_power_dbm: 14}
  - name: AP-02
    type: ap
    wifi:
      radios:
        - {interface: Dot11Radio0, ssid: clinic-corp, tx_power_dbm: 20}
  - name: AP-03
    type: ap
    snmp_agent: {community: public}
    wifi:
      radios:
        - interface: Dot11Radio0
          ssid: clinic-guest
          tx_power_dbm: 17
          clients:
            - {mac: "02:c0:17:a4:03:99"}
`);

const roam = (overrides: Partial<DraftBehaviorRoam> = {}): DraftBehaviorRoam => ({
  station: '02:c0:17:a4:03:6b',
  from: 'AP-01',
  to: 'AP-02',
  cause: '',
  txPowerDbm: 0,
  ...overrides,
});

describe('behavior roams', () => {
  it('reads stations and access points from the authored Wi-Fi', () => {
    expect(wifi.stations).toEqual([
      { mac: '02:C0:17:A4:03:6B', ssid: 'clinic-corp', accessPoint: 'AP-01' },
      { mac: '02:c0:17:a4:03:99', ssid: 'clinic-guest', accessPoint: 'AP-03' },
    ]);
    expect(wifi.accessPoints['AP-01']?.snmp).toBe(true);
    expect(wifi.accessPoints['AP-02']?.snmp).toBe(false);
  });

  it('offers only stations with a second access point on their SSID', () => {
    expect(roamableStations(wifi).map((station) => station.mac)).toEqual(['02:C0:17:A4:03:6B']);
  });

  it('caps a power drop below every radio serving the SSID', () => {
    expect(highestDropDbm(wifi, 'AP-01', 'clinic-corp')).toBe(13);
    expect(highestDropDbm(wifi, 'AP-02', 'clinic-corp')).toBe(19);
  });

  it.each<[string, Partial<DraftBehaviorRoam>, ReturnType<typeof roamProblem>]>([
    ['a plain roam, MAC spelled differently', { station: '02-c0-17-a4-03-6b' }, null],
    ['radio down from an SNMP access point', { cause: 'radio_down' }, null],
    ['a power drop below both radios', { cause: 'tx_power_drop', txPowerDbm: 13 }, null],
    ['an unauthored station', { station: '02:00:00:00:00:01' }, 'station'],
    ['the same access point', { to: 'AP-01' }, 'sameAccessPoint'],
    ['an access point off the SSID', { to: 'AP-03' }, 'ssid'],
    [
      'a cause on an access point without SNMP',
      { from: 'AP-02', to: 'AP-01', cause: 'radio_down' },
      'causeNeedsSnmp',
    ],
    [
      'a power that is no drop from the lower radio',
      { cause: 'tx_power_drop', txPowerDbm: 14 },
      'txPower',
    ],
    ['a power drop with no power', { cause: 'tx_power_drop', txPowerDbm: 0 }, 'txPower'],
    ['a power without a drop', { txPowerDbm: 8 }, 'txPower'],
  ])('judges %s', (_, overrides, problem) => {
    expect(roamProblem(wifi, roam(overrides), [])).toBe(problem);
  });

  it('refuses a station roaming twice in one phase', () => {
    expect(validBehaviorRoams(wifi, [roam()])).toBe(true);
    expect(roamProblem(wifi, roam({ station: '02:C0:17:A4:03:6B' }), [roam()])).toBe(
      'duplicateStation',
    );
    expect(validBehaviorRoams(wifi, [roam(), roam({ from: 'AP-02', to: 'AP-01' })])).toBe(false);
  });
});
