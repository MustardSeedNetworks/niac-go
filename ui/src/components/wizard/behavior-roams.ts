import type { DraftBehaviorRoam } from '../../api/behavior-timeline-types';
import type { DraftWifiModel, DraftWifiStation } from './draft-topology';

// Why a roam cannot be saved, mirroring the daemon's validateBehaviorRoams so
// the composer says it before the save does. Whether the station is on `from`
// when the phase starts depends on the phases before it; the daemon refuses
// that one at run time, as it does for a YAML file.
export type RoamProblem =
  | 'station'
  | 'duplicateStation'
  | 'sameAccessPoint'
  | 'ssid'
  | 'causeNeedsSnmp'
  | 'txPower';

// One spelling per address, so "02-C0-17-A4-03-6B" and "02:c0:17:a4:03:6b"
// are the same station, as they are to the daemon's net.ParseMAC.
const macKey = (mac: string) => mac.toLowerCase().replace(/[^0-9a-f]/g, '');

export const authoredStation = (wifi: DraftWifiModel, mac: string): DraftWifiStation | undefined =>
  wifi.stations.find((station) => macKey(station.mac) === macKey(mac));

export const accessPointsServing = (wifi: DraftWifiModel, ssid: string) =>
  Object.entries(wifi.accessPoints)
    .filter(([, accessPoint]) => accessPoint.radios.some((radio) => radio.ssid === ssid))
    .map(([name]) => name);

// Stations with somewhere to go: a second access point serving their SSID.
export const roamableStations = (wifi: DraftWifiModel) =>
  wifi.stations.filter((station) => accessPointsServing(wifi, station.ssid).length > 1);

// The highest power a tx_power_drop on `accessPoint` may lower to: below every
// radio there serving the SSID, because which one the station is on is only
// known at run time.
export const highestDropDbm = (wifi: DraftWifiModel, accessPoint: string, ssid: string) =>
  Math.min(
    30,
    ...(wifi.accessPoints[accessPoint]?.radios ?? [])
      .filter((radio) => radio.ssid === ssid)
      .map((radio) => radio.txPowerDbm - 1),
  );

export function roamProblem(
  wifi: DraftWifiModel,
  roam: DraftBehaviorRoam,
  earlier: DraftBehaviorRoam[],
): RoamProblem | null {
  const station = authoredStation(wifi, roam.station);
  if (!station) return 'station';
  if (earlier.some((other) => macKey(other.station) === macKey(roam.station)))
    return 'duplicateStation';
  if (roam.from === roam.to) return 'sameAccessPoint';
  const serving = accessPointsServing(wifi, station.ssid);
  if (!serving.includes(roam.from) || !serving.includes(roam.to)) return 'ssid';
  if (roam.cause === '') return roam.txPowerDbm === 0 ? null : 'txPower';
  if (!wifi.accessPoints[roam.from]?.snmp) return 'causeNeedsSnmp';
  if (roam.cause === 'radio_down') return roam.txPowerDbm === 0 ? null : 'txPower';
  const highest = highestDropDbm(wifi, roam.from, station.ssid);
  return Number.isInteger(roam.txPowerDbm) && roam.txPowerDbm >= 1 && roam.txPowerDbm <= highest
    ? null
    : 'txPower';
}

export const validBehaviorRoams = (wifi: DraftWifiModel, roams: DraftBehaviorRoam[]) =>
  roams.every((roam, index) => roamProblem(wifi, roam, roams.slice(0, index)) === null);
