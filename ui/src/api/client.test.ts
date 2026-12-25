import { afterEach, beforeEach, describe, expect, it, onTestFinished, vi } from 'vitest';
import { required } from '../test/required';

// Mock fetch globally
const mockFetch = vi.fn();
vi.stubGlobal('fetch', mockFetch);

// Mock import.meta.env
vi.stubGlobal('import', { meta: { env: { VITE_API_BASE: '' } } });

/**
 * Minimal fake XMLHttpRequest for exercising uploadPcapWithProgress, which
 * uses XHR (not fetch) specifically so it can observe xhr.upload.onprogress
 * — something fetch has no cross-browser way to report.
 */
class FakeXHR {
  static instances: FakeXHR[] = [];

  method = '';
  url = '';
  readonly headers: Record<string, string> = {};
  withCredentials = false;
  timeout = 0;
  status = 0;
  statusText = '';
  responseText = '';
  sentBody: string | undefined;
  upload: { onprogress: ((event: ProgressEvent) => void) | null } = { onprogress: null };
  onload: (() => void) | null = null;
  onerror: (() => void) | null = null;
  ontimeout: (() => void) | null = null;
  onabort: (() => void) | null = null;

  constructor() {
    FakeXHR.instances.push(this);
  }

  open(method: string, url: string) {
    this.method = method;
    this.url = url;
  }

  setRequestHeader(key: string, value: string) {
    this.headers[key] = value;
  }

  send(body?: string) {
    this.sentBody = body;
  }

  abort() {
    this.onabort?.();
  }
}

