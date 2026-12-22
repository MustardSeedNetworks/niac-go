/**
 * niac's render-error boundaries over the shared one: its labels, its error
 * reporter, and the stale-build notice for a page whose code is gone.
 */
import { Button } from '@mustardseednetworks/ui-shared/Button';
import {
  type ErrorFallbackProps,
  ErrorBoundary as SharedErrorBoundary,
} from '@mustardseednetworks/ui-shared/ErrorBoundary';
import { PageLoadError } from '@mustardseednetworks/ui-shared/lazyPage';
import { AlertCircle } from 'lucide-react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { iconSizes } from '../constants/sizes';
import { reportError } from '../utils/error-reporter';

// The message can name internals, so only a development build shows it.
const showDetails = import.meta.env.DEV;

function report(error: Error): void {
  reportError(error, 'ErrorBoundary');
}

/** Top-level crash catch, outside the router and providers. */
export function ErrorBoundary({ children }: { children: ReactNode }) {
  const { t } = useTranslation('common');
  return (
    <SharedErrorBoundary
      labels={{
        title: t('errorBoundary.title'),
        description: t('errorBoundary.description'),
        reload: t('errorBoundary.reload'),
        details: t('errorBoundary.details'),
      }}
      onError={report}
      showDetails={showDetails}
    >
      {children}
    </SharedErrorBoundary>
  );
}

function StaleBuildNotice({ reload }: { reload: () => void }) {
  const { t } = useTranslation('common');
  return (
    <div
      role="alert"
      data-testid="page-error-boundary"
      data-error-kind="page-load"
      className="rounded-lg border border-status-error/30 bg-status-error/10 pad-lg"
    >
      <div className="flex items-start gap-comfortable">
        <AlertCircle className={`${iconSizes.xl} flex-shrink-0 text-status-error`} />
        <div className="flex-1">
          <h3 className="heading-4 text-status-error-strong">{t('errorBoundary.updatedTitle')}</h3>
          <p className="mt-tight text-sm text-status-error-strong">
            {t('errorBoundary.updatedDescription')}
          </p>
          <div className="mt-content flex gap-compact">
            <Button
              variant="destructive"
              size="sm"
              data-testid="page-error-reload"
              onClick={reload}
            >
              {t('buttons.reload')}
            </Button>
          </div>
        </div>
      </div>
    </div>
  );
}

// A chunk that will not load is a stale build, not a page bug: retrying in
// place cannot help (React.lazy keeps the rejection), reloading does.
function staleBuildFallback({ error, reload }: ErrorFallbackProps): ReactNode {
  return error instanceof PageLoadError ? <StaleBuildNotice reload={reload} /> : null;
}

/** Per-page boundary; the caller keys it by path so an error stays on its page. */
export function PageErrorBoundary({ children }: { children: ReactNode }) {
  const { t } = useTranslation('common');
  return (
    <SharedErrorBoundary
      variant="page"
      labels={{
        title: t('errorBoundary.pageTitle'),
        description: t('errorBoundary.pageDescription'),
        retry: t('errorBoundary.retry'),
        reload: t('buttons.reload'),
        details: t('errorBoundary.details'),
      }}
      onError={report}
      fallback={staleBuildFallback}
      showDetails={showDetails}
    >
      {children}
    </SharedErrorBoundary>
  );
}
