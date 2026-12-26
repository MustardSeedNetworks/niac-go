import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import i18n from '../i18n';
import { toActionError } from './actionError';
import { findingLine, findingLines, findingsInPageLanguage } from './findingText';
import { parseApiError } from './parseApiError';

const tooLong = {
  field: 'webhook_url',
  reason: 'must have at most 2048 characters',
  text: { code: 'too_long', values: { max: 2048 } },
};

describe('findings in the language of the page', () => {
  beforeEach(() => i18n.changeLanguage('es'));
  afterEach(() => i18n.changeLanguage('en'));

  it('are worded from their codes and values, and follow a change of language', () => {
    const body = { code: 'invalid_input', message: 'Refused.', details: [tooLong] };
    const shown = toActionError(parseApiError(JSON.stringify(body), 400)).details ?? [];
    expect(findingsInPageLanguage(shown, 'es')).toMatchObject([
      { field: 'webhook_url', reason: 'debe tener como máximo 2048 caracteres' },
    ]);
    expect(findingsInPageLanguage(shown, 'en')).toMatchObject([{ reason: tooLong.reason }]);
  });

  it.each([1, 7])('says how many are missing: %i', (count) => {
    const more = {
      reason: `and ${count} more`,
      text: { code: 'more_findings', values: { count } },
    };
    expect(findingLines([more])).toEqual([`y ${count} más`]);
  });

  it.each([
    { name: 'no code', text: undefined },
    { name: 'a code this page does not know', text: { code: 'from_a_newer_niac' } },
    { name: 'the name of something every object has', text: { code: 'constructor' } },
  ])('keeps the words of the daemon with $name', ({ text }) => {
    expect(findingLines([{ field: 'mac', reason: 'is taken', text }])).toEqual(['mac: is taken']);
  });

  it.each([
    { field: 'devices[1].mac (line 7, column 3)', line: 7, want: 'devices[1].mac: línea 7: mal' },
    { field: 'line 3', line: 3, want: 'línea 3: mal' },
    { field: 'sessionId', line: null, want: 'sessionId: mal' },
    { field: undefined, line: null, want: 'mal' },
  ])('reads the source line from $field', ({ field, line, want }) => {
    const finding = { field, reason: 'mal' };
    expect(findingLine(finding)).toBe(line);
    expect(findingLines([finding])).toEqual([want]);
  });
});
