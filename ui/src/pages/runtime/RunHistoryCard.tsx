import { Alert } from '@mustardseednetworks/ui-shared/Alert';
import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { CategoryChip } from '@mustardseednetworks/ui-shared/CategoryChip';
import { useLocale } from '@mustardseednetworks/ui-shared/useLocale';
import { History } from 'lucide-react';
import { useEffect } from 'react';
import { useTranslation } from 'react-i18next';
import { useLocation } from 'react-router';
import { iconSizes } from '../../constants/sizes';
import { useAppState } from '../../contexts/AppContext';
import { useRunHistory } from '../../hooks/useRunHistory';
import { H2, SmallText } from '../../ui/Typography';
import { formatDuration, formatNumber, formatTime } from '../../utils/format';

/**
 * Run history for the daemon, alongside the session controls that produce it.
 * The TUI's history viewer was the only other place this existed; the web UI is
 * now the single home for it.
 */
export function RunHistoryCard() {
  const { t } = useTranslation(['pages', 'common']);
  const { records: history, error, loading, hasOlder, hasNewer, older, newer } = useRunHistory();
  const aside = useAppState('simStatus').data?.historyAside ?? [];
  const locale = useLocale();
  const location = useLocation();

  // The dashboard's "view all" link carries #recent-runs so it lands on the
  // history itself rather than the top of the session controls.
  useEffect(() => {
    if (location.hash === '#recent-runs') {
      document.getElementById('recent-runs')?.scrollIntoView({ behavior: 'smooth' });
    }
  }, [location.hash]);

  return (
    <Card id="recent-runs">
      <div className="stack">
        <div className="flex-between">
          <H2 className="flex items-center gap-compact text-lg">
            <History className={`${iconSizes.lg} text-text-muted`} />
            {t('runtime.recentRunsTitle')}
          </H2>
          <CategoryChip label={t('runtime.recentRunsTag')} />
        </div>
        <SmallText className="text-text-muted">{t('runtime.recentRunsDescription')}</SmallText>
        {aside.length > 0 && (
          <Alert tone="warning" data-testid="history-aside">
            {t('runtime.recentRunsAside', { files: aside.join(', ') })}
          </Alert>
        )}
        <div className="stack-sm text-sm text-text-secondary">
          {history.map((item) => (
            <div
              key={item.id}
              data-testid="history-run"
              data-run-id={item.id}
              className="rounded-lg border border-surface-border bg-surface-base/50 pad-sm"
            >
              <p className="text-text-primary font-semibold wrap-anywhere">{item.configName}</p>
              <SmallText className="text-text-muted">
                {t('runtime.recentRunStats', {
                  time: formatTime(item.startedAt),
                  duration: formatDuration(item.durationMs, locale),
                  rx: formatNumber(item.packetsReceived),
                  tx: formatNumber(item.packetsSent),
                })}
              </SmallText>
            </div>
          ))}
          {error ? (
            // "No runs recorded" and "the history could not be read" are
            // different facts, and showing the first for the second tells an
            // operator their runs were not saved.
            <SmallText role="alert" className="text-status-error">
              {t('runtime.recentRunsFailed', { error: error.message })}
            </SmallText>
          ) : (
            (loading || history.length === 0) && (
              <SmallText className="text-text-muted italic">
                {loading
                  ? t('common:status.loading')
                  : hasNewer
                    ? t('runtime.noOlderRuns')
                    : t('runtime.noCapturedRuns')}
              </SmallText>
            )
          )}
        </div>
        {/* Paging only when there is another page to go to. */}
        {(hasNewer || hasOlder) && (
          <div className="flex-between">
            <Button
              variant="secondary"
              size="sm"
              data-testid="history-newer"
              onClick={newer}
              disabled={loading || !hasNewer}
            >
              {t('runtime.newerRuns')}
            </Button>
            <Button
              variant="secondary"
              size="sm"
              data-testid="history-older"
              onClick={older}
              disabled={loading || !hasOlder}
            >
              {t('runtime.olderRuns')}
            </Button>
          </div>
        )}
      </div>
    </Card>
  );
}
