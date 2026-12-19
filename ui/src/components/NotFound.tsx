import { ButtonLink } from '@mustardseednetworks/ui-shared/Button';
import { NotFound as SharedNotFound } from '@mustardseednetworks/ui-shared/NotFound';
import { useTranslation } from 'react-i18next';
import { linkTo } from '../ui/linkTo';
import { AppPageHeader } from './AppPageHeader';

/**
 * Rendered for any route the registry does not know. Says what happened and
 * offers the way out; a silent redirect to the dashboard hid typos and stale
 * links from the operator.
 */
export function NotFound() {
  const { t } = useTranslation('common');
  return (
    <SharedNotFound
      header={
        <AppPageHeader
          kicker={t('app.name')}
          title={t('emptyState.notFoundTitle')}
          currentLabel={t('emptyState.notFoundTitle')}
        />
      }
      title={t('emptyState.notFoundTitle')}
      hint={t('emptyState.notFoundBody')}
      action={<ButtonLink renderLink={linkTo('/')}>{t('emptyState.notFoundHome')}</ButtonLink>}
    />
  );
}
