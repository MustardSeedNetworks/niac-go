import type { ActionErrorWire } from './actionError';
import { pageFetch } from './pageFetch';
import { buildUrl, request, requestBlob } from './requestCore';
import { NO_RETRY, stepUpHeaders } from './stepUp';

/**
 * What Settings > Daemon offers an operator without a shell on the host: the
 * daemon's readiness, the support bundle, and the content library's backup and
 * restore.
 */

/** An archive can hold gigabytes of captures; the daemon allows as long. */
const ARCHIVE_TIMEOUT_MS = 30 * 60_000;
/** Collecting a bundle reads and redacts every scenario in the library. */
const BUNDLE_TIMEOUT_MS = 2 * 60_000;

export interface ReadinessResponse {
  status: string;
  checks: Record<string, { status: string; error?: string }>;
}

/** The readiness checks. Not ready is a 503 with the same body, not a failure. */
export async function fetchReadiness(signal: AbortSignal): Promise<ReadinessResponse> {
  const response = await pageFetch(buildUrl('/health/ready'), { cache: 'no-store', signal });
  return (await response.json()) as ReadinessResponse;
}

export const downloadSupportBundle = () =>
  requestBlob('/api/v1/support-bundle', {}, BUNDLE_TIMEOUT_MS);

/** A POST: scenarios carry the credentials they simulate, so it is admin only. */
export const downloadLibraryBackup = () =>
  requestBlob('/api/v1/library/backup', { method: 'POST' }, ARCHIVE_TIMEOUT_MS);

export interface LibraryRestoreResponse {
  status: string;
  /** What the archive holds besides a library, which was not restored. */
  skipped?: string[];
  /** How many more there are than `skipped` names. */
  skippedMore?: number;
}

/** Replace the content library with a backup, confirmed with the password. */
export async function restoreLibrary(
  file: File,
  password: string,
): Promise<LibraryRestoreResponse> {
  const headers = await stepUpHeaders(password);
  return await request<LibraryRestoreResponse>(
    '/api/v1/library/restore',
    { method: 'POST', body: file, headers: { ...headers, 'Content-Type': 'application/gzip' } },
    NO_RETRY,
    ARCHIVE_TIMEOUT_MS,
  );
}

/** Hand the browser a file under a dated name. */
export function saveFile(blob: Blob, name: string): void {
  const url = URL.createObjectURL(blob);
  const link = document.createElement('a');
  link.href = url;
  link.download = `${name}-${new Date().toISOString().slice(0, 10)}.tar.gz`;
  document.body.appendChild(link);
  link.click();
  link.remove();
  URL.revokeObjectURL(url);
}

/** The refusal belongs to the chosen file, not to the password. */
export const isFileRefusal = (error: ActionErrorWire | null): boolean => error?.field === 'file';
