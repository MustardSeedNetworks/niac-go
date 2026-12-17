import { ButtonLink } from '@mustardseednetworks/ui-shared/Button';
import { Card } from '@mustardseednetworks/ui-shared/Card';
import { EmptyState } from '@mustardseednetworks/ui-shared/EmptyState';
import { useTranslation } from 'react-i18next';
import { linkTo } from '../../ui/linkTo';

export function DeviceConfigurationRequired() {
  const { t } = useTranslation('devices');
  return (
    <Card>
      <EmptyState
        title={t('list.states.configurationRequiredTitle')}
        hint={t('list.states.configurationRequiredDescription')}
        action={
          <ButtonLink
            variant="primary"
            renderLink={linkTo('/new-simulation', 'create-device-draft')}
          >
            {t('list.states.createDraft')}
          </ButtonLink>
        }
      />
    </Card>
  );
}
