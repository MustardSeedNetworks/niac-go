import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { SegmentedControl } from '@mustardseednetworks/ui-shared/SegmentedControl';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { Network } from 'lucide-react';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { fetchHistory, fetchUsableInterfaces } from '../../api/client';
import type { ScenarioPack } from '../../api/scenario-client';
import type { LibraryNetwork, NetworkInterface, SimulationStatus } from '../../api/types';
import { iconSizes } from '../../constants/sizes';
import { SmallText } from '../../ui/Typography';
import { ConfigPicker } from '../simulation/ConfigPicker';
import { FleetGeneratorCard } from './FleetGeneratorCard';
import { ScenarioPackPicker } from './ScenarioPackPicker';
import {
  lastUsedInterface,
  selectableInterfaces,
  sessionsOnInterface,
  type WizardState,
} from './wizard-types';

interface StartingPointStepProps {
  state: WizardState;
  /** The daemon's current status, to warn when the chosen interface is taken. */
  activeSimulation: SimulationStatus | null;
  onSelectUserConfig: (config: LibraryNetwork) => void;
  onUpload: (file: File | null) => void;
  onSelectEmpty: () => void;
  onSelectFleet: () => void;
  onSelectPack: (pack: ScenarioPack) => void;
  onFleetChange: (request: WizardState['fleetRequest']) => void;
  onInterfaceChange: (iface: string) => void;
}

/**
 * Step 1 — pick a starting config (built-in scenario, saved config, local
 * upload, or blank) and the network interface the simulation will use after
 * authoring and preflight. The selected content is copied into a revisioned
 * draft; this step never changes the daemon's active configuration.
 */
