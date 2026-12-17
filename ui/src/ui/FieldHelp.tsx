import { HelpIcon } from '@mustardseednetworks/ui-shared/HelpIcon';
import { useTranslation } from 'react-i18next';

/** The shared help button for a form field, named after the field it explains. */
export function FieldHelp({ field, text }: { field: string; text: string }) {
  const { t } = useTranslation('common');
  return <HelpIcon label={t('accessibility.fieldHelp', { field })} text={text} />;
}
