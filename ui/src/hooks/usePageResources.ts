import {
  fetchAlerts,
  fetchCaptureStatus,
  fetchConfig,
  fetchDevices,
  fetchSegments,
  fetchTopology,
  fetchUsableInterfaces,
} from '../api/client';
import { fetchLibraryPcaps, fetchLibraryWalks, type LibraryFileEntry } from '../api/library-client';
import { POLL_INTERVALS } from '../constants/polling';
import { type ResourceOptions, useApiResource } from './useApiResource';

// The running YAML: nothing to read until a scenario runs, and the daemon
// answers an idle read with a 422.
export const useConfigResource = (sessionId: string | null) =>
  useApiResource(fetchConfig, ['config'], {
    intervalMs: POLL_INTERVALS.verySlow,
    enabled: sessionId !== null,
  });
export const useAlertsResource = () =>
  useApiResource(fetchAlerts, ['alerts'], { intervalMs: POLL_INTERVALS.slow, errorToast: true });
export const useCaptureResource = () =>
  useApiResource(fetchCaptureStatus, ['capture'], { intervalMs: POLL_INTERVALS.fast });
export const useUsableInterfacesResource = () =>
  useApiResource(fetchUsableInterfaces, ['interfaces', 'usable']);

export const useLibraryResource = (
  kind: 'walks' | 'pcaps',
  options: ResourceOptions<LibraryFileEntry[]> = {},
) =>
  useApiResource(
    kind === 'walks' ? fetchLibraryWalks : fetchLibraryPcaps,
    ['library', kind],
    options,
  );

export const useTopologyResource = (sessionId: string | null) =>
  useApiResource(() => fetchTopology(sessionId ?? ''), ['topology', sessionId], {
    intervalMs: POLL_INTERVALS.slow,
    enabled: sessionId !== null,
  });

// Only the Devices page reads the session's device list; the topology carries
// its own node fields, so no other page polls this body.
export const useDevicesResource = (sessionId: string | null) =>
  useApiResource(() => fetchDevices(sessionId ?? ''), ['devices', sessionId], {
    intervalMs: POLL_INTERVALS.slow,
    enabled: sessionId !== null,
  });

export const useSegmentsResource = (sessionId: string | null) =>
  useApiResource(() => fetchSegments(sessionId ?? ''), ['segments', sessionId], {
    intervalMs: POLL_INTERVALS.slow,
    enabled: sessionId !== null,
  });
