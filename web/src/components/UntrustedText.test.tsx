import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { UntrustedText } from './UntrustedText';

const render = (value: string | null | undefined) =>
  renderToStaticMarkup(<UntrustedText value={value} />);

const wrap = (inner: string) => `<bdi class="untrusted">${inner}</bdi>`;

describe('UntrustedText', () => {
  it('shows a <script> payload as text', () => {
    const html = render('<script>alert("x")</script><img src=x onerror=alert(1)>');
    expect(html).toBe(
      wrap('&lt;script&gt;alert(&quot;x&quot;)&lt;/script&gt;&lt;img src=x onerror=alert(1)&gt;'),
    );
  });

  it('shows ANSI sequences instead of passing them on', () => {
    const html = render('\u001b[31mred\u001b[0m\u001b]8;;x\u0007link\u009b2J');
    expect(html).toBe(wrap('␛[31mred␛[0m␛]8;;x␇link�2J'));
  });

  it('shows NUL, carriage return, DEL and bidirectional overrides', () => {
    expect(render('a\u0000b\rc\u007fd‮e⁦f')).toBe(wrap('a␀b␍c␡d�e�f'));
  });

  it('keeps tabs, line feeds and non-Latin text', () => {
    expect(render('Tổng đài\t1\n東京 😀')).toBe(wrap('Tổng đài\t1\n東京 😀'));
  });

  it.each([null, undefined, ''])('renders nothing for %j', (value) => {
    expect(render(value)).toBe(wrap(''));
  });
});
