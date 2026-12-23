import type { CopyButtonLabels } from '@mustardseednetworks/ui-shared/CopyButton';
import { useToast } from '@mustardseednetworks/ui-shared/toastContext';
import { useCallback } from 'react';
import { useTranslation } from 'react-i18next';
import { warnOnce } from '../utils/diagnostics';

/** Labels for a CopyButton. `copy` names what it copies when "Copy" is not enough. */
export function useCopyLabels(copy?: string): CopyButtonLabels {
  const { t } = useTranslation('common');
  return {
    copy: copy ?? t('actionError.copy'),
    copied: t('actionError.copied'),
    failed: t('actionError.copyFailed'),
  };
}

/** Copies from a menu, which closes on the click, so a toast says how it went. */
export function useMenuCopy(): (text: string) => void {
  const { addToast } = useToast();
  const { copied, failed } = useCopyLabels();
  return useCallback(
    (text) => {
      // Reading a missing clipboard throws, so it fails the same way as a refusal.
      Promise.resolve()
        .then(() => navigator.clipboard.writeText(text))
        .then(
          () => addToast({ type: 'success', message: copied }),
          (error: unknown) => {
            warnOnce('menu-copy', error);
            addToast({ type: 'error', message: failed });
          },
        );
    },
    [addToast, copied, failed],
  );
}
