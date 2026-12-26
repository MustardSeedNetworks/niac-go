/**
 * The help page names settings of the config file. This holds them against the
 * published schema, so that a renamed or invented setting turns it red.
 * cmd/niac/help_settings_test.go checks the examples with the config loader.
 */
import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { describe, expect, it } from 'vitest';
import { categories, faq, features, items } from './help-content';

interface Schema {
  $ref?: string;
  $defs?: Record<string, Schema>;
  type?: string;
  enum?: string[];
  properties?: Record<string, Schema>;
  items?: Schema;
}

const root = JSON.parse(
  readFileSync(join(import.meta.dirname, '../../../docs/schemas/niac.schema.json'), 'utf8'),
) as Schema;

const resolve = (schema: Schema | undefined): Schema | undefined => {
  const name = schema?.$ref?.split('/').at(-1);
  return name === undefined ? schema : resolve(root.$defs?.[name]);
};

/** The schema at a path such as `devices[].lldp.ttl`, below from. */
const at = (path: string, from: Schema | undefined = root): Schema | undefined =>
  path.split('.').reduce<Schema | undefined>((parent, segment) => {
    const child = resolve(resolve(parent)?.properties?.[segment.replace(/\[\d*\]$/, '')]);
    return segment.endsWith(']') ? resolve(child?.items) : child;
  }, from);

const device = at('devices[]');

/** Every setting, and every value of a setting with a fixed choice. */
const knownNames = new Set(
  [root, ...Object.values(root.$defs ?? {})].flatMap(({ properties }) =>
    Object.entries(properties ?? {}).flatMap(([name, setting]) => [name, ...(setting.enum ?? [])]),
  ),
);

/** The settings that a text names and the schema does not have. */
const wrongSettings = (text: string): string[] => {
  const paths = [...text.matchAll(/devices\[\d*\](?:\.\w+(?:\[\d*\])?)+/g)].map(([path]) => path);
  const quoted = [...text.matchAll(/`([a-z][\w.[\]]*)(?:: [^`]*)?`/g)].flatMap(
    ([, name]) => name ?? [],
  );
  return [
    ...paths.filter((path) => at(path) === undefined),
    // A name with an underscore can only be a setting; one with a dot can also
    // be a file, unless it starts with a block of a device.
    ...quoted.filter((name) => {
      if (name.startsWith('devices[')) return false;
      if (!name.includes('.')) return name.includes('_') && !knownNames.has(name);
      const block = name.replace(/[.[].*$/, '');
      if (device?.properties?.[block]) return at(name, device) === undefined;
      return name.includes('_') && !knownNames.has(block);
    }),
  ];
};

const strings = (value: unknown): string[] => {
  if (typeof value === 'string') return [value];
  return typeof value === 'object' && value !== null ? Object.values(value).flatMap(strings) : [];
};

const fields = items.flatMap((item) =>
  item.configFields.map((field) => ({ ...field, where: `${item.id}: ${field.path}` })),
);

describe('settings on the help page', () => {
  it.each(fields)('$where exists and has the type the page gives', ({ path, type }) => {
    const schema = at(path);
    const element = resolve(schema?.items)?.type;
    const [stated] = type.split(' ');
    expect(stated === 'path' ? 'string' : stated).toBe(
      schema?.type === 'array' ? `${element}[]` : schema?.type,
    );
  });

  it('are spelled as in the schema wherever a text names them', () => {
    expect(strings([items, categories, faq, features]).flatMap(wrongSettings)).toEqual([]);
  });

  it.each([
    'Set `devices[].snmp.sys_descr`.',
    'Set devices[].arp.enabled.',
    'Set `server_header` on the block.',
    'Pair with `snmp_agent.trap.enabled: true`.',
  ])('finds the mistake in %s', (text) => {
    expect(wrongSettings(text)).not.toEqual([]);
  });
});
