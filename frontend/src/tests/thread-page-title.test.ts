// @vitest-environment jsdom
// @ts-expect-error Vitest resolves `svelte` to the server entry; jsdom needs the client mount API.
import { mount, unmount } from '../../node_modules/svelte/src/index-client.js';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import ThreadPage from '../routes/threads/[id]/+page.svelte';
import type { ThreadDetail } from '../lib/api/types';

const apiMocks = vi.hoisted(() => ({
  page: vi.fn(), window: vi.fn(), prompts: vi.fn().mockResolvedValue([])
}));

// @ts-expect-error Vitest resolves `svelte` to the server entry; page onMount needs the client runtime.
vi.mock('svelte', async () => await import('../../node_modules/svelte/src/index-client.js'));

vi.mock('$app/stores', () => ({
  page: {
    subscribe(run: (value: { params: { id: string } }) => void) {
      run({ params: { id: 'T-browser-title' } });
      return () => {};
    }
  }
}));

vi.mock('$lib/api/threads', () => ({
  threadsApi: {
    ...apiMocks
  }
}));

function makeThread(): ThreadDetail {
  return {
    id: 1,
    provider: 'amp',
    provider_thread_id: 'T-browser-title',
    title: 'Fix browser tab title',
    visibility: 'private',
    message_count: 0,
    lines_added: 0,
    lines_removed: 0,
    files_changed: 0,
    labels: [],
    archived: false,
    created_at: '2026-09-06T00:00:00Z',
    updated_at: '2026-09-06T00:00:00Z',
    messages: []
  };
}

describe('thread detail browser title', () => {
  beforeEach(() => {
    vi.stubGlobal(
      'IntersectionObserver',
      class {
        observe() {}
        unobserve() {}
        disconnect() {}
      }
    );
  });

  afterEach(() => {
    document.body.innerHTML = '';
    document.title = '';
    apiMocks.page.mockReset();
    apiMocks.window.mockReset();
    apiMocks.prompts.mockReset().mockResolvedValue([]);
    vi.unstubAllGlobals();
  });

  it('uses the loaded thread title in the browser tab', async () => {
    apiMocks.page.mockResolvedValue({ thread: makeThread(), entries: [], prev_before: null, next_after: null, revision: 'first' });
    const component = mount(ThreadPage, { target: document.body });

    await vi.waitFor(() => {
      expect(document.body.textContent).toContain('Fix browser tab title');
      expect(document.title).toBe('Fix browser tab title · Jieli');
    });

    unmount(component);
  });

  it('stops filling a collapsed transcript at three batches and retries from the last successful cursor', async () => {
    const page = (start: number, last: boolean) => ({
      thread: start === 0 ? makeThread() : undefined,
      entries: [{ position: start, message: { role: 'assistant', content: `batch ${start}` } }],
      prev_before: start || null,
      next_after: last ? null : start,
      revision: 'first'
    });
    apiMocks.page.mockResolvedValueOnce(page(0, false));
    apiMocks.window.mockResolvedValueOnce(page(1, false))
      .mockResolvedValueOnce(page(2, false)).mockRejectedValueOnce(new Error('offline')).mockResolvedValueOnce(page(3, true));
    const component = mount(ThreadPage, { target: document.body });
    const button = (text: string) => [...document.querySelectorAll('button')].find((element) => element.textContent?.trim() === text);
    try {
      await vi.waitFor(() => expect(document.body.textContent).toContain('batch 2'));
      expect(apiMocks.window).toHaveBeenCalledTimes(2);
      window.dispatchEvent(new WheelEvent('wheel', {deltaY: 100}));
      await vi.waitFor(() => expect(button('Retry')).toBeDefined());
      button('Retry')?.click();
      await vi.waitFor(() => expect(document.body.textContent).toContain('batch 3'));
      expect(apiMocks.window.mock.calls.slice(-2).map((call) => call[1])).toEqual([{after: 2}, {after: 2}]);
      expect(button('Load more messages')).toBeUndefined();
    } finally { unmount(component); }
  });

  it('ignores a slow first jump after the user has selected another question', async () => {
    const batch = (position: number) => ({entries: [{position, message: {role: 'user', content: `Message ${position}`}}], revision: 'same', prev_before: position || null, next_after: null});
    apiMocks.page.mockResolvedValue({...batch(0), thread: makeThread()});
    apiMocks.prompts.mockResolvedValue([0, 300, 700].map((position) => ({position, preview: `Question ${position}`})));
    let release!: (value: ReturnType<typeof batch>) => void;
    apiMocks.window.mockImplementationOnce(() => new Promise((resolve) => { release = resolve; }))
      .mockResolvedValueOnce(batch(700)).mockResolvedValueOnce(batch(600));
    Object.defineProperty(Element.prototype, 'scrollIntoView', { configurable: true, value: vi.fn() });
    const scrollBy = vi.spyOn(window, 'scrollBy').mockImplementation(() => {});
    const component = mount(ThreadPage, {target: document.body});
    try {
      await vi.waitFor(() => expect(document.querySelectorAll('.bar-item')).toHaveLength(3));
      const bars = document.querySelectorAll<HTMLButtonElement>('.bar-item');
      bars[1].click();
      bars[2].click();
      await vi.waitFor(() => expect(document.querySelector('#turn-600')).not.toBeNull());
      release(batch(300));
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect([...document.querySelectorAll('.msg')].map((node) => node.id)).toEqual(['turn-600', 'turn-700']);
      expect(apiMocks.window.mock.calls.map((call) => call[1])).toEqual([{from: 300}, {from: 700}, {before: 700}]);
    } finally {
      unmount(component);
      scrollBy.mockRestore();
      Reflect.deleteProperty(Element.prototype, 'scrollIntoView');
    }
  });
});
