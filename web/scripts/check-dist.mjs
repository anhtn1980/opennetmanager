// Fails the build when the UI would load something from another origin or needs
// a weaker Content-Security-Policy (SEC-017, SEC-021).
//
// Usage: node scripts/check-dist.mjs [dist-directory [source-index.html]]
import { existsSync, readdirSync, readFileSync } from 'node:fs';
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

const markup = new Set(['.html', '.htm', '.svg', '.xml']);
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
// "//host.tld/..." directly after a quote, "(" or "=" loads from another origin.
const protocolRelativeUrl = /(?<=["'`(=])\/\/[a-z0-9-]+(?:\.[a-z0-9-]+)+[^\s"'`<>)]*/gi;

const markupRules = [
  [/<script\b(?![^>]*\ssrc\s*=)[^>]*>/i, 'inline <script>'],
  [/<script\b[^>]*>(?!\s*<\/script>)/i, 'inline <script> content'],
  [/<style\b/i, 'inline <style>'],
  [/<[a-z][^>]*\sstyle\s*=/i, 'inline style attribute'],
  [/<[a-z][^>]*\son[a-z]+\s*=/i, 'inline event handler'],
  [/javascript:/i, 'javascript: URL'],
  [/\b(?:src|href)\s*=\s*["']?data:/i, 'data: URL'],
];

const scriptRules = [
  [/(?<![.\w$])eval\s*\(/, 'eval()'],
  [/\b(?:window|globalThis|self)\.eval\b/, 'eval reference'],
  [/\(\s*0\s*,\s*eval\s*\)/, 'indirect eval'],
  [/\bnew\s+Function\s*\(/, 'new Function()'],
  [/(?<![.\w$])Function\s*\(\s*["'`]/, 'Function() from a string'],
];

const styleRules = [[/url\(\s*["']?data:/i, 'data: URL']];

/** Returns the problems found in one file's content. */
export function checkContent(name, content) {
  const ext = extname(name).toLowerCase();
  if (binary.has(ext)) return [];

  const problems = [];
  for (const [url] of content.matchAll(absoluteUrl)) {
    const plain = url.replaceAll('\\/', '/');
    if (namespaces.has(plain)) continue;
    if (scripts.has(ext) && scriptMessagePrefixes.some((p) => plain.startsWith(p))) continue;
    problems.push(`${name}: absolute URL ${plain}`);
  }
  for (const [url] of content.matchAll(protocolRelativeUrl)) {
    problems.push(`${name}: protocol-relative URL ${url}`);
  }

  let rules = [];
  if (markup.has(ext)) rules = markupRules;
  else if (scripts.has(ext)) rules = scriptRules;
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

if (process.argv[1] !== undefined && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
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
