// @vitest-environment jsdom
import { expect, it, vi } from 'vitest';
// @ts-expect-error jsdom needs the Svelte client runtime
import { mount, unmount } from '../../node_modules/svelte/src/index-client.js';
import MemoryFeed from '../routes/memories/+page.svelte';

// @ts-expect-error onMount must use the client runtime in jsdom
vi.mock('svelte', async () => await import('../../node_modules/svelte/src/index-client.js'));
const list = vi.hoisted(() => vi.fn());
vi.mock('$lib/api/memories', () => ({ memoriesApi: { list, facets: async () => ({}) } }));

it('keeps indexes separate and can page new results while an obsolete page is in flight', async () => {
  let loadMore: () => void = () => {};
  vi.stubGlobal('IntersectionObserver', class {
    constructor(callback: (entries: { isIntersecting: boolean }[]) => void) { loadMore = () => callback([{ isIntersecting: true }]); }
    observe() {} disconnect() {}
  });
  const row = (name: string) => ({ public_id: name, title: name, relative_path: `${name}.md`, repo: 'a/b', provider: 'codex' });
  let finishOld: () => void = () => {};
  list.mockImplementation(async ({ search, page, include_index }) => {
    if (!search && page === 2) await new Promise<void>(resolve => { finishOld = resolve; });
    const topic = row(`${search || 'old'}-${page}`);
    const index = row('index');
    return { memories: include_index ? [topic, index] : [topic], indexes: [index], total: 3, page_size: 1, page };
  });
  const component = mount(MemoryFeed, { target: document.body });
  try {
    await vi.waitFor(() => expect(document.querySelector('details a')?.getAttribute('href')).toBe('/memories/index'));
    expect(document.querySelector('.list a[href="/memories/index"]')).toBeNull();
    loadMore();
    const input = document.querySelector('input')!;
    input.value = 'fresh'; input.dispatchEvent(new Event('input', { bubbles: true }));
    await vi.waitFor(() => expect(document.querySelector('a[href="/memories/fresh-1"]')).not.toBeNull());
    finishOld();
    loadMore();
    await vi.waitFor(() => expect(document.querySelector('a[href="/memories/fresh-2"]')).not.toBeNull());
    expect(document.querySelector('a[href="/memories/old-2"]')).toBeNull();
  } finally {
    finishOld(); await unmount(component); vi.unstubAllGlobals();
  }
});
