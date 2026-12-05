// C0 and C1 controls other than tab and line feed, and the bidirectional
// embedding, override and isolate characters ("Trojan source").
// eslint-disable-next-line no-control-regex
const hidden = /[\u0000-\u0008\u000b-\u001f\u007f-\u009f‪-‮⁦-⁩]/g;

/**
 * Replaces characters that change how text looks without being seen: C0 controls
 * and DEL become their "control picture" (ESC shows as `␛`), the others `U+FFFD`.
 */
export function visibleText(value: string): string {
  return value.replace(hidden, (character) => {
    const code = character.charCodeAt(0);
    if (code < 0x20) return String.fromCharCode(0x2400 + code);
    return code === 0x7f ? '␡' : '�';
  });
}
