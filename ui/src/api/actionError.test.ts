import { beforeEach, describe, expect, it } from 'vitest';
import '../i18n';
import { toActionError } from './actionError';
import { ApiError, NetworkError, TimeoutError } from './errors';
import { parseApiError } from './parseApiError';

const apierr = JSON.stringify({
  code: 'interface_not_found',
  message: 'Interface feth0 does not exist on this host.',
  hint: 'Pick one of: en0, lo0.',
  details: [
    { field: 'interface', reason: 'does not exist' },
    { field: 'attachment', reason: 'is not approved' },
  ],
  requestId: 'REQ-1',
});

describe('toActionError', () => {
  beforeEach(() => {
    window.localStorage.clear();
  });

  it('reads the apierr body into the action error', () => {
    const fromApierr = toActionError(parseApiError(apierr, 404));

    expect(fromApierr).toMatchObject({
      code: 'interface_not_found',
      message: 'Interface feth0 does not exist on this host.',
      hint: 'Pick one of: en0, lo0.',
      requestId: 'REQ-1',
      details: [
        { field: 'interface', reason: 'does not exist' },
        { field: 'attachment', reason: 'is not approved' },
      ],
    });
  });

  it('keeps the field a refusal names, so a step-up refusal lands on its input', () => {
    const wrongPassword = JSON.stringify({
      code: 'permission_denied',
      message: 'That password is not correct.',
      field: 'password',
    });

    expect(toActionError(parseApiError(wrongPassword, 403))).toMatchObject({
      code: 'permission_denied',
      field: 'password',
    });
  });

  it('keeps the daemon-specific code on the ApiError for callers that branch on it', () => {
    expect(parseApiError(apierr, 404).code).toBe('interface_not_found');
    expect(parseApiError(JSON.stringify({ code: 'precondition', message: 'x' }), 422).code).toBe(
      'precondition',
    );
  });

  it('derives the code from the status when the daemon sends a code the fleet does not know', () => {
    const wire = toActionError(
      parseApiError(JSON.stringify({ code: 'config_read_failed', message: 'Cannot read it' }), 500),
    );
    expect(wire).toMatchObject({ code: 'internal', message: 'Cannot read it' });
  });

  it('puts the source line in front of a finding that has one', () => {
    const wire = toActionError(
      new ApiError('Configuration validation failed', 400, 'config_invalid', [
        { issue: 'mapping values are not allowed here', line: 3, field: 'devices' },
      ]),
    );
    expect(wire.details).toEqual([
      { field: 'devices', reason: 'line 3: mapping values are not allowed here' },
    ]);
  });

  it.each([
    ['no response', new NetworkError(), 'Could not reach the daemon.'],
    ['a timeout', new TimeoutError(), 'The daemon did not answer in time.'],
    ['a fetch failure', new TypeError('Failed to fetch'), 'Could not reach the daemon.'],
  ])('words %s itself, with a next step', (_name, thrown, message) => {
    const wire = toActionError(thrown);
    expect(wire.message).toBe(message);
    expect(wire.hint).toMatch(/daemon is running/);
  });

  it('says a cancelled request was cancelled', () => {
    const wire = toActionError(new DOMException('Aborted', 'AbortError'));
    expect(wire).toMatchObject({ code: 'aborted', message: 'The action was cancelled.' });
  });

  it('keeps the message of an error the interface raised itself, and never stringifies a non-error', () => {
    expect(toActionError(new Error('Choose a file first.')).message).toBe('Choose a file first.');
    expect(toActionError({ weird: true }).message).toBe('Something went wrong in the interface.');
  });
});
