export const KEYS = {
  Esc: "\x1b", Tab: "\t", Up: "\x1b[A", Down: "\x1b[B", Right: "\x1b[C", Left: "\x1b[D",
} as const;

// Sticky Ctrl: tap Ctrl, then type c, and Ctrl+C is sent.
export function withCtrl(text: string): string {
  const c = text.toUpperCase().charCodeAt(0);
  return text.length === 1 && c >= 64 && c <= 95 ? String.fromCharCode(c & 31) : text;
}
