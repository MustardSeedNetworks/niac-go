import { Button } from '@mustardseednetworks/ui-shared/Button';
import { Checkbox } from '@mustardseednetworks/ui-shared/Checkbox';
import { FormField } from '@mustardseednetworks/ui-shared/FormField';
import { Input } from '@mustardseednetworks/ui-shared/Input';
import { Select } from '@mustardseednetworks/ui-shared/Select';
import { Plus, X } from 'lucide-react';
import { useTranslation } from 'react-i18next';
import { iconSizes } from '../../constants/sizes';
import { FieldHelp } from '../../ui/FieldHelp';
import type { AuthoredValue } from './generated/authored-device.generated';
import type { FieldDescriptor, SectionDescriptor } from './generated/sections.generated';

/**
 * Renders one field of the generated device-editor manifest.
 *
 * A few primitives cover every shape `converter.Device` can take, which is why
 * its authored fields need no hand-written form: a scalar (string / number /
 * boolean), a closed vocabulary, a list of scalars, a choice of several from a
 * closed vocabulary, a nested object, and a list of objects. `properties` is the one free-form map.
 *
 * Labels resolve through `t('editor.fields.<path>')` and fall back to the
 * schema's own title, so a field is readable the moment it exists and becomes
 * translated when a key is added — the manifest stays the single source.
 */

export interface SchemaFieldProps {
  field: FieldDescriptor;
  /** Dotted manifest path, used for the i18n key and the input id. */
  path: string;
  value: AuthoredValue;
  onChange: (value: AuthoredValue) => void;
  /**
   * Values to suggest for a string field, keyed by path. A schema `string` is
   * an open field the daemon resolves at load time — `snmp_agent.walk_file`
   * against the walk library — so the known values are offered without
   * becoming a closed vocabulary the form would reject a valid entry against.
   */
  suggestions?: Readonly<Record<string, readonly string[]>>;
}

const isRecord = (value: AuthoredValue): value is Record<string, AuthoredValue> =>
  typeof value === 'object' && value !== null && !Array.isArray(value);

const asList = (value: AuthoredValue): AuthoredValue[] => (Array.isArray(value) ? value : []);

/** The empty value a newly added list entry starts from. */
const blankEntry = (field: FieldDescriptor): AuthoredValue =>
  field.kind === 'objectList' ? {} : field.itemKind === 'integer' ? 0 : '';

