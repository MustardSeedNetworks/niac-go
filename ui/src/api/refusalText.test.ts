import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import i18n from '../i18n';
import { toActionError } from './actionError';
import { parseApiError } from './parseApiError';
import { inPageLanguage } from './refusalText';

const denied = {
  code: 'permission_denied',
  message: 'The service cannot access /srv: permission denied.',
  hint: 'Give the account access to it.',
  requestId: 'REQ-1',
  text: { code: 'path_denied', values: { path: '/srv', command: 'ls -ld /srv' } },
};

describe('a refusal in the language of the page', () => {
  beforeEach(() => i18n.changeLanguage('es'));
  afterEach(() => i18n.changeLanguage('en'));

  it('is worded from its code and values', () => {
    const shown = parseApiError(JSON.stringify(denied), 403);
    expect(shown).toMatchObject({
      message: 'El servicio no puede acceder a /srv: permiso denegado.',
      code: 'permission_denied',
      requestId: 'REQ-1',
      text: denied.text,
    });
    expect(shown.hint).toContain('`ls -ld /srv`');
  });

  it('gives a fault of the daemon the hint that all of them have', () => {
    const shown = parseApiError(
      JSON.stringify({
        code: 'internal',
        message: 'The file list could not be read.',
        text: { code: 'files_not_listed', values: { log: 'journalctl -u niac' } },
      }),
      500,
    );
    expect(shown.message).toBe('No se pudo leer la lista de archivos.');
    expect(shown.hint).toContain('(journalctl -u niac)');
  });

  it('names the request of a fault that the shared layer reports', () => {
    const shown = parseApiError(
      JSON.stringify({
        code: 'internal',
        message: 'The action failed on an internal fault.',
        requestId: 'REQ-2',
        text: { code: 'internal_fault', values: { request: 'REQ-2' } },
      }),
      500,
    );
    expect(shown.message).toBe('La acción falló por un error interno.');
    expect(shown.hint).toContain('ID de solicitud REQ-2;');
  });

  it('follows a language chosen while it is on the page', () => {
    const shown = toActionError(parseApiError(JSON.stringify(denied), 403));
    expect(inPageLanguage(shown, 'en').message).toBe(denied.message);
    expect(inPageLanguage(shown, 'es').message).toBe(
      'El servicio no puede acceder a /srv: permiso denegado.',
    );
  });

  it.each([
    { name: 'no code', text: undefined },
    { name: 'a code this page does not know', text: { code: 'from_a_newer_niac' } },
    { name: 'the name of something every object has', text: { code: 'constructor' } },
  ])('keeps the words of the daemon with $name', ({ text }) => {
    expect(parseApiError(JSON.stringify({ ...denied, text }), 403)).toMatchObject({
      message: denied.message,
      hint: denied.hint,
    });
  });
});
