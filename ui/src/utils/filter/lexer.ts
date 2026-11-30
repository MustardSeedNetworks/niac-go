import { ParseError } from './errors';
import type { Token } from './types';

/** Symbolic operators, longest first so `==` is not read as two `=`. */
const SYMBOLS: ReadonlyArray<[string, Token['type'], string]> = [
  ['&&', 'LOGICAL', '&&'],
  ['||', 'LOGICAL', '||'],
  ['==', 'OPERATOR', '=='],
  ['!=', 'OPERATOR', '!='],
  ['>=', 'OPERATOR', '>='],
  ['<=', 'OPERATOR', '<='],
  ['>', 'OPERATOR', '>'],
  ['<', 'OPERATOR', '<'],
  ['~', 'OPERATOR', 'matches'],
  ['!', 'NOT', '!'],
  ['(', 'LPAREN', '('],
  [')', 'RPAREN', ')'],
  ['{', 'LBRACE', '{'],
  ['}', 'RBRACE', '}'],
  [',', 'COMMA', ','],
];

/** Wireshark's word spellings of the same operators. */
const WORDS: Record<string, [Token['type'], string]> = {
  and: ['LOGICAL', '&&'],
  or: ['LOGICAL', '||'],
  not: ['NOT', '!'],
  eq: ['OPERATOR', '=='],
  ne: ['OPERATOR', '!='],
  gt: ['OPERATOR', '>'],
  lt: ['OPERATOR', '<'],
  ge: ['OPERATOR', '>='],
  le: ['OPERATOR', '<='],
  contains: ['OPERATOR', 'contains'],
  matches: ['OPERATOR', 'matches'],
  in: ['OPERATOR', 'in'],
};

/** Field names and unquoted values: dotted names, numbers, MACs, IPv4/IPv6, CIDR. */
const WORD_CHAR = /[A-Za-z0-9_.:/-]/;

/**
 * Tokenize a display filter. A word directly after an operator, or inside a
 * `{…}` set, is a value; anywhere else it is a field or protocol name.
 */
export function tokenize(input: string): Token[] {
  const tokens: Token[] = [];
  let inSet = false;
  let pos = 0;

  while (pos < input.length) {
    const ch = input.charAt(pos);
    if (/\s/.test(ch)) {
      pos++;
      continue;
    }

    const symbol = SYMBOLS.find(([text]) => input.startsWith(text, pos));
    if (symbol) {
      const [text, type, value] = symbol;
      tokens.push({ type, value, position: pos });
      if (type === 'LBRACE') inSet = true;
      if (type === 'RBRACE') inSet = false;
      pos += text.length;
      continue;
    }

    if (ch === '"' || ch === "'") {
      pos = readQuoted(input, pos, tokens);
      continue;
    }

    if (WORD_CHAR.test(ch)) {
      const start = pos;
      while (pos < input.length && WORD_CHAR.test(input.charAt(pos))) pos++;
      const word = input.slice(start, pos);
      const previous = tokens.at(-1);
      const isValue = inSet || previous?.type === 'OPERATOR';
      const keyword = isValue ? undefined : WORDS[word.toLowerCase()];
      if (keyword) {
        tokens.push({ type: keyword[0], value: keyword[1], position: start });
      } else {
        tokens.push({
          type: isValue ? 'LITERAL' : 'FIELD',
          value: word,
          position: start,
        });
      }
      continue;
    }

    throw new ParseError(`"${ch}" was unexpected in this context.`, pos);
  }

  tokens.push({ type: 'EOF', value: '', position: pos });
  return tokens;
}

function readQuoted(input: string, start: number, tokens: Token[]): number {
  const quote = input.charAt(start);
  let pos = start + 1;
  let value = '';
  while (pos < input.length && input.charAt(pos) !== quote) {
    if (input.charAt(pos) === '\\' && pos + 1 < input.length) pos++;
    value += input.charAt(pos);
    pos++;
  }
  if (pos >= input.length) {
    throw new ParseError('The string is missing its closing quote.', start);
  }
  tokens.push({ type: 'LITERAL', value, position: start });
  return pos + 1;
}
