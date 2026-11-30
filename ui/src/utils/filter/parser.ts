import { ParseError } from './errors';
import { tokenize } from './lexer';
import type { ASTNode, ComparisonOperator, SetMember, Token } from './types';
import { isKnownName } from './types';

/**
 * Parse a Wireshark display filter into an AST.
 *
 *   expr       = and_expr ( '||' and_expr )*
 *   and_expr   = not_expr ( '&&' not_expr )*
 *   not_expr   = '!' not_expr | primary
 *   primary    = '(' expr ')' | name [ operator value | 'in' set ]
 *   set        = '{' member ( [','] member )* '}'
 *
 * Unknown names are an error, as in Wireshark: a typo must say so rather than
 * quietly match nothing.
 */
export function parse(input: string): ASTNode {
  const parser = new Parser(tokenize(input));
  const ast = parser.parseOr();
  parser.expectEnd();
  return ast;
}

/** The error message for an invalid filter, or null when it is valid or empty. */
export function validate(input: string): string | null {
  if (!input.trim()) return null;
  try {
    parse(input);
    return null;
  } catch (err) {
    if (err instanceof ParseError) return err.message;
    throw err;
  }
}

class Parser {
  private pos = 0;
  private readonly tokens: Token[];

  constructor(tokens: Token[]) {
    this.tokens = tokens;
  }

  parseOr(): ASTNode {
    let left = this.parseAnd();
    while (this.peek().type === 'LOGICAL' && this.peek().value === '||') {
      this.advance();
      left = { type: 'Logical', operator: '||', left, right: this.parseAnd() };
    }
    return left;
  }

  private parseAnd(): ASTNode {
    let left = this.parseNot();
    while (this.peek().type === 'LOGICAL' && this.peek().value === '&&') {
      this.advance();
      left = { type: 'Logical', operator: '&&', left, right: this.parseNot() };
    }
    return left;
  }

  private parseNot(): ASTNode {
    if (this.peek().type === 'NOT') {
      this.advance();
      return { type: 'Not', operand: this.parseNot() };
    }
    return this.parsePrimary();
  }

  private parsePrimary(): ASTNode {
    const token = this.advance();
    if (token.type === 'LPAREN') {
      const inner = this.parseOr();
      if (this.peek().type !== 'RPAREN') {
        throw new ParseError('Missing closing parenthesis.', token.position);
      }
      this.advance();
      return inner;
    }
    if (token.type !== 'FIELD') {
      throw new ParseError(unexpected(token), token.position);
    }
    const field = token.value;
    if (!isKnownName(field)) {
      throw new ParseError(`"${field}" is neither a field nor a protocol name.`, token.position);
    }
    if (this.peek().type !== 'OPERATOR') {
      return { type: 'FieldExists', field };
    }
    const operator = this.advance();
    if (operator.value === 'in') {
      return { type: 'Membership', field, members: this.parseSet(operator) };
    }
    const value = this.advance();
    if (value.type !== 'LITERAL') {
      throw new ParseError(`Missing value after "${operator.value}".`, operator.position);
    }
    if (operator.value === 'matches') {
      checkRegex(value);
    }
    return {
      type: 'Comparison',
      field,
      operator: operator.value as ComparisonOperator,
      value: value.value,
    };
  }

  private parseSet(operator: Token): SetMember[] {
    if (this.advance().type !== 'LBRACE') {
      throw new ParseError(
        '"in" needs a set of values in braces, e.g. {80 443}.',
        operator.position,
      );
    }
    const members: SetMember[] = [];
    while (this.peek().type === 'LITERAL' || this.peek().type === 'COMMA') {
      const token = this.advance();
      if (token.type === 'COMMA') continue;
      members.push(setMember(token));
    }
    if (this.advance().type !== 'RBRACE') {
      throw new ParseError('The set is missing its closing brace.', operator.position);
    }
    if (members.length === 0) {
      throw new ParseError('The set is empty.', operator.position);
    }
    return members;
  }

  private peek(): Token {
    return this.tokens[this.pos] ?? { type: 'EOF', value: '', position: -1 };
  }

  private advance(): Token {
    const token = this.peek();
    this.pos++;
    return token;
  }

  expectEnd(): void {
    const token = this.peek();
    if (token.type !== 'EOF') throw new ParseError(unexpected(token), token.position);
  }
}

function unexpected(token: Token): string {
  return token.type === 'EOF'
    ? 'The filter ends too soon.'
    : `"${token.value}" was unexpected in this context.`;
}

function setMember(token: Token): SetMember {
  const range = /^(-?\d+)\.\.(-?\d+)$/.exec(token.value);
  if (range) {
    return { low: Number(range[1]), high: Number(range[2]) };
  }
  return { value: token.value };
}

function checkRegex(token: Token): void {
  try {
    new RegExp(token.value);
  } catch {
    throw new ParseError(`"${token.value}" is not a valid regular expression.`, token.position);
  }
}
