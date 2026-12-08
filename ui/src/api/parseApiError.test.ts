import { describe, expect, it } from 'vitest';
import { parseApiError } from './parseApiError';

// The daemon quotes the X-Request-ID it logged a failure under in the error
// body; keeping it lets an inline error point at the daemon log line (#3207).
describe('parseApiError', () => {
  it.each([
    {
      name: 'keeps the request id the daemon sent',
      body: JSON.stringify({
        error: 'library_list_failed',
        message: 'Failed to list networks',
        requestId: 'REQ123',
      }),
      want: {
        code: 'library_list_failed',
        message: 'Failed to list networks',
        requestId: 'REQ123',
      },
    },
    {
      name: 'leaves it unset when there was none',
      body: JSON.stringify({ error: 'not_found', message: 'Network not found' }),
      want: { code: 'not_found', message: 'Network not found', requestId: undefined },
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
