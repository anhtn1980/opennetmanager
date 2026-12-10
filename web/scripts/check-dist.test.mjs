import { spawnSync } from 'node:child_process';
import { mkdirSync, mkdtempSync, rmSync, symlinkSync, unlinkSync, writeFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterEach, describe, expect, it } from 'vitest';
import { checkBuild, checkContent } from './check-dist.mjs';

const script = fileURLToPath(new URL('./check-dist.mjs', import.meta.url));
const goodHtml =
  '<!doctype html><html><head><script type="module" crossorigin src="/assets/a.js"></script>' +
  '<link rel="stylesheet" href="/assets/a.css"></head><body><div id="root"></div></body></html>';

const created = [];
afterEach(() => {
  for (const dir of created.splice(0)) rmSync(dir, { recursive: true, force: true });
});

function dist(files) {
  const dir = mkdtempSync(join(tmpdir(), 'onm-dist-'));
  created.push(dir);
  mkdirSync(join(dir, 'assets'));
  for (const [name, content] of Object.entries(files)) writeFileSync(join(dir, name), content);
  return dir;
}

describe('checkContent', () => {
  it.each([
    ['index.html', '<script src="https://cdn.example.net/x.js"></script>', /absolute URL/],
    ['index.html', '<link rel="stylesheet" href="//fonts.example.net/css">', /protocol-relative/],
    ['assets/a.css', '@import url("http://example.net/f.css");', /absolute URL/],
    ['assets/a.css', 'a{background:url(//img.example.net/x.png)}', /protocol-relative/],
    ['assets/a.css', 'a{background:url(data:image/png;base64,AA==)}', /data: URL/],
    ['assets/a.js', 'fetch("https://api.example.net/v1")', /absolute URL/],
    ['assets/a.js', 'new WebSocket("wss://example.net/ws")', /absolute URL/],
    ['assets/a.js', 'const u="https:\\/\\/example.net"', /absolute URL/],
    ['assets/a.js', 'import("//cdn.example.net/m.js")', /protocol-relative/],
    ['index.html', '<script>run()</script>', /inline <script>/],
    ['index.html', '<script src="/a.js">run()</script>', /inline <script> content/],
    ['index.html', '<style>body{}</style>', /inline <style>/],
    ['index.html', '<div style="color:red"></div>', /inline style/],
    ['index.html', '<body onload="run()">', /event handler/],
    ['index.html', '<a href="javascript:run()">x</a>', /javascript: URL/],
    ['index.html', '<link rel="icon" href="data:,">', /data: URL/],
    ['assets/icon.svg', '<svg xmlns="http://www.w3.org/2000/svg"><script>x()</script></svg>', /inline <script>/],
    ['assets/a.js', 'eval(code)', /eval\(\)/],
    ['assets/a.js', 'window.eval(code)', /eval reference/],
    ['assets/a.js', '(0,eval)(code)', /indirect eval/],
    ['assets/a.js', 'new Function("return 1")', /new Function/],
    ['assets/a.js', 'Function("return this")()', /Function\(\) from a string/],
    ['assets/data.json', '{"u":"https://example.net/"}', /absolute URL/],
    ['assets/a.js', 'x="https://react.dev.example.net/errors/"', /absolute URL/],
    ['index.html', '<a href="https://react.dev/errors/1">x</a>', /absolute URL/],
    ['index.html', '<script src="https&colon;&sol;&sol;cdn.example.net/x.js"></script>', /absolute URL/],
    ['index.html', '<img src="&#104;ttps://cdn.example.net/x.png">', /absolute URL/],
    ['index.html', '<img src="&#x2F;&#x2F;cdn.example.net/x.png">', /protocol-relative/],
    ['index.html', '<a href="java&#115;cript:run()">x</a>', /javascript: URL/],
    ['index.html', '<a href=" java\nscript:run()">x</a>', /javascript: URL/],
    ['index.html', '<img src=" //cdn.example.net/x.png">', /protocol-relative/],
    ['index.html', '<img srcset="/a.png 1x, //cdn.example.net/b.png 2x">', /protocol-relative/],
    ['assets/a.css', 'a{background:url( //img.example.net/x.png)}', /protocol-relative/],
    ['index.html', '<img src="//localhost:8080/x">', /protocol-relative/],
    ['index.html', '<img src="//[2001:db8::1]/x">', /protocol-relative/],
    ['index.html', '<svg/onload=run()>', /event handler/],
    ['index.html', '<img src="/x"onerror=run()>', /event handler/],
    ['index.html', '<img alt="a>b" onerror=run()>', /event handler/],
    ['index.html', '<img alt="a>b" style="color:red">', /inline style/],
    ['index.html', '<script a=" src=1 "></script>', /inline <script>/],
    ['index.html', '<!-- <x a=" --><script>run()</script>', /inline <script>/],
    ['index.html', '<img src=" data:image/png;base64,AA==">', /data: URL/],
    ['index.html', '<img srcset="/a.png 1x, data:image/png;base64,AA== 2x">', /data: URL/],
    ['assets/a.css', '@import "data:text/css,a{}";', /data: URL/],
    ['page.xhtml', '<script>run()</script>', /inline <script>/],
    ['assets/a.js', 'eval?.(x)', /eval\(\)/],
    ['assets/a.js', 'window["eval"](x)', /eval reference/],
    ['assets/a.js', 'new window.Function("return 1")', /new Function/],
  ])('rejects %s containing %s', (name, content, expected) => {
    expect(checkContent(name, content).join('\n')).toMatch(expected);
  });

  it.each([
    ['index.html', goodHtml],
    ['assets/icon.svg', '<svg xmlns="http://www.w3.org/2000/svg"></svg>'],
    ['assets/a.js', 'const ns="http://www.w3.org/1999/xlink",m="https://react.dev/errors/"+c'],
    ['assets/a.js', 'obj.eval(x);isFunction("x");const re="//";'],
    ['assets/a.css', 'a{background:url(/assets/x.png)}'],
    ['index.html', '<p title="a > b, onclick=x">&lt;script&gt; &amp; &#169;</p>'],
    ['index.html', '<!-- build marker --><script type="module" src="/a.js"> </script>'],
    ['assets/font.woff2', 'https://example.net/ inside a binary font'],
  ])('accepts %s containing %s', (name, content) => {
    expect(checkContent(name, content)).toEqual([]);
  });
});

