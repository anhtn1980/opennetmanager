// Live hints for a new password. The server is the judge (SEC-002): it also
// checks the common-password list, which the UI does not ship.

export const minLength = 12;
export const maxLength = 256;

export type HintName = 'length' | 'notTooLong' | 'notUsername' | 'matches';

export interface Hint {
  name: HintName;
  met: boolean;
}

export interface PasswordFacts {
  password: string;
  repeat: string;
  username?: string;
}

/** Counted in code points, as the server counts characters. */
function length(text: string): number {
  return [...text].length;
}

export function passwordHints({ password, repeat, username }: PasswordFacts): Hint[] {
  const hints: Hint[] = [
    { name: 'length', met: length(password) >= minLength },
    { name: 'notTooLong', met: length(password) <= maxLength },
  ];
  if (username !== undefined) {
    const same = username !== '' && password.toLowerCase() === username.toLowerCase();
    hints.push({ name: 'notUsername', met: password !== '' && !same });
  }
  hints.push({ name: 'matches', met: password !== '' && password === repeat });
  return hints;
}

/** Only the booleans are kept in React state, never the password. */
export function allMet(hints: readonly Hint[]): boolean {
  return hints.every((hint) => hint.met);
}
