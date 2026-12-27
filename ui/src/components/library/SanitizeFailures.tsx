import { useTranslation } from 'react-i18next';
import type { SanitizeWalkResult } from '../../api/library-client';
import { inPageLanguage } from '../../api/refusalText';
import { ActionFailure } from '../../ui/ActionFailure';

/** Which walks of a batch could not be sanitized, each with its reason. */
export function SanitizeFailures({ results }: { results: readonly SanitizeWalkResult[] }) {
  const { t, i18n } = useTranslation('pages');
  if (results.length === 0) return null;
  const details = results.map(({ name, error = '', text }) => ({
    field: name,
    reason: inPageLanguage({ message: error, text }, i18n.language).message,
  }));
  return (
    <ActionFailure
      error={{ message: t('libraryFiles.sanitizeBatchPartialTitle'), details }}
      data-testid="sanitize-failures"
    />
  );
}
