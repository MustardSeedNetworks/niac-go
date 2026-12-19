/**
 * niac's render-error boundaries over the shared one: its labels, its error
 * reporter, and the stale-build notice for a page whose code is gone.
 */
import {
  type ErrorFallbackProps,
  ErrorBoundary as SharedErrorBoundary,
} from '@mustardseednetworks/ui-shared/ErrorBoundary';
import { AlertCircle } from 'lucide-react';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { iconSizes } from '../constants/sizes';
import { reportError } from '../utils/error-reporter';
import { PageLoadError } from '../utils/lazy-page';

// No `showDetails`: the shared details block is an unfocusable horizontal
// scroller, which a long message turns into an axe scrollable-region-focusable
// failure (the Storybook gate). A workaround until ui-shared fixes the block;
// the error still reaches reportError and the console.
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
      }}
      onError={report}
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
          <h3 className="text-sm font-medium text-status-error-strong">
            {t('errorBoundary.updatedTitle')}
          </h3>
          <p className="mt-tight text-sm text-status-error-strong">
            {t('errorBoundary.updatedDescription')}
          </p>
          <div className="mt-content flex gap-compact">
            <button
              type="button"
              data-testid="page-error-reload"
              onClick={reload}
              className="text-sm font-medium text-status-error hover:underline"
            >
              {t('buttons.reload')}
            </button>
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
      }}
      onError={report}
      fallback={staleBuildFallback}
    >
      {children}
    </SharedErrorBoundary>
  );
}
