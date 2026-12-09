import { useState } from 'react';
import { useTranslation } from 'react-i18next';
import { startSimulation } from '../../api/client';
import { fetchLibraryNetworks } from '../../api/library-client';
import type { LibraryNetwork, NetworkInterface, SimulationRequest } from '../../api/types';
import { useApiResource } from '../../hooks/useApiResource';
import { useUsableInterfacesResource } from '../../hooks/usePageResources';
import { useSimulationStatus } from '../../hooks/useSimulationStatus';
import { Card } from '../../shared/Card';
import { useUIStore } from '../../stores/ui-store';
import { AccentLink, SmallText } from '../../ui/Typography';
import { PreflightStep } from '../wizard/PreflightStep';

/** The pack a first run shows when nothing was used before. */
export const DEMO_SCENARIO = 'hospital';

const LOOPBACK = new Set(['127.0.0.1', '::1']);

function connected(iface: NetworkInterface): boolean {
  return iface.present && iface.up && iface.link;
}

/**
 * The port to offer first: the one used last, else an approved port with a
 * link, else any port with a link and a non-loopback address. The daemon's
 * usable filter has already dropped tunnels and virtual links.
 */
export function defaultInterface(interfaces: NetworkInterface[], lastUsed: string): string {
  const pick =
    interfaces.find((iface) => iface.name === lastUsed && iface.present) ??
    interfaces.find((iface) => iface.approved.length > 0 && connected(iface)) ??
    interfaces.find(
      (iface) => connected(iface) && iface.addresses.some((address) => !LOOPBACK.has(address)),
    ) ??
    interfaces[0];
  return pick?.name ?? '';
}

/** The scenario to offer first: the one used last, else the demo pack. */
export function defaultScenario(networks: LibraryNetwork[], lastUsed: string): string {
  const valid = networks.filter((network) => network.valid);
  const pick =
    valid.find((network) => network.name === lastUsed) ??
    valid.find((network) => network.name === DEMO_SCENARIO) ??
    valid[0];
  return pick?.name ?? '';
}

const selectClass =
  'w-full rounded border border-surface-border bg-bg-elevated px-3 py-row text-sm text-text-primary';

/**
 * QuickStart — the idle Dashboard's three steps: the port a tester plugs into,
 * a scenario, Start. Both picks default to what was used last (else a
 * connected port and the hospital demo), so a first run is one click; the
 * binding, approval and preflight are PreflightStep's, the same ones the
 * Simulation page runs.
 */
export function QuickStart() {
  const { t } = useTranslation('pages');
  const { simulationSettings, setSimulationSettings } = useUIStore();
  const { refetch } = useSimulationStatus();
  const interfaces = useUsableInterfacesResource();
  const networks = useApiResource(fetchLibraryNetworks, ['library', 'networks']);
  const [pickedInterface, setPickedInterface] = useState<string | null>(null);
  const [pickedScenario, setPickedScenario] = useState<string | null>(null);
  const [starting, setStarting] = useState(false);
  const [startError, setStartError] = useState<unknown>(undefined);

  const interfaceList = interfaces.data?.interfaces ?? [];
  const networkList = (networks.data ?? []).filter((network) => network.valid);
  const iface =
    pickedInterface ?? defaultInterface(interfaceList, simulationSettings.selectedInterface);
  const scenario = pickedScenario ?? defaultScenario(networkList, simulationSettings.configName);
  const picked = networkList.find((network) => network.name === scenario);

  const linkLabel = (entry: NetworkInterface) =>
    !entry.present || !entry.up
      ? t('runtime.now.linkDown')
      : entry.link
        ? t('runtime.now.linkUp')
        : t('runtime.now.linkNone');

  const start = async (request: SimulationRequest) => {
    setStarting(true);
    setStartError(undefined);
    try {
      await startSimulation(request);
      setSimulationSettings({
        selectedInterface: request.interface,
        configSource: 'userConfig',
        configName: scenario,
      });
      await refetch();
    } catch (err) {
      setStartError(err);
    } finally {
      setStarting(false);
    }
  };

  const loading = interfaces.loading || networks.loading;

  return (
    <Card
      title={t('dashboard.quickStart.title')}
      subtitle={t('dashboard.quickStart.subtitle')}
      data-testid="quick-start"
    >
      <div className="stack-lg">
        <div className="grid gap-comfortable md:grid-cols-2">
          <label htmlFor="quick-start-interface" className="stack-xs">
            <span className="text-sm font-semibold text-text-primary">
              {t('dashboard.quickStart.interfaceStep')}
            </span>
            <select
              id="quick-start-interface"
              data-testid="quick-start-interface"
              value={iface}
              disabled={interfaceList.length === 0}
              onChange={(event) => {
                setPickedInterface(event.target.value);
                setStartError(undefined);
              }}
              className={selectClass}
            >
              {interfaceList.map((entry) => (
                <option key={entry.name} value={entry.name}>
                  {t('dashboard.quickStart.interfaceOption', {
                    name: entry.name,
                    state: linkLabel(entry),
                  })}
                </option>
              ))}
            </select>
            <SmallText className="text-text-muted">
              {interfaces.data && interfaceList.length === 0
                ? t('dashboard.quickStart.noInterfaces')
                : t('dashboard.quickStart.interfaceHelp')}
            </SmallText>
          </label>

          <label htmlFor="quick-start-scenario" className="stack-xs">
            <span className="text-sm font-semibold text-text-primary">
              {t('dashboard.quickStart.scenarioStep')}
            </span>
            <select
              id="quick-start-scenario"
              data-testid="quick-start-scenario"
              value={scenario}
              disabled={networkList.length === 0}
              onChange={(event) => {
                setPickedScenario(event.target.value);
                setStartError(undefined);
              }}
              className={selectClass}
            >
              {networkList.map((network) => (
                <option key={network.name} value={network.name}>
                  {network.name === DEMO_SCENARIO
                    ? t('dashboard.quickStart.demoOption', {
                        name: network.name,
                        count: network.deviceCount,
                      })
                    : t('dashboard.quickStart.scenarioOption', {
                        name: network.name,
                        count: network.deviceCount,
                      })}
                </option>
              ))}
            </select>
            <SmallText className="text-text-muted" data-testid="quick-start-scenario-help">
              {picked?.description ?? t('dashboard.quickStart.scenarioHelp')}
            </SmallText>
          </label>
        </div>

        <div className="stack-xs">
          <span className="text-sm font-semibold text-text-primary">
            {t('dashboard.quickStart.startStep')}
          </span>
          {loading ? (
            <SmallText>{t('dashboard.quickStart.loading')}</SmallText>
          ) : iface && scenario ? (
            <PreflightStep
              key={`${iface}/${scenario}`}
              layout="quick"
              request={{ interface: iface, scenarioName: scenario }}
              onStart={(request) => void start(request)}
              starting={starting}
              startError={startError}
              onBindingChange={() => setStartError(undefined)}
            />
          ) : (
            <SmallText>{t('dashboard.quickStart.pickBoth')}</SmallText>
          )}
        </div>

        <AccentLink to="/runtime" className="text-sm" data-testid="quick-start-more">
          {t('dashboard.quickStart.moreOptions')}
        </AccentLink>
      </div>
    </Card>
  );
}