export function SchemaField({ field, path, value, onChange, suggestions }: SchemaFieldProps) {
  const { t } = useTranslation('devices');
  const label = t(`editor.fields.${path}`, { defaultValue: field.title });
  const help = t(`editor.help.${path}`, { defaultValue: field.description ?? '' });
  const id = `device-${path.replace(/[.[\]]/g, '-')}`;

  if (field.kind === 'boolean') {
    return <Checkbox id={id} checked={value === true} onChange={onChange} label={label} />;
  }

  if (field.kind === 'enum') {
    return (
      <FormField
        label={label}
        labelAccessory={help ? <FieldHelp field={label} text={help} /> : undefined}
        id={id}
      >
        <Select
          id={id}
          value={typeof value === 'string' || typeof value === 'number' ? value : ''}
          onChange={(e) =>
            onChange(field.options?.find((option) => String(option) === e.target.value) ?? '')
          }
        >
          <option value="">{t('editor.fields.unset')}</option>
          {(field.options ?? []).map((option) => (
            <option key={option} value={option}>
              {option}
            </option>
          ))}
        </Select>
      </FormField>
    );
  }

  if (field.kind === 'integer' || field.kind === 'number') {
    return (
      <FormField
        label={label}
        labelAccessory={help ? <FieldHelp field={label} text={help} /> : undefined}
        id={id}
      >
        <Input
          id={id}
          type="number"
          value={typeof value === 'number' ? value : ''}
          min={field.minimum}
          max={field.maximum}
          step={field.kind === 'integer' ? 1 : 'any'}
          // An emptied number input means "unset", not zero: emitting 0 would
          // write a real value the author never chose.
          onChange={(e) => onChange(e.target.value === '' ? undefined : e.target.valueAsNumber)}
        />
      </FormField>
    );
  }

  if (field.kind === 'string') {
    const suggested = suggestions?.[path];
    return (
      <FormField
        label={label}
        labelAccessory={help ? <FieldHelp field={label} text={help} /> : undefined}
        id={id}
      >
        <Input
          id={id}
          type="text"
          value={typeof value === 'string' ? value : ''}
          pattern={field.pattern}
          list={suggested ? `${id}-suggestions` : undefined}
          onChange={(e) => onChange(e.target.value === '' ? undefined : e.target.value)}
        />
        {suggested && (
          <datalist id={`${id}-suggestions`}>
            {suggested.map((option) => (
              <option key={option} value={option} />
            ))}
          </datalist>
        )}
      </FormField>
    );
  }

  if (field.kind === 'object') {
    const nested = isRecord(value) ? value : {};
    return (
      <fieldset className="rounded-lg border border-surface-border bg-surface-base/40 pad stack">
        <legend className="label px-1">{label}</legend>
        <SchemaFieldList
          fields={field.fields ?? []}
          path={path}
          value={nested}
          onChange={(key, next) => onChange({ ...nested, [key]: next })}
          suggestions={suggestions}
        />
      </fieldset>
    );
  }

  if (field.kind === 'scalarList' && field.options) {
    const chosen = asList(value);
    return (
      <fieldset className="stack">
        <legend className="label px-1">
          {label}
          {help && <FieldHelp field={label} text={help} />}
        </legend>
        <div className="flex flex-wrap gap-comfortable">
          {field.options.map((option) => (
            <Checkbox
              key={option}
              id={`${id}-${option}`}
              checked={chosen.includes(option)}
              label={option}
              onChange={(checked) => {
                const next = checked
                  ? [...chosen, option]
                  : chosen.filter((entry) => entry !== option);
                onChange(next.length > 0 ? next : undefined);
              }}
            />
          ))}
        </div>
      </fieldset>
    );
  }

  if (field.kind === 'scalarList' || field.kind === 'objectList') {
    const entries = asList(value);
    const replace = (index: number, next: AuthoredValue) =>
      onChange(entries.map((entry, i) => (i === index ? next : entry)));

    return (
      <fieldset className="stack">
        <legend className="label px-1">{label}</legend>
        {entries.map((entry, index) => (
          // Entries are positional and reorderable by removal, so the index is
          // the identity; no entry field is guaranteed unique or even set.
          <div key={index} className="flex gap-compact items-start">
            <div className="flex-1">
              {field.kind === 'objectList' ? (
                <div className="rounded-lg border border-surface-border bg-surface-base/40 pad stack">
                  <SchemaFieldList
                    fields={field.fields ?? []}
                    path={`${path}[]`}
                    value={isRecord(entry) ? entry : {}}
                    onChange={(key, next) =>
                      replace(index, { ...(isRecord(entry) ? entry : {}), [key]: next })
                    }
                    suggestions={suggestions}
                  />
                </div>
              ) : (
                <Input
                  size="sm"
                  type={field.itemKind === 'integer' ? 'number' : 'text'}
                  value={typeof entry === 'string' || typeof entry === 'number' ? entry : ''}
                  onChange={(e) =>
                    replace(
                      index,
                      field.itemKind === 'integer' ? e.target.valueAsNumber : e.target.value,
                    )
                  }
                  aria-label={`${label} ${index + 1}`}
                />
              )}
            </div>
            <Button
              variant="ghost"
              size="sm"
              aria-label={t('editor.fields.removeEntry', { label })}
              onClick={() => onChange(entries.filter((_, i) => i !== index))}
            >
              <X className={iconSizes.sm} />
            </Button>
          </div>
        ))}
        <Button
          variant="ghost"
          size="sm"
          onClick={() => onChange([...entries, blankEntry(field)])}
          className="self-start"
        >
          <Plus className={iconSizes.sm} />
          {t('editor.fields.addEntry', { label })}
        </Button>
      </fieldset>
    );
  }

  return <MapField label={label} value={value} onChange={onChange} />;
}

