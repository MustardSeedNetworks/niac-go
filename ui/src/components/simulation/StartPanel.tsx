import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { Checkbox } from '@mustardseednetworks/ui-shared/Checkbox';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { useEffect, useRef, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { toActionError } from '../../api/actionError';
import { fetchInterfaces, startSimulation } from '../../api/client';
import { fetchLibraryNetworks } from '../../api/library-client';
import type { LibraryNetwork, NetworkInterface, SimulationRequest } from '../../api/types';
import { useActionPermission, useScope } from '../../contexts/ScopeContext';
import { useActionFailure } from '../../hooks/useActionFailure';
import { useApiResource } from '../../hooks/useApiResource';
import { useUsableInterfacesResource } from '../../hooks/usePageResources';
import { useSimulationStatus } from '../../hooks/useSimulationStatus';
import { useUIStore } from '../../stores/ui-store';
import { ActionButton } from '../../ui/ActionButton';
import { ActionFailure } from '../../ui/ActionFailure';
import { AccentLink, SmallText } from '../../ui/Typography';
import { fileToText } from '../../utils/file';
import { PreflightStep } from '../wizard/PreflightStep';
import { InterfacePicker } from './InterfacePicker';

/** The pack a first run shows when nothing was used before. */
export const DEMO_SCENARIO = 'hospital';

const LOOPBACK = new Set(['127.0.0.1', '::1']);

function connected(iface: NetworkInterface): boolean {
  return iface.present && iface.up && iface.link;
}

/**
 * The port to offer: the one picked or used last while the daemon still lists
 * it (the picker says when it is missing or down), else an approved port with
 * a link, else any port with a link and a non-loopback address. The daemon's
 * usable filter has already dropped tunnels and virtual links.
 */
export function defaultInterface(interfaces: NetworkInterface[], lastUsed: string): string {
  const pick =
    interfaces.find((iface) => iface.name === lastUsed) ??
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

export interface StartPanelProps {
  /** `dashboard` adds the way to the Simulation page; `page` is that page. */
  variant: 'dashboard' | 'page';
  /** A local file picked on the Simulation page, started instead of a scenario. */
  upload?: File | null;
  onClearUpload?: () => void;
  /** Runs after a start succeeds. */
  onStarted?: () => void;
}

/**
 * StartPanel — the one place a simulation is started, on the idle Dashboard
 * and at the top of the Simulation page: the port a tester plugs into, a
 * scenario, the connection and Start, together. Both picks default to what was
 * used last (else a connected port and the hospital demo), so a first run is
 * one click. The picks live in the UI store, so a scenario chosen from the
 * Simulation page's full list lands here. Binding, approval and preflight are
 * PreflightStep's.
 */
export function StartPanel({ variant, upload = null, onClearUpload, onStarted }: StartPanelProps) {
  const { t } = useTranslation('pages');
  const { simulationSettings, setSimulationSettings } = useUIStore();
  const { isAdmin } = useScope();
  const mayStart = !useActionPermission('start').disabled;
  const { refetch } = useSimulationStatus();
  // The usual list is the daemon's usable ports without loopback, wired first;
  // tunnels, bridges and the rest are one click away, for the rare lab that
  // needs them.
  const [showAllInterfaces, setShowAllInterfaces] = useState(false);
  const usable = useUsableInterfacesResource();
  const {
    data: everyData,
    loading: everyLoading,
    error: everyError,
    refetch: refetchEvery,
  } = useApiResource(fetchInterfaces, ['interfaces'], { enabled: showAllInterfaces });
  const interfaces = showAllInterfaces
    ? { data: everyData, loading: everyLoading, error: everyError, refetch: refetchEvery }
    : usable;
  const {
    data: networkData,
    loading: networksLoading,
    error: networksError,
    refetch: refetchNetworks,
  } = useApiResource(fetchLibraryNetworks, ['library', 'networks']);
  const [uploadText, setUploadText] = useState<string | null>(null);
  const [starting, setStarting] = useState(false);
  const [startError, setStartError] = useState<unknown>(undefined);

  // Why the picked file could not be read; it stays until another is picked.
  const readFailure = useActionFailure([upload]);
  // A ref, so the read runs once per file rather than once per render.
  const failRead = useRef(readFailure.setError);
  failRead.current = readFailure.setError;
  useEffect(() => {
    let current = true;
    setUploadText(null);
    if (upload) {
      fileToText(upload).then(
        (text) => {
          if (current) setUploadText(text);
        },
        () => {
          if (current) {
            failRead.current({
              message: t('startPanel.readFailed', { name: upload.name }),
              hint: t('startPanel.readFailedHint'),
            });
          }
        },
      );
    }
    return () => {
      current = false;
    };
  }, [upload, t]);

  const interfaceList = (interfaces.data?.interfaces ?? []).filter(
    (entry) => showAllInterfaces || entry.kind !== 'loopback',
  );
  const networkList = (networkData ?? []).filter((network) => network.valid);
  const iface = defaultInterface(interfaceList, simulationSettings.selectedInterface);
  const scenario = defaultScenario(networkList, simulationSettings.configName);
  const picked = networkList.find((network) => network.name === scenario);

  const request: SimulationRequest | null = !iface
    ? null
    : upload
      ? uploadText === null
        ? null
        : { interface: iface, configData: uploadText }
      : scenario
        ? { interface: iface, scenarioName: scenario }
        : null;

  const start = async (payload: SimulationRequest) => {
    setStarting(true);
    setStartError(undefined);
    try {
      await startSimulation(payload);
      setSimulationSettings(
        upload
          ? { selectedInterface: payload.interface }
          : {
              selectedInterface: payload.interface,
              configSource: 'userConfig',
              configName: scenario,
            },
      );
      onStarted?.();
      await refetch();
    } catch (err) {
      setStartError(err);
    } finally {
      setStarting(false);
    }
  };

  const loading = interfaces.loading || networksLoading;

  return (
    <Card
      title={t('startPanel.title')}
      // The Simulation page's own description already says this.
      subtitle={variant === 'dashboard' ? t('startPanel.subtitle') : undefined}
      data-testid="start-panel"
    >
      <div className="stack">
        <div className="grid gap-default md:grid-cols-2">
          <div className="stack-xs">
            <InterfacePicker
              interfaces={interfaceList}
              loading={interfaces.loading}
              value={iface}
              onChange={(event) => {
                setSimulationSettings({ selectedInterface: event.target.value });
                setStartError(undefined);
              }}
              canApprove={isAdmin}
            />
            <Checkbox
              checked={showAllInterfaces}
              onChange={setShowAllInterfaces}
              label={t('startPanel.showAllInterfaces')}
              data-testid="start-panel-show-all-interfaces"
            />
            {interfaces.data && interfaceList.length === 0 && (
              <SmallText className="text-status-warning-strong">
                {t('startPanel.noInterfaces')}
              </SmallText>
            )}
          </div>

          <div className="stack-xs">
            <label htmlFor="start-panel-scenario" className="block text-xs text-text-muted">
              {t('startPanel.scenarioStep')}
            </label>
            {upload ? (
              <div className="flex items-center gap-default" data-testid="start-panel-upload">
                <span className="min-w-0 truncate text-sm text-text-primary">
                  {t('startPanel.uploadOption', { name: upload.name })}
                </span>
                <Button variant="link" size="sm" onClick={onClearUpload}>
                  {t('startPanel.clearUpload')}
                </Button>
              </div>
            ) : (
              <Select
                id="start-panel-scenario"
                data-testid="start-panel-scenario"
                value={scenario}
                disabled={networkList.length === 0}
                onChange={(event) => {
                  setSimulationSettings({
                    configSource: 'userConfig',
                    configName: event.target.value,
                  });
                  setStartError(undefined);
                }}
              >
                {networkList.map((network) => (
                  <option key={network.name} value={network.name}>
                    {network.name === DEMO_SCENARIO
                      ? t('startPanel.demoOption', {
                          name: network.name,
                          count: network.deviceCount,
                        })
                      : t('startPanel.scenarioOption', {
                          name: network.name,
                          count: network.deviceCount,
                        })}
                  </option>
                ))}
              </Select>
            )}
            <SmallText
              className="line-clamp-2 text-text-muted"
              data-testid="start-panel-scenario-help"
            >
              {upload
                ? t('startPanel.uploadHelp')
                : (picked?.description ?? t('startPanel.scenarioHelp'))}
            </SmallText>
          </div>
        </div>

        {/* A list that cannot be read says why, with a retry, rather than
            leaving an empty picker. */}
        <ActionFailure
          error={interfaces.error ? toActionError(interfaces.error) : null}
          onRetry={() => void interfaces.refetch()}
          data-testid="start-panel-interfaces-error"
        />
        <ActionFailure
          error={networksError ? toActionError(networksError) : null}
          onRetry={() => void refetchNetworks()}
          data-testid="start-panel-scenarios-error"
        />
        <ActionFailure error={readFailure.error} data-testid="start-panel-upload-error" />

        {/* On a phone the interface and scenario notes can run long; Start
            stays in a bar at the bottom of the screen while the card shows. */}
        <div
          className="max-sm:sticky max-sm:bottom-0 max-sm:z-10 max-sm:border-t max-sm:border-hairline max-sm:bg-surface-raised max-sm:py-3"
          data-testid="start-panel-actions"
        >
          {loading ? (
            <SmallText>{t('startPanel.loading')}</SmallText>
          ) : !mayStart ? (
            // A token that may not start sees Start and why, without the
            // binding lookup it is not allowed to make.
            <ActionButton variant="primary" action="start" data-testid="wizard-preflight-start">
              {t('newSimWizard.preflight.startLabel')}
            </ActionButton>
          ) : request ? (
            <PreflightStep
              key={`${iface}/${upload ? upload.name : scenario}`}
              layout="quick"
              request={request}
              onStart={(payload) => void start(payload)}
              starting={starting}
              startError={startError}
              onBindingChange={() => setStartError(undefined)}
            />
          ) : (
            <SmallText>{t('startPanel.pickBoth')}</SmallText>
          )}
        </div>

        {variant === 'dashboard' && (
          <AccentLink to="/runtime" className="text-sm" data-testid="start-panel-more">
            {t('startPanel.moreOptions')}
          </AccentLink>
        )}
      </div>
    </Card>
  );
}