describe('API Client', () => {
  beforeEach(() => {
    mockFetch.mockReset();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  describe('toCamelCase response conversion', () => {
    it('converts snake_case keys to camelCase', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve({ device_name: 'test', ip_address: '1.2.3.4' }),
      });

      // Import dynamically to use mocked environment
      const { fetchVersion } = await import('./client');
      const result = await fetchVersion();
      expect(result).toHaveProperty('deviceName');
      expect(result).toHaveProperty('ipAddress');
    });

    it('handles nested objects', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve({ outer_key: { inner_key: 'value' } }),
      });

      const { fetchVersion } = await import('./client');
      const result = await fetchVersion();
      const typed = result as unknown as Record<string, Record<string, string>>;
      expect(typed.outerKey?.innerKey).toBe('value');
    });

    it('handles arrays', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve([{ device_name: 'a' }, { device_name: 'b' }]),
      });

      const { fetchDevices } = await import('./client');
      const result = await fetchDevices('hospital');
      expect(result).toHaveLength(2);
    });
  });

  describe('URL building', () => {
    it('prepends API base to relative paths', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve({}),
      });

      const { fetchVersion } = await import('./client');
      await fetchVersion();

      expect(mockFetch).toHaveBeenCalledWith(
        expect.stringContaining('/api/v1/version'),
        expect.any(Object),
      );
    });
  });

  describe('error handling', () => {
    it('throws on non-OK responses', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 404,
        statusText: 'Not Found',
        text: () => Promise.resolve('Not Found'),
      });

      const { fetchVersion } = await import('./client');
      await expect(fetchVersion()).rejects.toThrow('Not Found');
    });

    it('throws network error for TypeError', async () => {
      // Skip backoff delays by resolving setTimeout immediately
      const origSetTimeout = globalThis.setTimeout;
      vi.stubGlobal('setTimeout', (fn: () => void) => origSetTimeout(fn, 0));

      // Mock all 4 attempts (initial + 3 retries) to reject with TypeError
      mockFetch
        .mockRejectedValueOnce(new TypeError('Failed to fetch'))
        .mockRejectedValueOnce(new TypeError('Failed to fetch'))
        .mockRejectedValueOnce(new TypeError('Failed to fetch'))
        .mockRejectedValueOnce(new TypeError('Failed to fetch'));

      const { fetchVersion } = await import('./client');
      await expect(fetchVersion()).rejects.toThrow('Network error');
      vi.stubGlobal('setTimeout', origSetTimeout);
    });

    it('throws timeout error for AbortError', async () => {
      mockFetch.mockRejectedValueOnce(new DOMException('Aborted', 'AbortError'));

      const { fetchVersion } = await import('./client');
      await expect(fetchVersion()).rejects.toThrow('Request timeout');
    });
  });

  describe('giving up on a request', () => {
    // Like fetch itself: no answer until the signal it was given aborts.
    const neverAnswers = (_url: string, init: RequestInit) =>
      new Promise((_resolve, reject) => {
        init.signal?.addEventListener('abort', () =>
          reject(new DOMException('Aborted', 'AbortError')),
        );
      });

    it('stops a request the daemon does not answer in 30 seconds', async () => {
      vi.useFakeTimers();
      onTestFinished(() => {
        vi.useRealTimers();
      });
      mockFetch.mockImplementation(neverAnswers);

      const { request } = await import('./requestCore');
      const settled = vi.fn();
      const pending = request('/api/v1/version').catch(settled);

      await vi.advanceTimersByTimeAsync(29_999);
      expect(settled).not.toHaveBeenCalled();
      await vi.advanceTimersByTimeAsync(1);
      await pending;

      expect(settled).toHaveBeenCalledWith(expect.objectContaining({ code: 'TIMEOUT_ERROR' }));
      expect(mockFetch).toHaveBeenCalledTimes(1);
    });

    it('reports the abort, not a timeout, when the caller cancels', async () => {
      mockFetch.mockImplementation(neverAnswers);
      const caller = new AbortController();

      const { request } = await import('./requestCore');
      const pending = request('/api/v1/version', { signal: caller.signal });
      await vi.waitFor(() => expect(mockFetch).toHaveBeenCalledTimes(1));
      caller.abort();

      await expect(pending).rejects.toMatchObject({ name: 'AbortError' });
      expect(mockFetch).toHaveBeenCalledTimes(1);
    });

    it('sends nothing when the caller had already cancelled', async () => {
      const { request } = await import('./requestCore');

      await expect(
        request('/api/v1/version', { signal: AbortSignal.abort() }),
      ).rejects.toMatchObject({ name: 'AbortError' });
      expect(mockFetch).not.toHaveBeenCalled();
    });
  });

  describe('session cookie', () => {
    it('sends the request with credentials and no bearer header', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve({}),
      });

      const { fetchVersion } = await import('./client');
      await fetchVersion();

      const init = mockFetch.mock.calls[0]?.[1] as RequestInit;
      expect(init.credentials).toBe('same-origin');
      expect((init.headers as Headers).get('Authorization')).toBeNull();
    });
  });

  describe('csrf header', () => {
    it('fetches and includes CSRF token for state-changing requests', async () => {
      mockFetch
        .mockResolvedValueOnce({
          ok: true,
          json: () => Promise.resolve({ token: 'csrf-token' }),
        })
        .mockResolvedValueOnce({
          ok: true,
          json: () => Promise.resolve({ packetsThreshold: 100, webhookUrl: '' }),
        });

      const { updateAlerts } = await import('./client');
      await updateAlerts({ packetsThreshold: 100, webhookUrl: '' }, 'r1');

      expect(mockFetch).toHaveBeenCalledTimes(2);
      expect(mockFetch.mock.calls[0]?.[0]).toContain('/api/v1/csrf-token');

      const headers = mockFetch.mock.calls[1]?.[1]?.headers as Headers;
      expect(headers.get('X-Csrf-Token')).toBe('csrf-token');
      expect(headers.get('If-Match')).toBe('"r1"');
    });
  });

  describe('retry logic', () => {
    let origSetTimeout: typeof globalThis.setTimeout;

    beforeEach(() => {
      // Skip backoff delays by making setTimeout resolve immediately
      origSetTimeout = globalThis.setTimeout;
      vi.stubGlobal('setTimeout', (fn: () => void) => origSetTimeout(fn, 0));
    });

    afterEach(() => {
      vi.stubGlobal('setTimeout', origSetTimeout);
    });

    it('retries on transient 5xx errors', async () => {
      mockFetch
        .mockResolvedValueOnce({ ok: false, status: 500, statusText: 'Internal Server Error' })
        .mockResolvedValueOnce({ ok: false, status: 502, statusText: 'Bad Gateway' })
        .mockResolvedValueOnce({
          ok: true,
          json: () => Promise.resolve({ version: '1.0' }),
        });

      const { fetchVersion } = await import('./client');
      const result = await fetchVersion();
      expect(result).toHaveProperty('version', '1.0');
      expect(mockFetch).toHaveBeenCalledTimes(3);
    });

    // Every 503 the daemon sends is a state answer (a library that did not
    // open), never overload. Retrying it held idle pages on a spinner for the
    // full 1+2+4 s backoff before they could show their idle state.
    it('does not retry a 503', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 503,
        statusText: 'Service Unavailable',
        text: () =>
          Promise.resolve(
            '{"code":"unavailable","message":"The content library failed to open.","requestId":"R1"}',
          ),
      });

      const { fetchConfig } = await import('./client');
      await expect(fetchConfig()).rejects.toMatchObject({
        status: 503,
        code: 'unavailable',
        requestId: 'R1',
      });
      expect(mockFetch).toHaveBeenCalledTimes(1);
    });

    it('does not retry on 4xx errors', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: false,
        status: 400,
        statusText: 'Bad Request',
        text: () => Promise.resolve('Bad Request'),
      });

      const { fetchVersion } = await import('./client');
      await expect(fetchVersion()).rejects.toThrow('Bad Request');
      expect(mockFetch).toHaveBeenCalledTimes(1);
    });

    it('retries on network errors (TypeError)', async () => {
      mockFetch
        .mockRejectedValueOnce(new TypeError('Failed to fetch'))
        .mockRejectedValueOnce(new TypeError('Failed to fetch'))
        .mockResolvedValueOnce({
          ok: true,
          json: () => Promise.resolve({}),
        });

      const { fetchVersion } = await import('./client');
      const result = await fetchVersion();
      expect(result).toBeDefined();
      expect(mockFetch).toHaveBeenCalledTimes(3);
    });
  });

  describe('state-changing requests', () => {
    // A dropped start may already have run on the daemon; one click must stay
    // one request (#3393).
    it.each([
      ['a dropped connection', () => Promise.reject(new TypeError('Failed to fetch'))],
      [
        'a 502',
        () =>
          Promise.resolve({
            ok: false,
            status: 502,
            statusText: 'Bad Gateway',
            text: () => Promise.resolve('Bad Gateway'),
          }),
      ],
    ])('are not retried after %s', async (_, fail) => {
      // The CSRF token may already be cached from an earlier test, so answer
      // by URL rather than by call order.
      mockFetch.mockImplementation((url: string) =>
        url.endsWith('/api/v1/csrf-token')
          ? Promise.resolve({ ok: true, json: () => Promise.resolve({ token: 't' }) })
          : fail(),
      );
      const { startSimulation } = await import('./client');
      await expect(
        startSimulation({ interface: 'eth0', scenarioName: 'hospital' }),
      ).rejects.toBeDefined();
      const starts = mockFetch.mock.calls.filter(([url]) =>
        String(url).endsWith('/api/v1/simulation'),
      );
      expect(starts).toHaveLength(1);
    });
  });

  describe('device create/update payloads', () => {
    beforeEach(() => {
      mockFetch.mockResolvedValue({
        ok: true,
        json: () => Promise.resolve({ success: true }),
      });
    });

    // The device editor saves the authored document, not the camelCase
    // projection. `DeviceUpdateRequest` declares no `hostname`, and every
    // fetched device carries one, so posting the projection back made the
    // strict decoder answer `400 invalid_request` naming no field — every
    // save of an existing device failed. One shape removes the class.
    it('createDevice sends the name and the authored document', async () => {
      const { createDevice } = await import('./client');
      await createDevice('sw1', 'name: sw1\nmac: 00:11:22:33:44:55\n');

      const [, options] = required(mockFetch.mock.calls[0], 'the createDevice fetch call');
      const sent = JSON.parse((options as RequestInit).body as string);
      expect(sent).toEqual({ hostname: 'sw1', rawYaml: 'name: sw1\nmac: 00:11:22:33:44:55\n' });
    });

    it('updateDevice sends only the authored document, named by the URL', async () => {
      const { updateDevice } = await import('./client');
      await updateDevice('sw1', 'name: sw1\nmac: 00:11:22:33:44:55\n', 'r1');

      const [url, options] = required(mockFetch.mock.calls[0], 'the updateDevice fetch call');
      const sent = JSON.parse((options as RequestInit).body as string);
      expect(url).toContain('/api/v1/config/devices/sw1');
      expect(new Headers((options as RequestInit).headers).get('If-Match')).toBe('"r1"');
      expect(sent).toEqual({ rawYaml: 'name: sw1\nmac: 00:11:22:33:44:55\n' });
    });
  });

  describe('uploadPcapWithProgress', () => {
    beforeEach(() => {
      FakeXHR.instances = [];
      vi.stubGlobal('XMLHttpRequest', FakeXHR);
    });

    it('reports upload progress and resolves with the camel-cased response', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve({ token: 'csrf-token' }),
      });

      const { uploadPcapWithProgress } = await import('./client');
      const onProgress = vi.fn();

      const promise = uploadPcapWithProgress({ filename: 'x.pcap', data: 'AAAA' }, onProgress);

      await vi.waitFor(() => expect(FakeXHR.instances).toHaveLength(1));
      const xhr = required(FakeXHR.instances[0], 'the upload XHR');
      expect(xhr.method).toBe('POST');
      // Headers normalizes names to lowercase when iterated.
      expect(xhr.headers['x-csrf-token']).toBe('csrf-token');

      xhr.upload.onprogress?.({ lengthComputable: true, loaded: 50, total: 100 } as ProgressEvent);
      expect(onProgress).toHaveBeenCalledWith(50);

      xhr.status = 200;
      xhr.responseText = JSON.stringify({
        success: true,
        analysis_id: 'abc123',
        message: 'Successfully analyzed 3 packets',
      });
      xhr.onload?.();

      await expect(promise).resolves.toEqual({
        success: true,
        analysisId: 'abc123',
        message: 'Successfully analyzed 3 packets',
      });
    });

    it('rejects with the structured over-limit error on 413', async () => {
      mockFetch.mockResolvedValueOnce({
        ok: true,
        json: () => Promise.resolve({ token: 'csrf-token' }),
      });

      const { uploadPcapWithProgress } = await import('./client');
      const promise = uploadPcapWithProgress({ filename: 'big.pcap', data: 'AAAA' }, vi.fn());

      await vi.waitFor(() => expect(FakeXHR.instances).toHaveLength(1));
      const xhr = required(FakeXHR.instances[0], 'the upload XHR');

      xhr.status = 400;
      xhr.statusText = 'Bad Request';
      xhr.responseText = JSON.stringify({
        code: 'invalid_input',
        message: 'The request body is larger than the 140.0 MB this endpoint accepts.',
        hint: 'Send a smaller body; split a large file into several uploads.',
        field: 'body',
        requestId: 'R2',
      });
      xhr.onload?.();

      await expect(promise).rejects.toMatchObject({
        code: 'invalid_input',
        status: 400,
        field: 'body',
        hint: 'Send a smaller body; split a large file into several uploads.',
        requestId: 'R2',
      });
    });
  });
});
