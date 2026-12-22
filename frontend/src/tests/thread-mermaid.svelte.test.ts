// @vitest-environment jsdom
import { flushSync, mount, unmount } from 'svelte';
import { expect, it, vi } from 'vitest';
import MarkdownView from '../lib/components/thread/MarkdownView.svelte';

vi.mock('svelte', async () => {
  // @ts-expect-error jsdom needs the Svelte client runtime.
  return import('../../node_modules/svelte/src/index-client.js');
});

it('renders Chinese Mermaid labels and preserves source for unsupported and ordinary fences', async () => {
  const graph = 'flowchart TD\nA["同事的 Windows 电脑<br/>定时任务 update_daily.py"] -->|SSH| B[服务器]\n';
  const source = `\`\`\`mermaid\ngantt\n  title 日程\n\`\`\`\n\`\`\`Mermaid\n${graph}\`\`\`\n\`\`\`text\n${graph}\`\`\``;
  const target = document.createElement('div');
  const component = flushSync(() => mount(MarkdownView, { target, props: { source } }));
  try {
    await vi.waitFor(() => expect(target.querySelectorAll('img')).toHaveLength(1), { timeout: 4000 });
    const image = target.querySelector('img')!;
    const svg = new DOMParser().parseFromString(decodeURIComponent(image.src.split(',')[1]), 'image/svg+xml');
    expect([...svg.querySelectorAll('tspan')].map(node => node.textContent)).toEqual(['同事的 Windows 电脑', '定时任务 update_daily.py']);
    expect(svg.documentElement.textContent).toContain('SSH');
    expect(svg.documentElement.textContent).not.toContain('@import');
    const blocks = target.querySelectorAll('pre.code-body');
    expect(blocks[0].hasAttribute('hidden')).toBe(false);
    expect(blocks[0].textContent).toBe('gantt\n  title 日程\n');
    expect(blocks[1].hasAttribute('hidden')).toBe(true);
    expect(blocks[1].textContent).toBe(graph);
    expect(blocks[2].textContent?.trim()).toBe(graph.trim());
  } finally {
    await unmount(component);
  }
});

it('replaces a text-free state diagram with plain code when the message changes', async () => {
  const props = $state({ source: '```mermaid\nstateDiagram-v2\n[*] --> [*]\n```', codeTheme: 'dark' as const });
  const target = document.createElement('div');
  const component = flushSync(() => mount(MarkdownView, { target, props }));
  try {
    await vi.waitFor(() => expect(target.querySelector('img')).toBeTruthy());
    props.source = '```text\nnew message\n```';
    flushSync();
    expect(target.querySelector('img, dialog')).toBeNull();
    expect(target.querySelector('code')?.textContent).toBe('new message\n');
  } finally {
    await unmount(component);
  }
});
