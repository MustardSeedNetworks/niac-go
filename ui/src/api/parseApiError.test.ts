import { describe, expect, it } from 'vitest';
import { parseApiError } from './parseApiError';

// The daemon quotes the X-Request-ID it logged a failure under in the error
// body; keeping it lets an inline error point at the daemon log line (#3207).
describe('parseApiError', () => {
  it.each([
    {
      name: 'keeps the request id the daemon sent',
      body: JSON.stringify({
        code: 'internal',
        message: "The library's networks could not be listed.",
        requestId: 'REQ123',
      }),
      want: {
        code: 'internal',
        message: "The library's networks could not be listed.",
        requestId: 'REQ123',
      },
    },
    {
      name: 'leaves it unset when there was none',
      body: JSON.stringify({ code: 'not_found', message: 'Network not found' }),
      want: { code: 'not_found', message: 'Network not found', requestId: undefined },
    },
    {
      name: 'takes the code from the status, not the retired {error} envelope',
      body: JSON.stringify({ error: 'not_found', message: 'Network not found' }),
      want: { code: 'internal', message: 'Network not found' },
    },
    {
      name: 'leaves it unset for a body that is not JSON',
      body: 'upstream exploded',
      want: { code: 'API_ERROR', message: 'upstream exploded', requestId: undefined },
    },
  ])('$name', ({ body, want }) => {
    expect(parseApiError(body, 500)).toMatchObject({ status: 500, ...want });
  });
});

// The apierr body names the input at fault and folds a finding's source
// position into its field; the editor highlights that line.
describe('parseApiError (apierr field and positions)', () => {
  it.each([
    {
      name: 'reads code, message, hint, field and request id',
      body: JSON.stringify({
        code: 'interface_not_approved',
        message: 'interface "feth0" is not approved',
        hint: 'Run `sudo niac attachment-policy add feth0=direct`.',
        field: 'interface',
        requestId: 'REQ123',
      }),
      want: {
        code: 'interface_not_approved',
        message: 'interface "feth0" is not approved',
        hint: 'Run `sudo niac attachment-policy add feth0=direct`.',
        field: 'interface',
        requestId: 'REQ123',
        details: [],
      },
    },
    {
      name: 'maps findings and their source positions',
      body: JSON.stringify({
        code: 'config_invalid',
        message: 'The configuration is invalid.',
        requestId: 'R',
        details: [
          { field: 'devices[1].mac (line 7, column 3)', reason: 'duplicate MAC address' },
          { field: 'line 3', reason: 'mapping values are not allowed' },
          { field: 'sessionId', reason: 'required' },
          { reason: 'two devices share 10.0.0.1' },
        ],
      }),
      want: {
        code: 'config_invalid',
        details: [
          { field: 'devices[1].mac (line 7, column 3)', reason: 'duplicate MAC address' },
          { field: 'line 3', reason: 'mapping values are not allowed' },
          { field: 'sessionId', reason: 'required' },
          { reason: 'two devices share 10.0.0.1' },
        ],
      },
    },
    {
      name: 'leaves the request id unset for a body that is not JSON',
      body: 'upstream exploded',
      want: { code: 'API_ERROR', message: 'upstream exploded', requestId: undefined },
    },
  ])('$name', ({ body, want }) => {
    expect(parseApiError(body, 500)).toMatchObject({ status: 500, ...want });
  });
});
