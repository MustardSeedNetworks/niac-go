import { FILTER_FIELDS, PORT_NAMED_PROTOCOLS, PROTOCOLS } from './types';

export interface AutocompleteSuggestion {
  text: string;
  description: string;
}

const MAX_SUGGESTIONS = 12;

const NAMES: AutocompleteSuggestion[] = [
  ...Object.entries(PROTOCOLS).map(([text, description]) => ({ text, description })),
  ...PORT_NAMED_PROTOCOLS.map((text) => ({ text, description: text.toUpperCase() })),
  ...Object.entries(FILTER_FIELDS).map(([text, description]) => ({ text, description })),
];

/**
 * The name being typed at the cursor, if any. Values after an operator are
 * not completed: they are addresses and numbers only the operator knows.
 */
export function currentWord(input: string, cursor: number): { word: string; start: number } | null {
  const before = input.slice(0, cursor);
  const match = /([A-Za-z_][\w.]*)$/.exec(before);
  if (!match?.[1]) return null;
  const start = cursor - match[1].length;
  const preceding = before.slice(0, start).trimEnd();
  if (/(==|!=|>=|<=|>|<|~|\b(eq|ne|gt|lt|ge|le|contains|matches|in))$/.test(preceding)) {
    return null;
  }
  return { word: match[1], start };
}

/** Field and protocol names completing the word at the cursor, as Wireshark's bar offers. */
export function getAutocompleteSuggestions(
  input: string,
  cursor: number,
): AutocompleteSuggestion[] {
  const current = currentWord(input, cursor);
  if (!current) return [];
  const prefix = current.word.toLowerCase();
  return NAMES.filter((s) => s.text.toLowerCase().startsWith(prefix) && s.text !== current.word)
    .sort((a, b) => a.text.length - b.text.length || a.text.localeCompare(b.text))
    .slice(0, MAX_SUGGESTIONS);
}

/** Replace the word at the cursor with a suggestion; returns the new text and cursor. */
export function applySuggestion(
  input: string,
  cursor: number,
  suggestion: string,
): { text: string; cursor: number } {
  const current = currentWord(input, cursor);
  const start = current?.start ?? cursor;
  const text = input.slice(0, start) + suggestion + input.slice(cursor);
  return { text, cursor: start + suggestion.length };
}
