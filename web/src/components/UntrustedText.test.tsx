import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { UntrustedText } from './UntrustedText';

const render = (value: string | null | undefined) =>
  renderToStaticMarkup(<UntrustedText value={value} />);

const wrap = (inner: string) => `<bdi class="untrusted">${inner}</bdi>`;

// Built from numbers, so that no such character stands in this file.
const char = (code: number) => String.fromCodePoint(code);

describe('UntrustedText', () => {
  it('shows a <script> payload as text', () => {
    const html = render('<script>alert("x")</script><img src=x onerror=alert(1)>');
    expect(html).toBe(
      wrap('&lt;script&gt;alert(&quot;x&quot;)&lt;/script&gt;&lt;img src=x onerror=alert(1)&gt;'),
    );
  });

  it('shows ANSI sequences instead of passing them on', () => {
    const [esc, bel, csi] = [0x1b, 0x07, 0x9b].map(char);
    const html = render(`${esc}[31mred${esc}[0m${esc}]8;;x${bel}link${csi}2J`);
    const [shownEsc, shownBel, replaced] = [0x241b, 0x2407, 0xfffd].map(char);
    expect(html).toBe(
      wrap(`${shownEsc}[31mred${shownEsc}[0m${shownEsc}]8;;x${shownBel}link${replaced}2J`),
    );
  });

  it('shows NUL, carriage return and DEL', () => {
    const [nul, cr, del] = [0, 13, 127].map(char);
    const [shownNul, shownCr, shownDel] = [0x2400, 0x240d, 0x2421].map(char);
    expect(render(`a${nul}b${cr}c${del}d`)).toBe(wrap(`a${shownNul}b${shownCr}c${shownDel}d`));
  });

  // Soft hyphen, zero-width characters and marks, separators, bidirectional
  // controls, byte order mark, annotation and tag characters.
  it.each([
    0x00ad, 0x061c, 0x180e, 0x200b, 0x200c, 0x200d, 0x200e, 0x200f, 0x2028, 0x2029, 0x202a, 0x202e,
    0x2060, 0x2064, 0x2066, 0x2069, 0x206f, 0xfeff, 0xfff9, 0xe0001, 0xe007f,
  ])('shows the invisible character %i', (code) => {
    expect(render(`sw${char(code)}1`)).toBe(wrap(`sw${char(0xfffd)}1`));
  });

  it('keeps tabs, line feeds and non-Latin text', () => {
    expect(render('Tổng đài\t1\n東京 😀')).toBe(wrap('Tổng đài\t1\n東京 😀'));
  });

  it.each([null, undefined, ''])('renders nothing for %j', (value) => {
    expect(render(value)).toBe(wrap(''));
  });
});
