import { Button } from '@mustardseednetworks/ui-shared/Button';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { Trash2 } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import type { DraftBehaviorPhase, DraftBehaviorTraffic } from '../../api/library-client';
import { iconSizes } from '../../constants/sizes';
import { BehaviorFaultAction } from './BehaviorFaultAction';
import { BehaviorOneShotActions } from './BehaviorOneShotActions';
import { BehaviorRoams } from './BehaviorRoams';
import type { DraftTopologyModel } from './draft-topology';

interface Option {
  value: string;
  label: string;
}

interface BehaviorPhaseActionsProps {
  dhcpDevices: string[];
  phase: DraftBehaviorPhase;
  deviceOptions: Option[];
  deviceActions: DraftTopologyModel['deviceActions'];
  wifi: DraftTopologyModel['wifi'];
  interfaceOptions: (device: string) => Option[];
  firstDevice: string;
  firstInterface: string;
  onChange: (phase: DraftBehaviorPhase) => void;
}

export function BehaviorPhaseActions({
  dhcpDevices,
  phase,
  deviceOptions,
  deviceActions,
  wifi,
  interfaceOptions,
  firstDevice,
  firstInterface,
  onChange,
}: BehaviorPhaseActionsProps) {
  const { t } = useTranslation('pages');
  const updateTraffic = (
    index: number,
    update: (item: DraftBehaviorTraffic) => DraftBehaviorTraffic,
  ) =>
    onChange({
      ...phase,
      traffic: phase.traffic.map((item, itemIndex) => (itemIndex === index ? update(item) : item)),
    });

  return (
    <>
      <BehaviorOneShotActions
        actions={phase.actions}
        deviceOptions={deviceOptions}
        deviceActions={deviceActions}
        onChange={(actions) => onChange({ ...phase, actions })}
      />
      <BehaviorRoams
        roams={phase.roams}
        wifi={wifi}
        onChange={(roams) => onChange({ ...phase, roams })}
      />
      {phase.traffic.map((action, actionIndex) => (
        <div
          key={`traffic-${actionIndex}`}
          className="grid gap-default md:grid-cols-[1fr_1fr_1fr_auto] md:items-end"
        >
          <FormField label={t('newSimWizard.behaviors.device')}>
            {(control) => (
              <Select
                {...control}
                value={action.device}
                options={deviceOptions}
                onValueChange={(device) =>
                  updateTraffic(actionIndex, (item) => ({
                    ...item,
                    device,
                    interface: interfaceOptions(device)[0]?.value ?? '',
                  }))
                }
              />
            )}
          </FormField>
          <FormField label={t('newSimWizard.behaviors.interface')}>
            {(control) => (
              <Select
                {...control}
                value={action.interface}
                options={interfaceOptions(action.device)}
                onValueChange={(interfaceName) =>
                  updateTraffic(actionIndex, (item) => ({ ...item, interface: interfaceName }))
                }
              />
            )}
          </FormField>
          <FormField label={t('newSimWizard.behaviors.utilization')}>
            {(control) => (
              <Input
                {...control}
                type="number"
                min={1}
                max={100}
                value={action.utilization}
                onChange={(event) =>
                  updateTraffic(actionIndex, (item) => ({
                    ...item,
                    utilization: Number(event.target.value),
                  }))
                }
              />
            )}
          </FormField>
          <Button
            variant="destructive"
            aria-label={t('newSimWizard.behaviors.removeTraffic')}
            onClick={() =>
              onChange({
                ...phase,
                traffic: phase.traffic.filter((_, item) => item !== actionIndex),
              })
            }
          >
            <Trash2 className={iconSizes.md} />
          </Button>
        </div>
      ))}

      {phase.faults.map((action, actionIndex) => (
        <BehaviorFaultAction
          dhcpDevices={dhcpDevices}
          key={`fault-${actionIndex}`}
          action={action}
          deviceOptions={deviceOptions}
          interfaceOptions={interfaceOptions}
          onChange={(updated) =>
            onChange({
              ...phase,
              faults: phase.faults.map((item, index) => (index === actionIndex ? updated : item)),
            })
          }
          onRemove={() =>
            onChange({ ...phase, faults: phase.faults.filter((_, index) => index !== actionIndex) })
          }
        />
      ))}

      <div className="flex flex-wrap gap-tight">
        <Button
          variant="secondary"
          size="sm"
          disabled={!firstDevice}
          data-testid="add-device-fault"
          onClick={() =>
            onChange({
              ...phase,
              faults: [...phase.faults, { device: firstDevice, type: 'latency', value: 100 }],
            })
          }
        >
          {t('newSimWizard.behaviors.addDeviceFault')}
        </Button>
        <Button
          variant="secondary"
          size="sm"
          disabled={!firstDevice || !firstInterface}
          onClick={() =>
            onChange({
              ...phase,
              traffic: [
                ...phase.traffic,
                { device: firstDevice, interface: firstInterface, utilization: 75 },
              ],
            })
          }
        >
          {t('newSimWizard.behaviors.addTraffic')}
        </Button>
        <Button
          variant="secondary"
          size="sm"
          disabled={!firstDevice || !firstInterface}
          onClick={() =>
            onChange({
              ...phase,
              faults: [
                ...phase.faults,
                {
                  device: firstDevice,
                  interface: firstInterface,
                  type: 'packet_discards',
                  value: 5,
                },
              ],
            })
          }
          data-testid="add-interface-fault"
        >
          {t('newSimWizard.behaviors.addFault')}
        </Button>
      </div>
    </>
  );
}
