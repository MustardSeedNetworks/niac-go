import type { ApiErrorDetail } from '@mustardseednetworks/auth-ui/errors';
import i18n from '../i18n';
import type { FindingsTranslations } from '../i18n/types';

/** The daemon folds a finding's source position into its field: "field (line 7, column 3)" or "line 7". */
const POSITION = /^(?:(.*) \()?line (\d+)(?:, column \d+)?\)?$/;

type Plural = `${string}_one` | `${string}_other`;

function isFinding(
  code: string,
  values: Record<string, string | number>,
): code is Exclude<keyof FindingsTranslations, Plural> {
  return i18n.exists(`findings:${code}`, values);
}

function reasonOf({ reason, text }: ApiErrorDetail, language: string): string {
  const values = { ...text?.values };
  if (text === undefined || !isFinding(text.code, values)) return reason;
  return i18n.getFixedT(language, 'findings')(text.code, values);
}

/** The 1-based source line of a finding, when the daemon named one. */
export function findingLine(finding: ApiErrorDetail | undefined): number | null {
  const line = finding?.field?.match(POSITION)?.[2];
  return line === undefined ? null : Number(line);
}

/**
 * What is wrong, one entry per input, in the page's language. A finding without a
 * code, or with one this page does not know, keeps the daemon's own words. Like
 * `inPageLanguage`, a component passes the language it renders in.
 */
export function findingsInPageLanguage(
  findings: readonly ApiErrorDetail[],
  language: string = i18n.language,
): ApiErrorDetail[] {
  return findings.map((finding) => {
    const reason = reasonOf(finding, language);
    const line = findingLine(finding);
    if (line === null) return { ...finding, reason };
    const field = finding.field?.match(POSITION)?.[1];
    return {
      ...(field ? { field } : {}),
      reason: i18n.t('common:actionError.line', { line, issue: reason, lng: language }),
    };
  });
}

/** The findings as lines of plain text, for a place that shows no list of fields. */
export function findingLines(findings: readonly ApiErrorDetail[]): string[] {
  return findingsInPageLanguage(findings).map(({ field, reason }) =>
    field ? `${field}: ${reason}` : reason,
  );
}
