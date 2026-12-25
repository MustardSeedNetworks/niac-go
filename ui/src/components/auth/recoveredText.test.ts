import i18next from 'i18next';
import { afterEach, describe, expect, it } from 'vitest';
import { recoveredText } from './recoveredText';

const say = (language: string, apiTokens: number, apiTokensInFile: boolean) =>
  recoveredText(i18next.getFixedT(language, 'common'), { apiTokens, apiTokensInFile });

describe('recoveredText', () => {
  afterEach(() => i18next.changeLanguage('en'));

  it('mentions no API token when none works', () => {
    expect(say('en', 0, true)).toBe('Password reset. Sign in with the new password.');
  });

  it.each([
    ['en', 1, '1 API token still works.', 'niac token revoke --name NAME'],
    ['en', 3, '3 API tokens still work.', 'niac token revoke --name NAME'],
    ['es', 1, '1 token de API sigue funcionando.', 'niac token revoke --name NOMBRE'],
    ['es', 3, '3 tokens de API siguen funcionando.', 'niac token revoke --name NOMBRE'],
  ])(
    'counts the tokens of the file and names the command (%s, %i)',
    async (language, count, says, command) => {
      await i18next.changeLanguage(language);
      expect(say(language, count, true)).toContain(says);
      expect(say(language, count, true)).toContain(command);
    },
  );

  it('names the setting for the token the daemon was started with', () => {
    expect(say('en', 1, false)).toContain('NIAC_API_TOKEN');
    expect(say('en', 1, false)).not.toContain('niac token revoke');
  });
});
