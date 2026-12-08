import { ApiError, NetworkError, TimeoutError } from './errors';
import { parseApiError } from './parseApiError';
import {
  buildRequestHeaders,
  buildUrl,
  invalidatePendingReads,
  notifyIfAuthenticationFailed,
  refreshSession,
  toCamelCase,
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

export function requestJsonWithProgress<T>(
  path: string,
  payload: unknown,
  onProgress: (percent: number) => void,
  signal?: AbortSignal,
): Promise<T> {
  return upload<T>(path, payload, onProgress, signal, false);
}

// An upload refused 401 because the access cookie expired mid-session is sent
// once more after a refresh; the progress bar restarts with it.
function upload<T>(
  path: string,
  payload: unknown,
  onProgress: (percent: number) => void,
  signal: AbortSignal | undefined,
  refreshed: boolean,
): Promise<T> {
  return new Promise<T>((resolve, reject) => {
    if (signal?.aborted) {
      reject(new DOMException('Request aborted', 'AbortError'));
      return;
    }

    buildRequestHeaders(path, { method: 'POST' })
      .then((headers) => {
        headers.set('Content-Type', 'application/json');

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
          if (xhr.status >= 200 && xhr.status < 300) {
            invalidatePendingReads();
            try {
              resolve(toCamelCase(JSON.parse(xhr.responseText) as T));
            } catch {
              reject(new ApiError('Invalid JSON response', xhr.status));
            }
            return;
          }
          const failure = parseApiError(xhr.responseText, xhr.status, xhr.statusText);
          if (xhr.status === 401 && !refreshed) {
            void refreshSession().then((ok) => {
              if (ok) {
                upload<T>(path, payload, onProgress, signal, true).then(resolve, reject);
                return;
              }
              notifyIfAuthenticationFailed(401);
              reject(failure);
            });
            return;
          }
          notifyIfAuthenticationFailed(xhr.status);
          reject(failure);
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
      })
      .catch(reject);
  });
}
