import {
  StatusRollup as SharedStatusRollup,
  type StatusRollupProps,
} from '@mustardseednetworks/ui-shared/StatusRollup';
import { useTranslation } from 'react-i18next';

/** The shared rollup with niac's state words from common:rollup.*. */
export function StatusRollup(props: Omit<StatusRollupProps, 'stateLabels'>) {
  const { t } = useTranslation('common');
  return (
    <SharedStatusRollup
      {...props}
      stateLabels={{
        idle: t('rollup.idle'),
        ok: t('rollup.ok'),
        warn: t('rollup.warn'),
        crit: t('rollup.crit'),
        unknown: t('rollup.unknown'),
      }}
    />
  );
}
