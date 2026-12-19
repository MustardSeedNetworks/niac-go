import { ToastProvider as SharedToastProvider } from '@mustardseednetworks/ui-shared/Toast';
import type { ReactNode } from 'react';
import { useTranslation } from 'react-i18next';

/** The shared toast queue with niac's translated labels. Wrap the app once. */
export function ToastProvider({ children }: { children: ReactNode }) {
  const { t } = useTranslation('common');
  return (
    <SharedToastProvider
      labels={{
        region: t('accessibility.notifications'),
        dismiss: t('accessibility.dismissNotification'),
      }}
    >
      {children}
    </SharedToastProvider>
  );
}