export function StartingPointStep({
  state,
  activeSimulation,
  onSelectUserConfig,
  onUpload,
  onSelectEmpty,
  onSelectFleet,
  onSelectPack,
  onFleetChange,
  onInterfaceChange,
}: StartingPointStepProps) {
  const { t } = useTranslation('pages');
  const [interfaces, setInterfaces] = useState<NetworkInterface[]>([]);
  const [loading, setLoading] = useState(true);
  const [defaultInterface, setDefaultInterface] = useState('');
  const defaulted = useRef(false);
  const [tab, setTab] = useState<'start' | 'library'>('start');
  const sourceSwitch = useRef<HTMLDivElement>(null);
  // Switching from inside the panel moves focus to the chosen option, so a
  // keyboard user lands where the view changed.
  const focusSource = (value: 'start' | 'library') =>
    sourceSwitch.current?.querySelector<HTMLInputElement>(`input[value="${value}"]`)?.focus();
  const returnToStart = () => {
    setTab('start');
    focusSource('start');
  };
  const openLibrary = () => {
    setTab('library');
    focusSource('library');
  };

  useEffect(() => {
    let cancelled = false;
    // History only seeds the default, so its failure must not hide the
    // interfaces; an empty list still lets the daemon-mode warning upstream
    // explain what's missing.
    Promise.allSettled([fetchUsableInterfaces(), fetchHistory()]).then(([usable, history]) => {
      if (cancelled) return;
      const offered =
        usable.status === 'fulfilled' ? selectableInterfaces(usable.value.interfaces) : [];
      setInterfaces(offered);
      if (history.status === 'fulfilled' && Array.isArray(history.value)) {
        setDefaultInterface(lastUsedInterface(history.value, offered));
      }
      setLoading(false);
    });
    return () => {
      cancelled = true;
    };
  }, []);

  // One-shot, so an operator who clears the choice is not overruled.
  useEffect(() => {
    if (!defaultInterface || defaulted.current) return;
    defaulted.current = true;
    if (!state.selectedInterface) onInterfaceChange(defaultInterface);
  }, [defaultInterface, state.selectedInterface, onInterfaceChange]);

  const holders = sessionsOnInterface(activeSimulation, state.selectedInterface);

  const selection = {
    source:
      state.uploadFile || state.source === 'upload'
        ? ('upload' as const)
        : state.source === 'userConfig'
          ? state.source
          : null,
    name: state.uploadFile ? state.uploadFile.name : (state.userConfig?.name ?? ''),
  };

  return (
    <div className="stack-lg">
      <Card>
        <div className="stack">
          <div className="flex flex-wrap items-center gap-default">
            <Network className={`${iconSizes.lg} shrink-0 text-brand-accent`} />
            <div className="min-w-[14rem] flex-1">
              <label htmlFor="wizard-interface" className="block text-xs text-text-muted">
                {t('newSimWizard.start.interfaceLabel')}
              </label>
              <Select
                id="wizard-interface"
                data-testid="wizard-interface-select"
                value={state.selectedInterface}
                onChange={(e) => onInterfaceChange(e.target.value)}
                disabled={loading || interfaces.length === 0}
              >
                {loading && <option value="">{t('runtime.interfaceLoadingOption')}</option>}
                {!loading && interfaces.length === 0 && (
                  <option value="">{t('runtime.noUsableInterfaces')}</option>
                )}
                {!loading && interfaces.length > 0 && (
                  <option value="">{t('runtime.interfaceSelectPrompt')}</option>
                )}
                {interfaces.map((iface) => (
                  <option key={iface.name} value={iface.name}>
                    {iface.name}
                    {iface.addresses.length > 0 ? ` (${iface.addresses[0]})` : ''}
                  </option>
                ))}
              </Select>
            </div>
            <Button
              variant={state.source === 'empty' ? 'primary' : 'secondary'}
              data-testid="wizard-start-empty"
              data-wizard-source="empty"
              aria-pressed={state.source === 'empty'}
              onClick={onSelectEmpty}
            >
              {t('newSimWizard.start.startEmpty')}
            </Button>
          </div>
          {holders.length > 0 && (
            <SmallText
              data-testid="wizard-interface-in-use"
              role="status"
              className="block text-status-warning"
            >
              {t('newSimWizard.start.interfaceInUse', {
                interface: state.selectedInterface,
                sessions: holders.join(', '),
                count: holders.length,
              })}
            </SmallText>
          )}
          <SmallText className="block text-text-muted">{t('newSimWizard.start.help')}</SmallText>
        </div>
      </Card>

      <div ref={sourceSwitch}>
        <SegmentedControl
          label={t('newSimWizard.start.startingPoint')}
          value={tab}
          onChange={(value) => setTab(value === 'library' ? 'library' : 'start')}
          options={[
            {
              value: 'start',
              label: t('newSimWizard.start.startingPoint'),
              'data-testid': 'wizard-source-tab-start',
            },
            {
              value: 'library',
              label: t('newSimWizard.start.browseLibrary'),
              'data-testid': 'wizard-source-tab-library',
            },
          ]}
        />
      </div>
      <div id="wizard-source-panel" data-testid="wizard-source-panel" className="stack-lg">
        {tab === 'start' ? (
          <>
            <ScenarioPackPicker
              selectedPackId={state.source === 'generated' ? state.fleetPackId : null}
              onSelectPack={onSelectPack}
            />
            {selection.source && (
              // raw-control: a selectable card: no shared control renders a block of text as a toggle.
              <button
                type="button"
                data-wizard-source="library"
                aria-pressed="true"
                onClick={openLibrary}
                data-testid="wizard-selected-library"
                className="rounded border border-brand-accent bg-brand-primary/10 p-4 text-left text-text-primary focus-visible:outline-2 focus-visible:outline-brand-primary"
              >
                {t('newSimWizard.start.librarySelection', { name: selection.name })}
              </button>
            )}
            <FleetGeneratorCard
              request={state.fleetRequest}
              selected={state.source === 'generated' && state.fleetPackId === null}
              customizedFromPackId={
                state.source === 'generated' && state.fleetPackId === null
                  ? state.customizedFromPackId
                  : null
              }
              onChange={onFleetChange}
              onSelect={onSelectFleet}
            />
          </>
        ) : (
          <ConfigPicker
            selection={selection}
            onSelectUserConfig={(config) => {
              onSelectUserConfig(config);
              returnToStart();
            }}
            onUpload={(file) => {
              onUpload(file);
              if (file) returnToStart();
            }}
            uploadFile={state.uploadFile}
          />
        )}
      </div>
    </div>
  );
}
