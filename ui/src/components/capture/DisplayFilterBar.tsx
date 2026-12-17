import { cx } from '@mustardseednetworks/ui-shared/cx';
import { Tooltip } from '@mustardseednetworks/ui-shared/Tooltip';
import { ArrowRight, Filter, X } from 'lucide-react';
import { type RefObject, useId, useMemo, useState } from 'react';
import { useTranslation } from 'react-i18next';
import { iconSizes } from '../../constants/sizes';
import { parseFilter } from '../../hooks/useDisplayFilter';
import { applySuggestion, getAutocompleteSuggestions } from '../../utils/filter/autocomplete';
import { isMacPlatform, shortcutLabels } from './shortcuts';

interface DisplayFilterBarProps {
  draft: string;
  applied: string;
  onDraftChange: (value: string) => void;
  onApply: (value: string) => void;
  inputRef: RefObject<HTMLInputElement | null>;
}

/**
 * Wireshark's display filter toolbar: the field turns green while the text is
 * a valid filter and red while it is not, and nothing changes the packet list
 * until the filter is applied with Enter or the arrow. An invalid filter is
 * never applied; the reason shows under the field.
 */
export function DisplayFilterBar({
  draft,
  applied,
  onDraftChange,
  onApply,
  inputRef,
}: DisplayFilterBarProps) {
  const { t } = useTranslation('pages');
  const errorId = useId();
  const listId = useId();
  const state = useMemo(() => parseFilter(draft), [draft]);
  const [cursor, setCursor] = useState(0);
  const [showSuggestions, setShowSuggestions] = useState(false);
  const [highlighted, setHighlighted] = useState(-1);
  const suggestions = useMemo(
    () => (showSuggestions ? getAutocompleteSuggestions(draft, cursor) : []),
    [draft, cursor, showSuggestions],
  );
  const pending = draft.trim() !== applied.trim();

  const apply = () => {
    if (state.status === 'invalid') return;
    setShowSuggestions(false);
    onApply(draft.trim());
  };

  const accept = (text: string) => {
    const next = applySuggestion(draft, cursor, text);
    onDraftChange(next.text);
    setCursor(next.cursor);
    setHighlighted(-1);
    requestAnimationFrame(() => inputRef.current?.setSelectionRange(next.cursor, next.cursor));
  };

  const onKeyDown = (event: React.KeyboardEvent<HTMLInputElement>) => {
    if (suggestions.length > 0 && (event.key === 'ArrowDown' || event.key === 'ArrowUp')) {
      event.preventDefault();
      const step = event.key === 'ArrowDown' ? 1 : -1;
      setHighlighted((index) => (index + step + suggestions.length) % suggestions.length);
      return;
    }
    const chosen = suggestions[highlighted];
    if (chosen && (event.key === 'Enter' || event.key === 'Tab')) {
      event.preventDefault();
      accept(chosen.text);
      return;
    }
    if (event.key === 'Enter') {
      event.preventDefault();
      apply();
    } else if (event.key === 'Escape') {
      setShowSuggestions(false);
    }
  };

  return (
    <div className="relative" data-testid="display-filter-bar">
      <div className="flex items-stretch gap-1">
        <label htmlFor={`${listId}-input`} className="sr-only">
          {t('capture.filter.label')}
        </label>
        <div
          className={cx(
            'flex min-w-0 flex-1 items-center gap-1.5 rounded border px-2',
            state.status === 'valid' && 'border-status-success bg-status-success/15',
            state.status === 'invalid' && 'border-status-error bg-status-error/15',
            state.status === 'empty' && 'border-surface-border bg-surface-raised',
          )}
          data-filter-state={state.status}
        >
          <Filter
            className={cx(iconSizes.sm, 'flex-shrink-0 text-text-muted')}
            aria-hidden="true"
          />
          <input
            id={`${listId}-input`}
            ref={inputRef}
            value={draft}
            spellCheck={false}
            autoComplete="off"
            role="combobox"
            aria-expanded={suggestions.length > 0}
            aria-controls={listId}
            aria-autocomplete="list"
            aria-activedescendant={highlighted >= 0 ? `${listId}-${highlighted}` : undefined}
            aria-invalid={state.status === 'invalid' || undefined}
            aria-describedby={state.status === 'invalid' ? errorId : undefined}
            placeholder={t('capture.filter.placeholder', {
              keys: shortcutLabels(isMacPlatform()).filter,
            })}
            onChange={(event) => {
              onDraftChange(event.target.value);
              setCursor(event.target.selectionStart ?? event.target.value.length);
              setShowSuggestions(true);
              setHighlighted(-1);
            }}
            onSelect={(event) => setCursor(event.currentTarget.selectionStart ?? 0)}
            onKeyDown={onKeyDown}
            onBlur={() => setShowSuggestions(false)}
            className="min-w-0 flex-1 bg-transparent py-1 font-mono text-xs text-text-primary placeholder:text-text-muted focus:outline-none"
            data-testid="display-filter-input"
          />
          {draft && (
            <button
              type="button"
              onClick={() => {
                onDraftChange('');
                onApply('');
                inputRef.current?.focus();
              }}
              className="rounded p-0.5 text-text-muted hover:bg-surface-hover hover:text-text-primary"
              aria-label={t('capture.filter.clear')}
            >
              <X className={iconSizes.sm} />
            </button>
          )}
        </div>
        <Tooltip text={t('capture.filter.apply')}>
          <button
            type="button"
            onClick={apply}
            disabled={state.status === 'invalid'}
            className={cx(
              'flex items-center rounded border px-2 disabled:cursor-not-allowed disabled:text-text-disabled',
              pending && state.status !== 'invalid'
                ? 'border-brand-primary bg-brand-primary text-on-brand'
                : 'border-surface-border bg-surface-raised text-text-secondary hover:bg-surface-hover',
            )}
            aria-label={t('capture.filter.apply')}
            data-testid="display-filter-apply"
          >
            <ArrowRight className={iconSizes.md} />
          </button>
        </Tooltip>
      </div>
      {state.status === 'invalid' && (
        <p
          id={errorId}
          className="mt-1 font-mono text-xs text-status-error-strong"
          data-testid="display-filter-error"
        >
          {state.message}
        </p>
      )}
      {suggestions.length > 0 && (
        <div
          id={listId}
          role="listbox"
          aria-label={t('capture.filter.suggestions')}
          className="absolute left-0 top-full z-30 mt-1 max-h-64 w-full max-w-md overflow-y-auto rounded border border-surface-border bg-surface-raised py-1 text-xs shadow-lg"
        >
          {suggestions.map((suggestion, index) => (
            <div
              key={suggestion.text}
              tabIndex={-1}
              id={`${listId}-${index}`}
              role="option"
              aria-selected={index === highlighted}
              onMouseDown={(event) => {
                event.preventDefault();
                accept(suggestion.text);
              }}
              className={cx(
                'flex cursor-pointer justify-between gap-3 px-2 py-0.5',
                index === highlighted ? 'bg-brand-primary text-on-brand' : 'hover:bg-surface-hover',
              )}
            >
              <span className="font-mono">{suggestion.text}</span>
              <span className={index === highlighted ? undefined : 'text-text-muted'}>
                {suggestion.description}
              </span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
