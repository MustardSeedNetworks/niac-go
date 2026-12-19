import {
  type BuildVersion,
  useBuildVersion as useSharedBuildVersion,
  type VersionRequest,
} from '@mustardseednetworks/ui-shared/useBuildVersion';
import { pageFetch } from '../api/pageFetch';

// pageFetch ties the request to the page's lifetime, like every other niac fetch.
const requestVersion: VersionRequest = (signal) =>
  pageFetch('/__version', { cache: 'no-store', headers: { Accept: 'application/json' }, signal });

export const useBuildVersion = (): BuildVersion => useSharedBuildVersion(requestVersion);
