import { useTranslation } from 'react-i18next';
import type { NetworkInterface, SimulationStatus } from '../../api/types';
import { useAppState } from '../../contexts/AppContext';
import { formatNumber } from '../../utils/format';

type LinkState = 'up' | 'noLink' | 'down' | 'unknown';

function linkState(iface: NetworkInterface | undefined): LinkState {
  if (!iface?.present) return 'unknown';
  if (!iface.up) return 'down';
  return iface.link ? 'up' : 'noLink';
}

const LINK_TONE: Record<LinkState, string> = {
  up: 'text-status-success',
  noLink: 'text-status-warning-strong',
  down: 'text-status-error-strong',
  unknown: 'text-text-muted',
};

export interface WhatsHappeningNowProps {
  session: Pick<SimulationStatus, 'interface'>;
}

/**
 * WhatsHappeningNow — the running scenario in the words a tester's operator
 * uses: which port, whether it has a link, what has come in from the tester,
 * and the one thing to fix when something is wrong. The scenario, device count
 * and uptime are the rollup's above it, so they are not repeated here.
 *
 * The counters are the selected session's (the stats poll follows the session
 * switcher), and the link state is the host's own report for that interface.
 */
export function WhatsHappeningNow({ session }: WhatsHappeningNowProps) {
  const { t } = useTranslation('pages');
  const { data: stats } = useAppState('stats');
  const { data: interfaces } = useAppState('interfaces');

  const ifaceName = session.interface ?? '';
  const link = linkState(interfaces?.interfaces.find((entry) => entry.name === ifaceName));
  const linkLabel = {
    up: t('runtime.now.linkUp'),
    noLink: t('runtime.now.linkNone'),
    down: t('runtime.now.linkDown'),
    unknown: t('runtime.now.linkUnknown'),
  }[link];
  const problem =
    link === 'noLink'
      ? t('runtime.now.problemNoLink', { iface: ifaceName })
      : link === 'down'
        ? t('runtime.now.problemDown', { iface: ifaceName })
        : null;

  const counters = stats?.stack;
  const quiet = counters !== undefined && counters.packetsReceived === 0;

  return (
    <div className="stack" data-testid="whats-happening-now">
      <p className="text-sm text-text-secondary">
        {t('runtime.now.interface')}{' '}
        <span className="font-semibold text-text-primary">{ifaceName || '—'}</span>{' '}
        <span className={`font-medium ${LINK_TONE[link]}`} data-testid="now-link">
          · {linkLabel}
        </span>
      </p>

      <div className="stack-xs border-t border-hairline pt-3">
        <p className="text-xs uppercase tracking-wide text-text-muted">
          {t('runtime.now.testerTitle')}
        </p>
        <dl className="flex flex-wrap gap-x-6 gap-y-1" data-testid="now-tester">
          {[
            { label: t('runtime.now.received'), value: counters?.packetsReceived },
            { label: t('runtime.now.sent'), value: counters?.packetsSent },
            { label: t('runtime.now.dhcp'), value: counters?.dhcpRequests },
            { label: t('runtime.now.dns'), value: counters?.dnsQueries },
          ].map((counter) => (
            <div key={counter.label} className="flex items-baseline gap-tight">
              <dd className="text-lg font-bold text-text-primary">
                {counter.value === undefined ? '—' : formatNumber(counter.value)}
              </dd>
              <dt className="text-sm text-text-muted">{counter.label}</dt>
            </div>
          ))}
        </dl>
        {quiet && !problem && (
          <p className="text-sm text-text-secondary" data-testid="now-quiet">
            {t('runtime.now.quiet', { iface: ifaceName })}
          </p>
        )}
      </div>

      {problem && (
        <p
          role="status"
          className="rounded border border-status-warning/30 bg-status-warning/10 pad-sm text-sm text-status-warning-strong"
          data-testid="now-problem"
        >
          {problem}
        </p>
      )}
    </div>
  );
}
