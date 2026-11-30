import { describe, expect, it } from 'vitest';
import { applySuggestion, getAutocompleteSuggestions } from './autocomplete';

describe('display filter completion', () => {
  it('completes field and protocol names at the cursor', () => {
    const texts = getAutocompleteSuggestions('ip.a', 4).map((s) => s.text);
    expect(texts).toContain('ip.addr');
    expect(getAutocompleteSuggestions('lld', 3).map((s) => s.text)[0]).toBe('lldp');
  });

  it('does not complete a value after an operator', () => {
    expect(getAutocompleteSuggestions('ip.addr == 19', 13)).toEqual([]);
    expect(getAutocompleteSuggestions('snmp.community contains pub', 27)).toEqual([]);
  });

  it('replaces only the word being typed', () => {
    expect(applySuggestion('arp || udp.dst', 14, 'udp.dstport')).toEqual({
      text: 'arp || udp.dstport',
      cursor: 18,
    });
  });
});
