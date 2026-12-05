// Fails the build when the UI would load something from another origin or needs
// a weaker Content-Security-Policy (SEC-017, SEC-021).
//
// Usage: node scripts/check-dist.mjs [dist-directory [source-index.html]]
import { existsSync, readdirSync, readFileSync, realpathSync } from 'node:fs';
import { extname, join, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';

// XML namespace names: identifiers that browsers never fetch.
const namespaces = new Set([
  'http://www.w3.org/1998/Math/MathML',
  'http://www.w3.org/1999/xhtml',
  'http://www.w3.org/1999/xlink',
  'http://www.w3.org/2000/svg',
  'http://www.w3.org/2000/xmlns/',
  'http://www.w3.org/XML/1998/namespace',
]);

// Text that bundled libraries put into error messages, allowed in scripts only.
const scriptMessagePrefixes = ['https://react.dev/errors/'];

// Two strings of React Router, allowed in scripts only and only in the shape the
// library has them; neither is fetched. Approved by the owner for CARD-M1-42. A
// router that words them differently fails the build, to be looked at again.
const quote = /["'`]/;
const routerBase = 'http://localhost';
const routerDocs = 'https://reactrouter.com/en/main/routers/picking-a-router.';
const routerMessage = ' must be used within a data router.  See ';

/** Whether the URL found at `at` in a script is one of those two strings. */
function routerString(text, url, at) {
  const before = text[at - 1] ?? '';
  const after = text[at + url.length] ?? '';
  // The whole string literal, nothing before or after it inside the quotes.
  if (url === routerBase) return quote.test(before) && after === before;
  // Only as the end of React Router's error message.
  if (url === routerDocs) return quote.test(after) && text.slice(0, at).endsWith(routerMessage);
  return false;
}

const markup = new Set(['.html', '.htm', '.xhtml', '.xht', '.svg', '.xml']);
const scripts = new Set(['.js', '.mjs', '.cjs']);
const styles = new Set(['.css']);
const binary = new Set([
  '.png',
  '.jpg',
  '.jpeg',
  '.gif',
  '.webp',
  '.avif',
  '.ico',
  '.woff',
  '.woff2',
  '.ttf',
  '.otf',
]);

const absoluteUrl = /\b(?:https?|wss?):(?:\\?\/){2}[^\s"'`<>)\\]*/gi;
// "//host/..." after a quote, "(", "=" or "," (srcset lists), with optional
// white space, loads from another origin.
const protocolRelativeUrl =
  /(?<=["'`(=,]\s*)\/\/(?:localhost\b|\[[0-9a-f:.]+\]|[a-z0-9-]+(?:\.[a-z0-9-]+)+)[^\s"'`<>),]*/gi;

// Character references that can spell out a URL or its scheme.
const namedReferences = {
  amp: '&',
  apos: "'",
  bsol: '\\',
  colon: ':',
  comma: ',',
  lpar: '(',
  NewLine: '\n',
  period: '.',
  quot: '"',
  sol: '/',
  Tab: '\t',
};

function decodeReferences(text) {
  return text.replace(/&(?:#x([0-9a-f]+);?|#([0-9]+);?|([a-z]+);)/gi, (whole, hex, dec, name) => {
    if (name !== undefined) {
      return Object.hasOwn(namedReferences, name) ? namedReferences[name] : whole;
    }
    const code = Number.parseInt(hex ?? dec, hex === undefined ? 10 : 16);
    return code <= 0x10ffff ? String.fromCodePoint(code) : whole;
  });
}

/**
 * Lists the elements of a document with their attributes. It reads quoted values
 * the way a browser does, so a ">" or a "/" inside a tag hides nothing.
 */
function parseElements(content) {
  const elements = [];
  const opening = /<!--|<([a-z][^\s/>]*)/gi;
  const separator = /[\s/]*/y;
  const attribute = /([^\s/>][^\s/>=]*)(?:\s*=\s*("[^"]*"?|'[^']*'?|[^\s>]+))?/y;
  let match;
  while ((match = opening.exec(content)) !== null) {
    if (match[1] === undefined) {
      const end = content.indexOf('-->', match.index + 2);
      opening.lastIndex = end < 0 ? content.length : end + 3;
      continue;
    }
    const element = { tag: match[1].toLowerCase(), attributes: new Map(), text: '' };
    let at = opening.lastIndex;
    for (;;) {
      separator.lastIndex = at;
      separator.exec(content);
      at = separator.lastIndex;
      attribute.lastIndex = at;
      const found = attribute.exec(content);
      if (found === null) break;
      at = attribute.lastIndex;
      const name = found[1].toLowerCase();
      const value = (found[2] ?? '').replace(/^(["'])([\s\S]*?)\1?$/, '$2');
      if (!element.attributes.has(name)) element.attributes.set(name, decodeReferences(value));
    }
    if (content[at] === '>') at += 1;
    if (element.tag === 'script' || element.tag === 'style') {
      const closing = new RegExp(`</${element.tag}`, 'gi');
      closing.lastIndex = at;
      const end = closing.exec(content)?.index ?? content.length;
      element.text = content.slice(at, end);
      at = end;
    }
    opening.lastIndex = at;
    elements.push(element);
  }
  return elements;
}

const urlAttributes = new Set([
  'action',
  'data',
  'formaction',
  'href',
  'poster',
  'src',
  'xlink:href',
]);

function markupProblems(content) {
  const found = new Set();
  for (const { tag, attributes, text } of parseElements(content)) {
    if (tag === 'script') {
      // SVG scripts load through href instead of src.
      if (!['src', 'href', 'xlink:href'].some((name) => attributes.has(name))) {
        found.add('inline <script>');
      }
      if (text.trim() !== '') found.add('inline <script> content');
    }
    if (tag === 'style') found.add('inline <style>');
    for (const [name, value] of attributes) {
      // Browsers drop tabs and line breaks anywhere in a URL.
      const url = value.replace(/[\t\n\r]/g, '').trim();
      if (name === 'style') found.add('inline style attribute');
      if (/^on[a-z]+$/.test(name)) found.add('inline event handler');
      if (/^javascript:/i.test(url)) found.add('javascript: URL');
      if (urlAttributes.has(name) && /^data:/i.test(url)) found.add('data: URL');
      if (name === 'srcset' && /(?:^|,)\s*data:/i.test(url)) found.add('data: URL');
    }
  }
  return [...found];
}

const scriptRules = [
  [/(?<![.\w$])eval\s*(?:\?\.\s*)?\(/, 'eval()'],
  [/\b(?:window|globalThis|self)(?:\.eval\b|\[\s*["'`]eval["'`]\s*\])/, 'eval reference'],
  [/\(\s*0\s*,\s*eval\s*\)/, 'indirect eval'],
  [/\bnew\s+(?:(?:window|globalThis|self)\.)?Function\s*\(/, 'new Function()'],
  [/(?<![.\w$])Function\s*\(\s*["'`]/, 'Function() from a string'],
];

const styleRules = [
  [/url\(\s*["']?\s*data:/i, 'data: URL'],
  [/@import\s*["']\s*data:/i, 'data: URL'],
];

/** Returns the problems found in one file's content. */
export function checkContent(name, content) {
  const ext = extname(name).toLowerCase();
  if (binary.has(ext)) return [];

  // In markup, URLs are searched in what the browser reads after decoding.
  const text = markup.has(ext) ? decodeReferences(content) : content;
  const problems = [];
  for (const { 0: url, index } of text.matchAll(absoluteUrl)) {
    const plain = url.replaceAll('\\/', '/');
    if (namespaces.has(plain)) continue;
    if (scripts.has(ext) && scriptMessagePrefixes.some((p) => plain.startsWith(p))) continue;
    if (scripts.has(ext) && routerString(text, url, index)) continue;
    problems.push(`${name}: absolute URL ${plain}`);
  }
  for (const [url] of text.matchAll(protocolRelativeUrl)) {
    problems.push(`${name}: protocol-relative URL ${url}`);
  }

  if (markup.has(ext)) {
    problems.push(...markupProblems(content).map((label) => `${name}: ${label}`));
  }
  let rules = [];
  if (scripts.has(ext)) rules = scriptRules;
  else if (styles.has(ext)) rules = styleRules;
  for (const [pattern, label] of rules) {
    if (pattern.test(content)) problems.push(`${name}: ${label}`);
  }
  return problems;
}

/** Checks the built directory and the HTML entry point it was built from. */
export function checkBuild(distDir, sourceHtml) {
  if (!existsSync(join(distDir, 'index.html'))) {
    return [`${distDir}: no index.html; run the build first`];
  }
  const problems = [];
  for (const entry of readdirSync(distDir, { recursive: true, withFileTypes: true })) {
    if (!entry.isFile()) continue;
    const path = join(entry.parentPath, entry.name);
    problems.push(...checkContent(path, readFileSync(path, 'utf8')));
  }
  if (sourceHtml !== undefined) {
    problems.push(...checkContent(sourceHtml, readFileSync(sourceHtml, 'utf8')));
  }
  return problems;
}

// Both sides are resolved to real paths: comparing them as typed would skip the
// check, and exit 0, when the script is reached through a link or junction.
function invokedDirectly() {
  if (process.argv[1] === undefined) return false;
  try {
    return (
      realpathSync.native(resolve(process.argv[1])) ===
      realpathSync.native(fileURLToPath(import.meta.url))
    );
  } catch {
    return false; // argv[1] is not a file, so this module was imported.
  }
}

if (invokedDirectly()) {
  const dist = process.argv[2] ?? fileURLToPath(new URL('../dist', import.meta.url));
  const source =
    process.argv[2] === undefined
      ? fileURLToPath(new URL('../index.html', import.meta.url))
      : process.argv[3];
  const problems = checkBuild(dist, source);
  if (problems.length > 0) {
    console.error(`check-dist: ${problems.length} problem(s)`);
    for (const p of problems) console.error(`  ${p}`);
    process.exit(1);
  }
  console.log('check-dist: no foreign origins, inline scripts or eval in the build');
}
