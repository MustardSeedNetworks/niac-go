import { CategoryChip } from '@mustardseednetworks/ui-shared/CategoryChip';
import { useTranslation } from 'react-i18next';
import type { LibraryFileEntry } from '../../api/library-client';

export function SourceBadge({ source }: { source: LibraryFileEntry['source'] }) {
  const { t } = useTranslation('pages');
  const labels: Record<LibraryFileEntry['source'], string> = {
    starter: t('libraryFiles.sourceStarter'),
    bundle: t('libraryFiles.sourceBundle'),
    user: t('libraryFiles.sourceUser'),
  };
  return <CategoryChip label={labels[source]} />;
}
