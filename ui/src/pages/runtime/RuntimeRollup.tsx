import type { RollupFigure, RollupState } from '@mustardseednetworks/ui-shared/StatusRollup';
import type { TFunction } from 'i18next';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import type { SimulationStatus } from '../../api/types';
import { StatusRollup } from '../../ui/StatusRollup';
import { formatUptime } from '../../utils/format';

export interface RuntimeRollupProps {
  /** Null once the poll has settled means no daemon, not an idle daemon. */
  simStatus: SimulationStatus | null;
  /** True only while the first poll is in flight. */
  loading: boolean;
  /** What can be done about the state shown: RunningActions while running. */
  actions?: ReactNode;
}

/**
 * RuntimeRollup — the status band that opens the Simulation page.
 *
 * Lives here rather than inline because the state derivation is a chain of
 * conditions, and RuntimeControlPage is already at the Biome cognitive-
 * complexity ceiling; the page reads better delegating the question to a
 * component named after it.
 *
 * No daemon is the honest unknown, and it is why the rollup earns its place
 * here: without one there is no run to describe, so the figures are not zero —
 * they are unmeasurable, and StatusRollup prints em dashes instead of a
 * reassuring row of nothing. The daemon-mode banner below keeps the fix; the
 * rollup only states the condition.
 *
 * `degraded` is the daemon's own word for a run that cannot reach the wire, so
 * its reason becomes the headline rather than a category invented here. Idle is
 * calm rather than green: with a daemon up and nothing running, nothing is
 * wrong.
 */
export function RuntimeRollup({ simStatus, loading, actions }: RuntimeRollupProps) {
  const { t } = useTranslation('pages');
  const { state, headline, body } = describeRun(t, loading, simStatus);

  return (
    <StatusRollup
      state={state}
      headline={headline}
      body={body}
      actions={actions}
      figures={rollupFigures(t, state, simStatus)}
    />
  );
}

/** The state and the words for it, in the order in which one hides the next. */
function describeRun(
  t: TFunction<'pages'>,
  loading: boolean,
  simStatus: SimulationStatus | null,
): { state: RollupState; headline: string; body?: string } {
  if (loading) return { state: 'unknown', headline: t('runtime.rollup.checking') };
  if (!simStatus) {
    return {
      state: 'unknown',
      headline: t('runtime.rollup.noDaemon'),
      body: t('runtime.rollup.noDaemonBody'),
    };
  }
  if (simStatus.degraded) {
    return {
      state: 'warn',
      headline: simStatus.degradedReason ?? t('runtime.rollup.degraded'),
      body: t('runtime.rollup.degradedBody'),
    };
  }
  const saved = simStatus.recovery?.state === 'starting';
  if (simStatus.running) {
    const body = t('runtime.rollup.runningBody', { iface: simStatus.interface ?? '' });
    const count = simStatus.deviceCount;
    const iface = simStatus.interface ?? t('runtime.rollup.ifaceLabel');
    return {
      state: 'ok',
      headline: simStatus.configName
        ? t('runtime.rollup.runningNamed', { count, iface, scenario: simStatus.configName })
        : t('runtime.rollup.running', { count, iface }),
      body: saved ? `${body} ${t('runtime.rollup.moreStarting')}` : body,
    };
  }
  return {
    state: 'idle',
    headline: saved ? t('runtime.rollup.starting') : t('runtime.rollup.idle'),
    body: saved ? t('runtime.rollup.startingBody') : t('runtime.rollup.idleBody'),
  };
}

/** Idle, there is nothing to count; the Start panel below is the page. */
function rollupFigures(
  t: TFunction<'pages'>,
  state: RollupState,
  simStatus: SimulationStatus | null,
): RollupFigure[] {
  if (state === 'idle') return [];
  return [
    { label: t('runtime.rollup.ifaceLabel'), value: simStatus?.interface ?? '—' },
    {
      label: t('runtime.rollup.devicesLabel'),
      value: simStatus ? String(simStatus.deviceCount) : '—',
    },
    {
      label: t('runtime.rollup.uptimeLabel'),
      value: simStatus?.uptimeSeconds ? formatUptime(simStatus.uptimeSeconds) : '—',
    },
  ];
}
