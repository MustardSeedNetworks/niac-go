import type { ApiErrorText } from '@mustardseednetworks/auth-ui/errors';
import i18n from '../i18n';
import type { RefusalsTranslations } from '../i18n/types';

interface Worded {
  message: string;
  hint?: string;
  text?: ApiErrorText;
}

function isRefusal(code: string): code is keyof RefusalsTranslations {
  return i18n.exists(`refusals:${code}.message`);
}

type Hinted = {
  [Code in keyof RefusalsTranslations]: RefusalsTranslations[Code] extends { hint: string }
    ? Code
    : never;
}[keyof RefusalsTranslations];

/** A fault of the daemon has no hint of its own. */
function hasHint(code: keyof RefusalsTranslations): code is Hinted {
  return i18n.exists(`refusals:${code}.hint`);
}

/**
 * A refusal in the page's language. One without a code, or with a code this page
 * does not know, keeps the daemon's own words. A component passes the language it
 * renders in, or the React compiler reuses the words of the last one.
 */
export function inPageLanguage<E extends Worded>(error: E, language: string = i18n.language): E {
  const { code, values = {} } = error.text ?? { code: '' };
  if (!isRefusal(code)) return error;
  const t = i18n.getFixedT(language, 'refusals');
  const hinted = hasHint(code) ? code : 'daemon_fault';
  return { ...error, message: t(`${code}.message`, values), hint: t(`${hinted}.hint`, values) };
}
