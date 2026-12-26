import type { TFunction } from 'i18next';
import type { KeptTokens } from '../../api/auth';

/** Which API tokens still work and how to stop them; empty when there are none. */
export function keptTokensText(t: TFunction<'common'>, kept: KeptTokens): string {
  if (kept.apiTokens === 0) return '';
  return kept.apiTokensInFile
    ? t('auth.recovery.tokensKept', { count: kept.apiTokens })
    : t('auth.recovery.startTokenKept');
}

/** What a finished recovery says: the password is new, and which API tokens still work. */
export function recoveredText(t: TFunction<'common'>, kept: KeptTokens): string {
  return [t('auth.recovery.done'), keptTokensText(t, kept)].filter(Boolean).join(' ');
}
