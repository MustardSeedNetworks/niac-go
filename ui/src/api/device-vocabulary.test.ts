/**
 * NIAC's device-type vocabulary is the shared map's vocabulary.
 *
 * The defect (#2095): `DeviceType` was a hand-written union that had drifted
 * from the Go schema, so `layer3-switch`, `printer` and `voip-phone`, all of
 * which the generated packs author, fell through to `unknown` and drew a
 * question mark. The schema is generated into this tree and the drawing
 * vocabulary lives in `@mustardseednetworks/topology-map`; these assertions
 * fail when the two stop agreeing, instead of shipping a question mark.
 */

import {
  AUTHORED_DEVICE_TYPES,
  type AuthoredDeviceType as MapAuthoredDeviceType,
  type DeviceType as MapDeviceType,
  normalizeDeviceType,
} from '@mustardseednetworks/topology-map';
import { describe, expect, expectTypeOf, it } from 'vitest';
import { DEVICE_TYPES as SCHEMA_DEVICE_TYPES } from '../components/device-editor/generated/sections.generated';
import type { AuthoredDeviceType, DeviceType } from './device-config-types';

describe('the schema and the map share one vocabulary', () => {
  it('lists the same authored types, in the same order', () => {
    expect(SCHEMA_DEVICE_TYPES).toEqual(AUTHORED_DEVICE_TYPES);
  });

  it('types the vocabulary identically', () => {
    expectTypeOf<AuthoredDeviceType>().toEqualTypeOf<MapAuthoredDeviceType>();
    expectTypeOf<DeviceType>().toEqualTypeOf<MapDeviceType>();
  });

  it.each(SCHEMA_DEVICE_TYPES)('%s does not fall through to unknown', (type) => {
    expect(normalizeDeviceType(type)).not.toBe('unknown');
  });

  // `type` is omitempty in the schema, so absent is a real state the UI has to
  // represent, but it is not a value an author can write.
  it('keeps unknown out of the authored vocabulary', () => {
    expect(SCHEMA_DEVICE_TYPES).not.toContain('unknown');
  });
});
