import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { Trash2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { type DraftBehaviorRoam, isRoamCause, roamCauses } from '../../api/behavior-timeline-types';
import { iconSizes } from '../../constants/sizes';
import { SmallText } from '../../ui/Typography';
import {
  accessPointsServing,
  authoredStation,
  highestDropDbm,
  type RoamProblem,
  roamableStations,
  roamProblem,
} from './behavior-roams';
import type { DraftWifiModel } from './draft-topology';

interface BehaviorRoamsProps {
  roams: DraftBehaviorRoam[];
  wifi: DraftWifiModel;
  onChange: (roams: DraftBehaviorRoam[]) => void;
}

// A roam starting from where the station is authored, to the next access point
// serving its SSID. Earlier phases may have moved it, so `from` stays editable.
function roamFor(wifi: DraftWifiModel, station: string): DraftBehaviorRoam {
  const authored = authoredStation(wifi, station);
  const from = authored?.accessPoint ?? '';
  const to = authored
    ? (accessPointsServing(wifi, authored.ssid).find((name) => name !== from) ?? '')
    : '';
  return { station, from, to, cause: '', txPowerDbm: 0 };
}

export function BehaviorRoams({ roams, wifi, onChange }: BehaviorRoamsProps) {
  const { t } = useTranslation('pages');
  const stations = roamableStations(wifi);
  const stationOptions = stations.map((station) => ({
    value: station.mac,
    label: t('newSimWizard.behaviors.roamStationOption', {
      mac: station.mac,
      ssid: station.ssid,
      accessPoint: station.accessPoint,
    }),
  }));
  const causeLabels: Record<(typeof roamCauses)[number], string> = {
    radio_down: t('newSimWizard.behaviors.roamCauses.radio_down'),
    tx_power_drop: t('newSimWizard.behaviors.roamCauses.tx_power_drop'),
  };
  const problemCopy = (problem: RoamProblem, accessPoint: string): string =>
    ({
      station: t('newSimWizard.behaviors.roamProblems.station'),
      duplicateStation: t('newSimWizard.behaviors.roamProblems.duplicateStation'),
      sameAccessPoint: t('newSimWizard.behaviors.roamProblems.sameAccessPoint'),
      ssid: t('newSimWizard.behaviors.roamProblems.ssid'),
      causeNeedsSnmp: t('newSimWizard.behaviors.roamProblems.causeNeedsSnmp', { accessPoint }),
      txPower: t('newSimWizard.behaviors.roamProblems.txPower', { accessPoint }),
    })[problem];
  const update = (index: number, roam: DraftBehaviorRoam) =>
    onChange(roams.map((current, item) => (item === index ? roam : current)));
  // A draft with no wireless clients has nothing to roam; say nothing.
  if (wifi.stations.length === 0 && roams.length === 0) return null;

  return (
    <>
      {roams.map((roam, index) => {
        const station = authoredStation(wifi, roam.station);
        const serving = station ? accessPointsServing(wifi, station.ssid) : [];
        const options = (exclude: string) =>
          serving.filter((name) => name !== exclude).map((name) => ({ value: name, label: name }));
        const fromSnmp = wifi.accessPoints[roam.from]?.snmp === true;
        const problem = roamProblem(wifi, roam, roams.slice(0, index));
        return (
          <div key={`roam-${index}`} data-testid="behavior-roam" className="stack">
            <div className="grid gap-default md:grid-cols-[2fr_1fr_1fr_1.5fr_auto] md:items-end">
              <FormField label={t('newSimWizard.behaviors.roamStation')}>
                {(control) => (
                  <Select
                    {...control}
                    value={roam.station}
                    options={
                      station
                        ? stationOptions
                        : [
                            { value: roam.station, label: roam.station, disabled: true },
                            ...stationOptions,
                          ]
                    }
                    onValueChange={(mac) => update(index, roamFor(wifi, mac))}
                  />
                )}
              </FormField>
              <FormField label={t('newSimWizard.behaviors.roamFrom')}>
                {(control) => (
                  <Select
                    {...control}
                    value={roam.from}
                    options={options('')}
                    onValueChange={(from) =>
                      update(index, {
                        ...roam,
                        from,
                        to: roam.to === from ? (options(from)[0]?.value ?? '') : roam.to,
                        cause: wifi.accessPoints[from]?.snmp ? roam.cause : '',
                        txPowerDbm: wifi.accessPoints[from]?.snmp ? roam.txPowerDbm : 0,
                      })
                    }
                  />
                )}
              </FormField>
              <FormField label={t('newSimWizard.behaviors.roamTo')}>
                {(control) => (
                  <Select
                    {...control}
                    value={roam.to}
                    options={options(roam.from)}
                    onValueChange={(to) => update(index, { ...roam, to })}
                  />
                )}
              </FormField>
              <FormField label={t('newSimWizard.behaviors.roamCause')}>
                {(control) => (
                  <Select
                    {...control}
                    value={roam.cause}
                    options={[
                      { value: '', label: t('newSimWizard.behaviors.roamCauses.none') },
                      ...roamCauses.map((cause) => ({
                        value: cause,
                        label: causeLabels[cause],
                        disabled: !fromSnmp,
                      })),
                    ]}
                    onValueChange={(cause) => {
                      const next = isRoamCause(cause) ? cause : '';
                      update(index, {
                        ...roam,
                        cause: next,
                        txPowerDbm:
                          next === 'tx_power_drop' && station
                            ? highestDropDbm(wifi, roam.from, station.ssid)
                            : 0,
                      });
                    }}
                  />
                )}
              </FormField>
              <Button
                variant="destructive"
                aria-label={t('newSimWizard.behaviors.removeRoam')}
                data-testid="remove-roam"
                onClick={() => onChange(roams.filter((_, item) => item !== index))}
              >
                <Trash2 className={iconSizes.md} />
              </Button>
            </div>
            {roam.cause === 'tx_power_drop' && station && (
              <FormField
                className="md:max-w-xs"
                label={t('newSimWizard.behaviors.roamTxPower', {
                  highest: highestDropDbm(wifi, roam.from, station.ssid),
                })}
              >
                {(control) => (
                  <Input
                    {...control}
                    type="number"
                    min={1}
                    max={highestDropDbm(wifi, roam.from, station.ssid)}
                    value={roam.txPowerDbm}
                    onChange={(event) =>
                      update(index, { ...roam, txPowerDbm: Number(event.target.value) })
                    }
                  />
                )}
              </FormField>
            )}
            {problem && (
              <SmallText role="alert" data-testid="roam-problem">
                {problemCopy(problem, roam.from)}
              </SmallText>
            )}
          </div>
        );
      })}
      {roams.length > 0 && <SmallText>{t('newSimWizard.behaviors.roamEffect')}</SmallText>}
      <div className="flex flex-wrap items-center gap-tight">
        <Button
          variant="secondary"
          size="sm"
          disabled={stations.length === 0}
          data-testid="add-roam"
          onClick={() => onChange([...roams, roamFor(wifi, stations[0]?.mac ?? '')])}
        >
          {t('newSimWizard.behaviors.addRoam')}
        </Button>
        {stations.length === 0 && wifi.stations.length > 0 && (
          <SmallText className="text-text-muted">
            {t('newSimWizard.behaviors.roamNeedsSecondAccessPoint')}
          </SmallText>
        )}
      </div>
    </>
  );
}
