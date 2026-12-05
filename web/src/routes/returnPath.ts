// Browsers read a backslash in an http(s) URL as a slash.
const separator = /[\\/]/;
// `.` and `..`, also percent-encoded: URL parsing removes them, which can leave
// two slashes at the start.
const dotSegment = /^(?:\.|%2e){1,2}$/i;

/**
 * Makes a redirect target that stays on this origin out of the path of a
 * requested URL. A target that starts with two slashes (or backslashes) names
 * another host, and the path of a link to the genuine server can start that way.
 * The result starts with exactly one slash and has no empty or dot segments.
 * `search` is empty or starts with `?`.
 */
export function localPath(pathname: string, search: string): string {
  // URL parsing drops tabs and line breaks anywhere.
  const parts = pathname.replace(/\p{Cc}/gu, '').split(separator);
  const kept = parts.filter((part) => part !== '' && !dotSegment.test(part));
  const trailing = kept.length > 0 && parts.at(-1) === '' ? '/' : '';
  return `/${kept.join('/')}${trailing}${search}`;
}
