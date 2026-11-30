/**
 * Hex for the colouring-rule editor. The default rules name theme tokens, but
 * `<input type="color">` only takes #rrggbb, so a new rule starts from these
 * literals (Wireshark's TCP colours) and an unreadable token falls back to
 * black in the picker.
 */
export const NEW_RULE_COLORS = { foreground: '#12272e', background: '#e7e6ff' } as const;

export const COLOR_INPUT_FALLBACK = '#000000';
