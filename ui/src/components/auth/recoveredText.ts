import type { TFunction } from 'i18next';
import type { KeptTokens } from '../../api/auth';

/** What a finished recovery says: the password is new, and which API tokens still work. */
export function recoveredText(t: TFunction<'common'>, kept: KeptTokens): string {
  const done = t('auth.recovery.done');
  if (kept.apiTokens === 0) return done;
  const tokens = kept.apiTokensInFile
    ? t('auth.recovery.tokensKept', { count: kept.apiTokens })
    : t('auth.recovery.startTokenKept');
  return `${done} ${tokens}`;
}
