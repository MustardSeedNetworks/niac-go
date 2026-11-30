import { describe, expect, it } from 'vitest';
import { goldenPackets } from '../test/capturePackets';
import { getDefaultRules } from './coloring-rules';
import { evaluate } from './filter/evaluator';
import { parse, validate } from './filter/parser';

describe("Wireshark's default colouring rules", () => {
  it('all parse: a rule that did not would silently colour nothing', () => {
    for (const rule of getDefaultRules()) expect(validate(rule.filter), rule.name).toBeNull();
  });

  it('colour the golden capture the way Wireshark does (first match wins)', () => {
    const rules = getDefaultRules().map((rule) => ({ name: rule.name, ast: parse(rule.filter) }));
    const colour = goldenPackets().map(
      (packet) => rules.find((rule) => evaluate(rule.ast, packet))?.name ?? null,
    );
    expect(colour).toEqual([
      'ARP',
      'ARP',
      'ICMP',
      'ICMP',
      'UDP',
      'UDP',
      'Broadcast',
      'Routing',
      'HTTP',
      'UDP',
      'UDP',
      'Broadcast',
    ]);
  });

  it('name theme tokens, so they follow light and dark', () => {
    for (const rule of getDefaultRules()) {
      expect(rule.background).toMatch(/^var\(--color-packet-[\w-]+-bg\)$/);
      expect(rule.foreground).toMatch(/^var\(--color-packet-[\w-]+-fg\)$/);
    }
  });
});