/** The free-form `properties` map: author-defined keys, string values. */
function MapField({
  label,
  value,
  onChange,
}: {
  label: string;
  value: AuthoredValue;
  onChange: (value: AuthoredValue) => void;
}) {
  const { t } = useTranslation('devices');
  const entries = Object.entries(isRecord(value) ? value : {});

  return (
    <fieldset className="stack">
      <legend className="label px-1">{label}</legend>
      {entries.map(([key, entryValue], index) => (
        // The key is editable, so it cannot also be the React identity.
        <div key={index} className="flex gap-compact items-center">
          <Input
            size="sm"
            type="text"
            value={key}
            aria-label={t('editor.fields.mapKey')}
            onChange={(e) =>
              onChange(
                Object.fromEntries(
                  entries.map(([k, v], i) => (i === index ? [e.target.value, v] : [k, v])),
                ),
              )
            }
          />
          <Input
            size="sm"
            type="text"
            value={typeof entryValue === 'string' ? entryValue : ''}
            aria-label={t('editor.fields.mapValue')}
            onChange={(e) =>
              onChange(
                Object.fromEntries(
                  entries.map(([k, v], i) => (i === index ? [k, e.target.value] : [k, v])),
                ),
              )
            }
          />
          <Button
            variant="ghost"
            size="sm"
            aria-label={t('editor.fields.removeEntry', { label })}
            onClick={() => onChange(Object.fromEntries(entries.filter((_, i) => i !== index)))}
          >
            <X className={iconSizes.sm} />
          </Button>
        </div>
      ))}
      <Button
        variant="ghost"
        size="sm"
        className="self-start"
        onClick={() => onChange({ ...Object.fromEntries(entries), '': '' })}
      >
        <Plus className={iconSizes.sm} />
        {t('editor.fields.addEntry', { label })}
      </Button>
    </fieldset>
  );
}

export interface SchemaFieldListProps {
  fields: readonly FieldDescriptor[];
  path: string;
  value: Record<string, AuthoredValue>;
  onChange: (key: string, value: AuthoredValue) => void;
  suggestions?: Readonly<Record<string, readonly string[]>>;
}

export function SchemaFieldList({
  fields,
  path,
  value,
  onChange,
  suggestions,
}: SchemaFieldListProps) {
  return (
    <div className="grid gap-comfortable md:grid-cols-2">
      {fields.map((field) => (
        <div
          key={field.name}
          className={
            field.kind === 'object' || field.kind === 'objectList' || field.kind === 'scalarList'
              ? 'md:col-span-2'
              : undefined
          }
        >
          <SchemaField
            field={field}
            path={`${path}.${field.name}`}
            value={value[field.name]}
            onChange={(next) => onChange(field.name, next)}
            suggestions={suggestions}
          />
        </div>
      ))}
    </div>
  );
}

export interface SchemaSectionBodyProps {
  section: SectionDescriptor;
  /** The section's own value: an object for a block, an array for a list. */
  value: AuthoredValue;
  onChange: (value: AuthoredValue) => void;
  suggestions?: Readonly<Record<string, readonly string[]>>;
}

/**
 * A whole generated section.
 *
 * A section is not always an object: `routes`, `trunk_ports` and
 * `port_channels` are lists of objects and `properties` is a free-form map, so
 * their own descriptor is the field to render rather than a list of children.
 */
export function SchemaSectionBody({
  section,
  value,
  onChange,
  suggestions,
}: SchemaSectionBodyProps) {
  if (section.kind === 'object') {
    const nested = isRecord(value) ? value : {};
    return (
      <SchemaFieldList
        fields={section.fields}
        path={section.key}
        value={nested}
        onChange={(key, next) => onChange({ ...nested, [key]: next })}
        suggestions={suggestions}
      />
    );
  }

  return (
    <SchemaField
      field={{
        name: section.key,
        title: section.title,
        kind: section.kind,
        fields: section.fields,
      }}
      path={section.key}
      value={value}
      onChange={onChange}
      suggestions={suggestions}
    />
  );
}
