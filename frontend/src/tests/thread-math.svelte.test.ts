// @vitest-environment jsdom
import { flushSync, mount, unmount } from 'svelte';
import { expect, it, vi } from 'vitest';
import MarkdownView from '../lib/components/thread/MarkdownView.svelte';

vi.mock('svelte', async () => {
  // @ts-expect-error jsdom needs the Svelte client runtime.
  return import('../../node_modules/svelte/src/index-client.js');
});

it('typesets Black-76 displays and inline variables alongside dollar prices', async () => {
  const source = String.raw`价格$100和$200，$x$ 与 \(y\)
$$
\Delta_{Call}=e^{-rT}N(d_1)
$$
其中：
\[
d_1=\frac{\ln(F/K)+\frac{1}{2}\sigma^2T}
{\sigma\sqrt{T}}
\]`;
  const target = document.createElement('div');
  const component = flushSync(() => mount(MarkdownView, { target, props: { source } }));
  try {
    await vi.waitFor(() => expect(target.querySelectorAll('math')).toHaveLength(4));
    expect(target.textContent).toContain('价格$100和$200，');
    expect(target.querySelectorAll('math[display="block"]')).toHaveLength(2);
    expect(target.querySelector('msqrt')?.textContent).toBe('T');
    expect(target.querySelectorAll('mfrac')).toHaveLength(2);
  } finally {
    await unmount(component);
  }
});

it('keeps code and invalid TeX readable and blocks untrusted TeX links and images', async () => {
  const source = [
    'Price $100–$200 and \\$5. `$literal$`',
    '```text',
    '$$example$$',
    '```',
    String.raw`$\frac{1}{$ and $\href{https://example.org}{click}$ and $\includegraphics{https://example.org/a}$`,
    '$$x^2$$',
    '$$',
    '**still Markdown**'
  ].join('\n');
  const target = document.createElement('div');
  const component = flushSync(() => mount(MarkdownView, { target, props: { source } }));
  try {
    await vi.waitFor(() => expect(target.querySelector('msup')).toBeTruthy());
    expect(target.querySelector('a, img')).toBeNull();
    expect(target.textContent).toContain('Price $100–$200 and $5.');
    expect(target.textContent).toContain(String.raw`$\frac{1}{$`);
    expect(target.querySelector('strong')?.textContent).toBe('still Markdown');
    expect([...target.querySelectorAll('code')].map(node => node.textContent?.trim())).toEqual(['$literal$', '$$example$$']);
  } finally {
    await unmount(component);
  }
});

it('separates monthly prices from variables and keeps aligned rows across blank lines', async () => {
  const source = String.raw`Costs $5/month ($x$).
Revenue = $100×$y$.
$$
\begin{aligned}
a &= b \\

c &= d
\end{aligned}
$$`;
  const target = document.createElement('div');
  const component = flushSync(() => mount(MarkdownView, { target, props: { source } }));
  try {
    await vi.waitFor(() => expect(target.querySelector('mi')?.textContent).toBe('x'));
    expect(target.textContent).toContain('Costs $5/month (');
    expect(target.textContent).toContain('Revenue = $100×');
    expect(target.querySelectorAll('mi')[1]?.textContent).toBe('y');
    expect(target.querySelectorAll('mtr')).toHaveLength(2);
  } finally {
    await unmount(component);
  }
});
