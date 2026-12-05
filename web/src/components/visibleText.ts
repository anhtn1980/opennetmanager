// Control, format, line separator and paragraph separator characters, except tab
// and line feed. Format characters include the zero-width ones and the
// bidirectional controls ("Trojan source").
const hidden = /(?![\t\n])[\p{Cc}\p{Cf}\p{Zl}\p{Zp}]/gu;

/**
 * Replaces characters that change how text looks without being seen: C0 controls
 * and DEL become their "control picture" (ESC shows as U+241B), the others
 * U+FFFD. Joiners inside emoji and some scripts are format characters too, so
 * those show as separate parts. Look-alike letters are not detected.
 */
export function visibleText(value: string): string {
  return value.replace(hidden, (character) => {
    const code = character.codePointAt(0) ?? 0;
    if (code < 0x20) return String.fromCodePoint(0x2400 + code);
    return code === 0x7f ? '␡' : '�';
  });
}