describe('the two React Router strings', () => {
  const docs = 'https://reactrouter.com/en/main/routers/picking-a-router.';
  const message = ` must be used within a data router.  See ${docs}`;
  // Built from its code, so that the escapes below reach the checker as written.
  const backslash = String.fromCharCode(92);

  it.each([
    ['assets/a.js', 'let s="http://localhost";new URL(c,s)'],
    ['assets/a.js', "var u=new URL('http://localhost')"],
    ['assets/a.mjs', 'var u=new URL(`http://localhost`)'],
    ['assets/a.js', `function f(i){return\`\${i}${message}\`}`],
    ['assets/a.js', `x="useX${message}"`],
  ])('are accepted: %s containing %s', (name, content) => {
    expect(checkContent(name, content)).toEqual([]);
  });

  it.each([
    // Escapes in a script that make the browser read another host.
    `"http://localhost${backslash}u0040evil.example/x"`,
    `"http://localhost${backslash}x40evil.example/x"`,
    `"http://localhost${backslash}u002eevil.example/x"`,
    // The documentation address used as an address.
    `new Image().src="${docs}"`,
    // Anything more than the bare base.
    '"http://localhost:3000"',
    '"http://localhost/x"',
    '"http://localhost@evil.example"',
    '"http://localhost?x=1"',
    '"http://localhost#x"',
    '"http://localhost.evil.example"',
    '"x http://localhost"',
    '"http://localhost x"',
    '"http://localhost\'',
    'u=http://localhost;',
    `"http:${backslash}/${backslash}/localhost"`,
    // The message with its address extended, cut off or reworded.
    `\`x${message}evil\``,
    `\`x${message}?q\``,
    `\`x${message} more\``,
    `\`x${message}${backslash}u0040evil.example\``,
    `\`x must be used within a data router. See ${docs}\``,
    `\`See ${docs}\``,
    `x=1// y${message}`,
  ])('rejects a script containing %s', (content) => {
    expect(checkContent('assets/a.js', content).join('\n')).toMatch(/absolute URL/);
  });

  it.each([
    ['index.html', '<a href="http://localhost">x</a>'],
    ['index.html', `<p title="x${message}">x</p>`],
    ['assets/icon.svg', '<svg xmlns="http://www.w3.org/2000/svg"><a href="http://localhost"/></svg>'],
    ['assets/a.css', 'a{background:url("http://localhost")}'],
    ['assets/a.css', `a::after{content:"x${message}"}`],
    ['assets/data.json', '{"u":"http://localhost"}'],
  ])('rejects them outside scripts: %s containing %s', (name, content) => {
    expect(checkContent(name, content).join('\n')).toMatch(/absolute URL/);
  });
});

describe('checkBuild', () => {
  it('walks sub-directories', () => {
    const dir = dist({ 'index.html': goodHtml, 'assets/a.js': 'eval(x)' });
    expect(checkBuild(dir)).toHaveLength(1);
  });

  it('checks the source index.html too', () => {
    const dir = dist({ 'index.html': goodHtml });
    const source = join(dir, '..', `${dir.split(/[\\/]/).pop()}.source.html`);
    created.push(source);
    writeFileSync(source, '<script>inline()</script>');
    expect(checkBuild(dir, source).join('\n')).toMatch(/inline <script>/);
  });

  it('fails when there is no build', () => {
    expect(checkBuild(dist({})).join('\n')).toMatch(/run the build first/);
  });

  it('exits non-zero from the command line on a bad build and zero on a good one', () => {
    const bad = dist({ 'index.html': '<script>run()</script>' });
    const failed = spawnSync(process.execPath, [script, bad], { encoding: 'utf8' });
    expect(failed.status).toBe(1);
    expect(failed.stderr).toMatch(/inline <script>/);

    const good = dist({ 'index.html': goodHtml });
    expect(spawnSync(process.execPath, [script, good]).status).toBe(0);
  });

  it('still runs when the script is reached through a link or junction', () => {
    const parent = mkdtempSync(join(tmpdir(), 'onm-link-'));
    created.push(parent);
    const link = join(parent, 'scripts');
    symlinkSync(dirname(script), link, 'junction');
    try {
      const bad = dist({ 'index.html': '<script>run()</script>' });
      const failed = spawnSync(process.execPath, [join(link, 'check-dist.mjs'), bad], {
        encoding: 'utf8',
      });
      expect(failed.status).toBe(1);
      expect(failed.stderr).toMatch(/inline <script>/);
    } finally {
      // Remove the link itself first, so nothing recurses into the real directory.
      unlinkSync(link);
    }
  });
});
