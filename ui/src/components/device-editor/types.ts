import type { LibraryFileEntry } from '../../api/library-client';
import type { Device } from '../../api/types';

/**
 * Common props for all protocol section components
 */
export interface ProtocolSectionBaseProps {
  device: Device;
  isExpanded: boolean;
  onToggle: () => void;
}

/**
 * Props for protocol sections that can be enabled/disabled
 */
export interface ProtocolSectionProps extends ProtocolSectionBaseProps {
  onUpdate: <K extends keyof Device>(field: K, value: Device[K]) => void;
}

/**
 * Props for SNMP section (needs walk files)
 */
export interface SNMPSectionProps extends ProtocolSectionProps {
  walkFiles: LibraryFileEntry[] | null;
  /** True for an unsaved device — gates the synthesize-walk control, which 404s until the device exists server-side. */
  isNewDevice: boolean;
}
