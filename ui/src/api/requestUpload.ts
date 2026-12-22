import { ApiError, NetworkError, TimeoutError } from './errors';
import { parseApiError } from './parseApiError';
import {
  buildRequestHeaders,
  buildUrl,
  invalidatePendingReads,
  notifyIfAuthenticationFailed,
  toCamelCase,
  withSession,
} from './requestCore';

/**
 * requestJsonWithProgress is the XHR-based cousin of requestJson() (see
 * requestCore.ts), split into its own module to keep requestCore under the
 * file-size cap. Used only where upload progress needs to be observable
 * (e.g. the PCAP uploader) — fetch() has no cross-browser way to report
 * upload progress, so this goes through XMLHttpRequest instead, sharing
 * the same CSRF/auth header construction, snake_case/camelCase conversion,
 * and error-parsing as the rest of the client. Unlike request(), a single
 * attempt is made (no 5xx retry): retrying would silently restart the
 * transfer and reset the caller's progress bar.
 */

// Large captures over slow links need more headroom than a regular JSON
// request; the server enforces its own hard cap (MaxPCAPUploadBodySize),
// this is just how long the client waits for that transfer to complete.
const UPLOAD_TIMEOUT_MS = 5 * 60_000;

interface UploadAnswer {
  status: number;
  statusText: string;
  text: string;
}

export async function requestJsonWithProgress<T>(
  path: string,
  payload: unknown,
  onProgress: (percent: number) => void,
  signal?: AbortSignal,
): Promise<T> {
  // An upload refused because the access cookie expired mid-session is sent
  // once more after a refresh; the progress bar restarts with it.
  const answer = await withSession(
    () => send(path, payload, onProgress, signal),
    (outcome) => outcome.status === 'fulfilled' && outcome.value.status === 401,
  );
  if (answer.status < 200 || answer.status >= 300) {
    notifyIfAuthenticationFailed(answer.status);
    throw parseApiError(answer.text, answer.status, answer.statusText);
  }
  invalidatePendingReads();
  try {
    return toCamelCase(JSON.parse(answer.text) as T);
  } catch {
    throw new ApiError('Invalid JSON response', answer.status);
  }
}

async function send(
  path: string,
  payload: unknown,
  onProgress: (percent: number) => void,
  signal: AbortSignal | undefined,
): Promise<UploadAnswer> {
  if (signal?.aborted) {
    throw new DOMException('Request aborted', 'AbortError');
  }
  const headers = await buildRequestHeaders(path, { method: 'POST' });
  headers.set('Content-Type', 'application/json');

  return new Promise<UploadAnswer>((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open('POST', buildUrl(path));
    xhr.withCredentials = true;
    xhr.timeout = UPLOAD_TIMEOUT_MS;
    headers.forEach((value, key) => {
      xhr.setRequestHeader(key, value);
    });

    const onAbort = () => xhr.abort();
    signal?.addEventListener('abort', onAbort);
    const cleanup = () => signal?.removeEventListener('abort', onAbort);

    xhr.upload.onprogress = (event) => {
      if (event.lengthComputable) {
        onProgress(Math.round((event.loaded / event.total) * 100));
      }
    };
    xhr.onload = () => {
      cleanup();
      resolve({ status: xhr.status, statusText: xhr.statusText, text: xhr.responseText });
    };
    xhr.onerror = () => {
      cleanup();
      reject(new NetworkError());
    };
    xhr.ontimeout = () => {
      cleanup();
      reject(new TimeoutError());
    };
    xhr.onabort = () => {
      cleanup();
      reject(new DOMException('Request aborted', 'AbortError'));
    };

    xhr.send(JSON.stringify(payload));
  });
}
