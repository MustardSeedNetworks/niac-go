import { Lock } from 'lucide-react';
import type { ReactElement, ReactNode } from 'react';
import { useTranslation } from 'react-i18next';
import { ProductMark } from '../../ui/ProductMark';

interface AuthCardProps {
  title: string;
  subtitle: string;
  titleTestId: string;
  children: ReactNode;
}

/**
 * The fleet sign-in card: the product mark, name and tagline, then the step's
 * heading. Sign-in, first-run setup and recovery share it, as in seed and stem.
 */
export function AuthCard({ title, subtitle, titleTestId, children }: AuthCardProps): ReactElement {
  const { t } = useTranslation('common');
  return (
    <main className="grid min-h-screen place-items-center bg-surface-base px-4 text-text-primary">
      <section
        aria-labelledby={titleTestId}
        className="w-full max-w-md rounded-3xl border border-surface-border bg-surface-raised p-6 shadow-2xl sm:p-8"
      >
        <div className="mb-6 flex flex-col items-center text-center">
          <ProductMark size="lg" />
          <h1 className="mt-3 font-display text-2xl font-bold tracking-tight">{t('app.title')}</h1>
          <p className="text-sm text-text-muted">{t('app.tagline')}</p>
        </div>
        <h2
          id={titleTestId}
          data-testid={titleTestId}
          className="flex items-center gap-2 font-display text-lg font-semibold"
        >
          <Lock aria-hidden="true" className="h-5 w-5 text-brand-primary" />
          {title}
        </h2>
        <p className="mt-1 text-sm text-text-muted">{subtitle}</p>
        {children}
      </section>
    </main>
  );
}

/** The error line every auth form shows under its fields. */
export function AuthError({ message, testId }: { message: string; testId: string }) {
  if (!message) return null;
  return (
    <p
      role="alert"
      aria-live="assertive"
      data-testid={testId}
      className="text-sm text-status-error"
    >
      {message}
    </p>
  );
}
