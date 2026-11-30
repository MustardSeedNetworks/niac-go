import type { CapturePacket } from '../../api/packet-types';
import { fieldIndex } from '../dissection';
import type { ASTNode, ComparisonOperator, SetMember } from './types';
import { FIELD_ALIASES, PROTOCOLS } from './types';

// Packets are immutable once captured, so each one's index is built once no
// matter how many filters and colouring rules read it.
const indexes = new WeakMap<CapturePacket, Map<string, string[]>>();

/** The packet's field index, built once per packet. */
export function packetFields(packet: CapturePacket): Map<string, string[]> {
  let index = indexes.get(packet);
  if (!index) {
    index = fieldIndex(packet);
    indexes.set(packet, index);
  }
  return index;
}

/** Whether a packet matches a parsed display filter. */
export function evaluate(node: ASTNode, packet: CapturePacket): boolean {
  return evaluateIn(node, packetFields(packet));
}

function evaluateIn(node: ASTNode, index: Map<string, string[]>): boolean {
  switch (node.type) {
    case 'Logical':
      return node.operator === '&&'
        ? evaluateIn(node.left, index) && evaluateIn(node.right, index)
        : evaluateIn(node.left, index) || evaluateIn(node.right, index);
    case 'Not':
      return !evaluateIn(node.operand, index);
    case 'FieldExists':
      return valuesOf(node.field, index) !== null;
    case 'Comparison': {
      const values = valuesOf(node.field, index);
      if (!values) return false;
      // Wireshark: `a != b` is "no value of a equals b", not "some value
      // differs" — so `ip.addr != x` excludes every packet that mentions x.
      if (node.operator === '!=') return !values.some((v) => compare(v, '==', node.value));
      return values.some((v) => compare(v, node.operator, node.value));
    }
    case 'Membership': {
      const values = valuesOf(node.field, index);
      return values?.some((v) => node.members.some((m) => inMember(v, m))) ?? false;
    }
  }
}

/** All values of a field, or null when the packet does not carry it. */
function valuesOf(field: string, index: Map<string, string[]>): string[] | null {
  const aliased = FIELD_ALIASES[field];
  if (aliased) {
    const values = aliased.flatMap((target) => index.get(target) ?? []);
    return values.length > 0 ? values : null;
  }
  const values = index.get(field);
  if (values) return values;
  if (!(field in PROTOCOLS) && index.has(`_proto.${field}`)) return [''];
  return null;
}

function compare(actual: string, operator: ComparisonOperator, expected: string): boolean {
  switch (operator) {
    case '==':
    case '!=':
      return equal(actual, expected);
    case 'contains':
      return actual.includes(expected);
    case 'matches':
      // Wireshark's `matches` is case-insensitive by default.
      return new RegExp(expected, 'i').test(actual);
    default: {
      const a = toNumber(actual);
      const b = toNumber(expected);
      if (a === null || b === null) return false;
      if (operator === '>') return a > b;
      if (operator === '<') return a < b;
      if (operator === '>=') return a >= b;
      return a <= b;
    }
  }
}

function inMember(value: string, member: SetMember): boolean {
  if ('value' in member) return equal(value, member.value);
  const n = toNumber(value);
  return n !== null && n >= member.low && n <= member.high;
}

function equal(actual: string, expected: string): boolean {
  const a = toNumber(actual);
  const b = toNumber(expected);
  if (a !== null && b !== null) return a === b;
  if (expected.includes('/')) return inCidr(actual, expected);
  const macA = normaliseMac(actual);
  const macB = normaliseMac(expected);
  if (macA && macB) return macA === macB;
  if (expected === 'True' || expected === 'TRUE' || expected === 'true') return actual === '1';
  if (expected === 'False' || expected === 'FALSE' || expected === 'false') return actual === '0';
  return actual === expected;
}

/** Decimal or 0x-hex integers; anything else (addresses, names) is not a number. */
function toNumber(text: string): number | null {
  if (!/^(-?\d+(\.\d+)?|0x[0-9a-fA-F]+)$/.test(text)) return null;
  return Number(text);
}

function normaliseMac(text: string): string | null {
  const parts = text.split(/[:-]/);
  if (parts.length !== 6 || !parts.every((p) => /^[0-9a-fA-F]{2}$/.test(p))) return null;
  return parts.join(':').toLowerCase();
}

function ipv4ToInt(text: string): number | null {
  const parts = text.split('.');
  if (parts.length !== 4) return null;
  let n = 0;
  for (const part of parts) {
    if (!/^\d{1,3}$/.test(part) || Number(part) > 255) return null;
    n = n * 256 + Number(part);
  }
  return n;
}

function inCidr(address: string, cidr: string): boolean {
  const [network = '', bitsText = ''] = cidr.split('/');
  const addr = ipv4ToInt(address);
  const net = ipv4ToInt(network);
  const bits = Number(bitsText);
  if (addr === null || net === null || !Number.isInteger(bits) || bits < 0 || bits > 32) {
    return false;
  }
  const block = 2 ** (32 - bits);
  return Math.floor(addr / block) === Math.floor(net / block);
}
