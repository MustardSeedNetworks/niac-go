import { ButtonLink } from '@mustardseednetworks/ui-shared/Button';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { CategoryChip } from '@mustardseednetworks/ui-shared/CategoryChip';
import { ConfirmDialog } from '@mustardseednetworks/ui-shared/ConfirmDialog';
import type { RollupState } from '@mustardseednetworks/ui-shared/StatusRollup';
import type { TFunction } from 'i18next';
import {
  Activity,
  ChevronDown,
  ChevronRight,
  Eye,
  Network,
  Play,
  PlugZap,
  Square,
  Terminal,
  Zap,
} from 'lucide-react';
import { memo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import type { ErrorType, SimulationStatus } from '../api/types';
import { StartPanel } from '../components/simulation/StartPanel';
import { iconSizes } from '../constants/sizes';
import { useAppContext, useAppState } from '../contexts/AppContext';
import { useSimulationStatus } from '../hooks/useSimulationStatus';
import { useStopSimulation } from '../hooks/useStopSimulation';
import { ActionButton } from '../ui/ActionButton';
import { ActionFailure } from '../ui/ActionFailure';
import { useDialogLabels } from '../ui/dialogLabels';
import { linkTo } from '../ui/linkTo';
import { StatusRollup } from '../ui/StatusRollup';
import { AccentLink, H2 } from '../ui/Typography';
import { formatNumber, formatTime, formatUptime } from '../utils/format';
import { WhatsHappeningNow } from './runtime/WhatsHappeningNow';

/**
 * quickActions is the destination list, not the copy: each tile is named by
 * the title of the page it opens, read from the same locale key the page
 * header renders, so the dashboard cannot call a page something the page does
 * not call itself (#2186). Only the one-line description is written here.
 * DashboardPage.test.tsx resolves each tile's expected name from its `path`,
 * so a `titleKey` naming a different page fails there, and it holds the page's
 * own rule that one label may not appear twice (see the rollup action below).
 */
const quickActions = [
  {
    path: '/traffic',
    titleKey: 'traffic.title',
    icon: PlugZap,
    iconClass: 'text-status-warning',
    tileClass: 'bg-status-warning/20',
    descriptionKey: 'dashboard.quickActions.faultInjectionDescription',
  },
  {
    path: '/debug',
    titleKey: 'debug.title',
    icon: Terminal,
    iconClass: 'text-brand-accent',
    tileClass: 'bg-brand-primary/20',
    descriptionKey: 'dashboard.quickActions.debugConsoleDescription',
  },
  {
    path: '/topology',
    titleKey: 'topology.title',
    icon: Network,
    iconClass: 'text-status-success',
    tileClass: 'bg-status-success/20',
    descriptionKey: 'dashboard.quickActions.viewTopologyDescription',
  },
] as const;

/**
 * Dashboard Page - Command Center
 *
 * What is running, what a tester plugged into it sees, and how to stop it.
 */
export function DashboardPage() {
  const { t } = useTranslation('pages');
  const dialogLabels = useDialogLabels();
  const { data: history } = useAppState('history');
  const { data: errorInfo } = useAppState('errorTypes');
  const { data: simStatus, loading: simLoading } = useSimulationStatus();
  const { selectedSession } = useAppContext();
  const stop = useStopSimulation();
  const [showErrorCatalog, setShowErrorCatalog] = useState(false);

  // The scenario this browser is looking at: the header switcher's pick, or
  // the daemon's only one.
  const running = selectedSession ?? (simStatus?.running ? simStatus : null);
  const uptimeSeconds = running?.uptimeSeconds ?? 0;

  const rollup = describeRollup(t, simLoading, simStatus, running);

  return (
    <div className="stack-xl animate-fade-in">
      {/* Overview opens with the rollup rather than the counters: the first
          question here is whether the stack is healthy, and a row of numbers
          does not answer it.

          Until the daemon answers, its counters are not zero — they are
          unmeasurable, so the rollup prints em dashes instead. A daemon that
          never answers is the same case: NIAC with no daemon has nothing to
          report, which is not the same as a simulation reporting nothing.

          A running-but-degraded stack is the one state the daemon names
          itself, so its own reason becomes the headline. Idle is calm rather
          than green — no simulation running is the normal resting state, not
          a success. */}
      <StatusRollup
        state={rollup.state}
        headline={rollup.headline}
        body={rollup.body}
        // Idle there is nothing to count, so the figures go rather than sit as
        // dashes; an unanswered daemon keeps them, as dashes, because there the
        // count is unknown.
        figures={
          rollup.state === 'idle'
            ? []
            : [
                {
                  label: t('dashboard.rollup.devicesLabel'),
                  value: running ? String(running.deviceCount) : '—',
                },
                {
                  label: t('dashboard.rollup.uptimeLabel'),
                  value: uptimeSeconds > 0 ? formatUptime(uptimeSeconds) : '—',
                },
              ]
        }
        /* The overview's one primary action, on the rollup because that is
           where the page answers "is anything running". Running, it stops the
           scenario the headline names, confirmed first, with the Simulation
           page one click away. Idle, the quick start below holds Start; until
           the daemon answers there is only the way to the Simulation page. */
        actions={
          running ? (
            <>
              <ActionButton
                action="stop"
                variant="destructive"
                disabled={stop.stopping}
                onClick={() => stop.request(running)}
                data-testid="dashboard-stop-simulation"
                icon={<Square className={iconSizes.md} />}
              >
                {stop.stopping
                  ? t('runtime.running.stoppingLabel')
                  : t('runtime.running.stopButton')}
              </ActionButton>
              <ButtonLink
                variant="secondary"
                renderLink={linkTo('/runtime', 'dashboard-view-simulation')}
                icon={<Eye className={iconSizes.md} />}
              >
                {t('dashboard.quickActions.viewSimulationLabel')}
              </ButtonLink>
              <ButtonLink
                variant="secondary"
                renderLink={linkTo('/topology', 'dashboard-view-topology')}
                icon={<Network className={iconSizes.md} />}
              >
                {t('topology.label')}
              </ButtonLink>
            </>
          ) : simStatus ? undefined : (
            <ButtonLink
              variant="primary"
              renderLink={linkTo('/runtime', 'dashboard-start-simulation')}
              icon={<Play className={iconSizes.md} />}
            >
              {t('dashboard.quickActions.startSimulationLabel')}
            </ButtonLink>
          )
        }
      />
      <ActionFailure error={stop.failure.error} data-testid="dashboard-stop-error" />

      {running && (
        <Card title={t('runtime.now.title')} data-testid="dashboard-now">
          <WhatsHappeningNow session={running} />
        </Card>
      )}

      {!running && simStatus && <StartPanel variant="dashboard" />}

      {/* Main content grid. The shortcuts lead to pages about a running
          scenario, so idle they would be dead ends; run history shows once
          there is some. */}
      <div className="grid gap-spacious lg:grid-cols-3">
        {running && (
          <Card className="lg:col-span-2">
            <div className="stack-lg">
              <H2 className="flex items-center gap-compact">
                <Zap className={`${iconSizes.lg} text-brand-accent`} />
                {t('dashboard.quickActions.title')}
              </H2>
              <div className="grid gap-default sm:grid-cols-2" data-testid="quick-actions">
                {quickActions.map((action) => {
                  const Icon = action.icon;
                  return (
                    <AccentLink key={action.path} to={action.path} className="no-underline">
                      <div className="group flex items-center gap-default rounded-lg pad-sm text-left hover:bg-surface-hover transition-colors">
                        <div
                          className={`flex-shrink-0 h-10 w-10 rounded-lg ${action.tileClass} flex-center group-hover:scale-110 transition-transform`}
                        >
                          <Icon className={`${iconSizes.lg} ${action.iconClass}`} />
                        </div>
                        <div>
                          <p className="font-medium text-text-primary">{t(action.titleKey)}</p>
                          <p className="text-sm text-text-muted">{t(action.descriptionKey)}</p>
                        </div>
                      </div>
                    </AccentLink>
                  );
                })}
              </div>

              {errorInfo && (
                <ErrorTypeCatalog
                  errorTypes={errorInfo.availableTypes}
                  expanded={showErrorCatalog}
                  onToggle={() => setShowErrorCatalog(!showErrorCatalog)}
                />
              )}
            </div>
          </Card>
        )}

        {(running || (history?.length ?? 0) > 0) && (
          <Card className={running ? undefined : 'lg:col-span-3'}>
            <div className="stack-lg">
              <div className="flex-between">
                <H2>{t('dashboard.recentRuns.title')}</H2>
                <CategoryChip label={t('dashboard.recentRuns.tag')} />
              </div>
              <div className="stack">
                {(history ?? []).slice(0, 4).map((item) => (
                  <div
                    key={item.id}
                    className="border-t border-hairline pt-3 first:border-t-0 first:pt-0"
                  >
                    <div className="flex-between mb-tight">
                      <p className="font-mono text-xs text-brand-accent">
                        {formatTime(item.startedAt)}
                      </p>
                      <CategoryChip
                        label={t('dashboard.recentRuns.deviceCountShort', {
                          value: item.deviceCount,
                        })}
                      />
                    </div>
                    <p className="text-text-primary font-medium text-sm wrap-anywhere">
                      {item.configName}
                    </p>
                    <div className="flex gap-default mt-tight text-xs text-text-muted">
                      <span>
                        {t('dashboard.recentRuns.rxShort', {
                          value: formatNumber(item.packetsReceived),
                        })}
                      </span>
                      <span>
                        {t('dashboard.recentRuns.txShort', {
                          value: formatNumber(item.packetsSent),
                        })}
                      </span>
                    </div>
                  </div>
                ))}
                {history?.length === 0 && (
                  <div className="text-center py-6 text-text-muted">
                    <Activity className={`${iconSizes['2xl']} mx-auto mb-2 opacity-50`} />
                    <p className="text-sm">{t('dashboard.recentRuns.empty')}</p>
                  </div>
                )}
              </div>
              {history && history.length > 0 && (
                <AccentLink to="/runtime#recent-runs" className="text-sm">
                  {t('dashboard.recentRuns.viewAll')}
                </AccentLink>
              )}
            </div>
          </Card>
        )}
      </div>
      <ConfirmDialog
        {...dialogLabels}
        open={stop.pending !== null}
        onConfirm={() => void stop.confirm()}
        onCancel={stop.cancel}
        title={t('runtime.stopConfirmTitle')}
        message={t('runtime.stopConfirmMessage', {
          count: stop.pending?.deviceCount ?? 0,
          iface: stop.pending?.interface ?? '',
        })}
        confirmLabel={t('runtime.stopConfirmLabel')}
      />
    </div>
  );
}

/**
 * The rollup's state and words. Idle is calm rather than green: nothing
 * running is the resting state, not a success. A degraded run is the one
 * state the daemon names itself, so its reason becomes the headline.
 */
function describeRollup(
  t: TFunction<'pages'>,
  loading: boolean,
  simStatus: SimulationStatus | null,
  running: SimulationStatus | null,
): { state: RollupState; headline: string; body?: string } {
  if (loading) return { state: 'unknown', headline: t('dashboard.rollup.checking') };
  if (!simStatus) {
    return {
      state: 'unknown',
      headline: t('dashboard.rollup.noDaemon'),
      body: t('dashboard.rollup.noDaemonBody'),
    };
  }
  if (simStatus.degraded) {
    return {
      state: 'warn',
      headline: simStatus.degradedReason ?? t('dashboard.rollup.degraded'),
      body: t('dashboard.rollup.degradedBody'),
    };
  }
  const saved = simStatus.recovery?.state === 'starting';
  if (!running && saved) {
    return {
      state: 'idle',
      headline: t('dashboard.rollup.starting'),
      body: t('dashboard.rollup.startingBody'),
    };
  }
  if (!running) {
    return {
      state: 'idle',
      headline: t('dashboard.rollup.idle'),
      body: t('dashboard.rollup.idleBody'),
    };
  }
  const iface = running.interface ?? t('dashboard.status.noInterface');
  const body = t('dashboard.rollup.runningBody', { iface });
  return {
    state: 'ok',
    headline: running.configName
      ? t('dashboard.rollup.runningNamed', {
          count: running.deviceCount,
          iface,
          scenario: running.configName,
        })
      : t('dashboard.rollup.running', { count: running.deviceCount, iface }),
    body: saved ? `${body} ${t('dashboard.rollup.moreStarting')}` : body,
  };
}

/**
 * Error Type Catalog - Each entry deep-links to the real fault-injection
 * surface (/traffic) with its error type preselected via query param,
 * rather than duplicating the injection form here. One injection surface,
 * not two.
 */
const ErrorTypeCatalog = memo(
  ({
    errorTypes,
    expanded,
    onToggle,
  }: {
    errorTypes: ErrorType[];
    expanded: boolean;
    onToggle: () => void;
  }) => {
    const { t } = useTranslation('pages');
    return (
      <div className="mt-content rounded-xl border border-status-warning/20 bg-status-warning/10 pad">
        {/* raw-control: the whole warning header, with its text blocks, is the disclosure target. */}
        <button
          type="button"
          onClick={onToggle}
          aria-expanded={expanded}
          data-control-scale-exempt={true}
          className="flex w-full items-start gap-compact text-left focus:outline-none focus:ring-2 focus:ring-brand-primary rounded-lg"
        >
          {expanded ? (
            <ChevronDown className={`mt-0.5 ${iconSizes.lg} text-status-warning`} />
          ) : (
            <ChevronRight className={`mt-0.5 ${iconSizes.lg} text-status-warning`} />
          )}
          <div>
            <p className="font-semibold text-status-warning-strong">
              {t('dashboard.errorPanel.title')}
            </p>
            <p className="text-sm text-status-warning-strong">{t('dashboard.errorPanel.info')}</p>
            <p className="text-xs text-status-warning-strong mt-tight">
              {t('dashboard.errorPanel.clickHint')}
            </p>
          </div>
        </button>
        {expanded && (
          <div className="mt-heading grid gap-compact sm:grid-cols-2 lg:grid-cols-3">
            {errorTypes.map((errorType) => (
              <AccentLink
                key={errorType.type}
                to={`/traffic?errorType=${encodeURIComponent(errorType.type)}`}
                className="block no-underline rounded-lg border border-surface-border bg-surface-raised/50 pad-sm hover:border-brand-primary/30 transition-colors"
              >
                <p className="font-semibold text-text-primary">{errorType.type}</p>
                <p className="text-sm text-text-muted">{errorType.description}</p>
              </AccentLink>
            ))}
          </div>
        )}
      </div>
    );
  },
);

ErrorTypeCatalog.displayName = 'ErrorTypeCatalog';

export default DashboardPage;
