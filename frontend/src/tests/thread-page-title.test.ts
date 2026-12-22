// @vitest-environment jsdom
// @ts-expect-error Vitest resolves `svelte` to the server entry; jsdom needs the client mount API.
import { mount, unmount } from "../../node_modules/svelte/src/index-client.js";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import ThreadPage from "../routes/threads/[id]/+page.svelte";
import type { ThreadDetail, User } from "../lib/api/types";
import { session } from "../lib/stores/session";

const apiMocks = vi.hoisted(() => ({
  readPage: vi.fn(),
  window: vi.fn(), prompts: vi.fn().mockResolvedValue([]),
  detail: vi.fn(),
  bookmark: vi.fn(),
  message: vi.fn(),
  updateMeta: vi.fn(),
  page: {
    params: { id: "T-browser-title" },
    url: new URL("http://localhost/threads/T-browser-title"),
  },
  subscribers: new Set<(value: { params: { id: string }; url: URL }) => void>(),
}));

vi.mock("svelte", async () => {
  // @ts-expect-error Vitest resolves `svelte` to the server entry; jsdom needs the client runtime.
  return await import("../../node_modules/svelte/src/index-client.js");
});

vi.mock("$app/stores", () => ({
  page: {
    subscribe(run: (value: { params: { id: string }; url: URL }) => void) {
      apiMocks.subscribers.add(run);
      run(apiMocks.page);
      return () => apiMocks.subscribers.delete(run);
    },
  },
}));

vi.mock("$lib/api/threads", () => ({
  threadsApi: {
    page: apiMocks.readPage,
    window: apiMocks.window,
    prompts: apiMocks.prompts,
    detail: apiMocks.detail,
    bookmark: apiMocks.bookmark,
    message: apiMocks.message,
    updateMeta: apiMocks.updateMeta,
  },
}));

function makeThread(): ThreadDetail {
  return {
    id: 1,
    provider: "amp",
    provider_thread_id: "T-browser-title",
    title: "Fix browser tab title",
    visibility: "private",
    message_count: 0,
    lines_added: 0,
    lines_removed: 0,
    files_changed: 0,
    labels: [],
    archived: false,
    created_at: "2026-09-06T00:00:00Z",
    updated_at: "2026-09-06T00:00:00Z",
    messages: [],
  };
}

describe("thread detail browser title", () => {
  beforeEach(() => {
    navigate("T-browser-title");
    vi.stubGlobal(
      "IntersectionObserver",
      class {
        observe() {}
        unobserve() {}
        disconnect() {}
      },
    );
  });

  afterEach(() => {
    document.body.innerHTML = "";
    document.title = "";
    apiMocks.detail.mockReset();
    apiMocks.readPage.mockReset();
    apiMocks.updateMeta.mockReset();
    session.set({ user: null, loading: false, loaded: true });
    apiMocks.window.mockReset();
    apiMocks.prompts.mockReset().mockResolvedValue([]);
    vi.unstubAllGlobals();
  });

  it("uses the loaded thread title in the browser tab", async () => {
    apiMocks.readPage.mockResolvedValue(firstPage(makeThread()));
    const component = mount(ThreadPage, { target: document.body });

    await vi.waitFor(() => {
      expect(apiMocks.detail).not.toHaveBeenCalled();
      expect(document.body.textContent).toContain("Fix browser tab title");
      expect(document.title).toBe("Fix browser tab title · Jieli");
    });

    unmount(component);
  });

  it('stops filling a collapsed transcript at three batches and retries from the last successful cursor', async () => {
    const page = (position: number, last = false) => ({
      thread: position === 0 ? makeThread() : undefined,
      entries: [{ position, message: { role: 'assistant', content: `batch ${position}` } }],
      prev_before: position || null,
      next_after: last ? null : position, revision: 'first'
    });
    apiMocks.readPage.mockResolvedValueOnce(page(0, false));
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
    } finally { await unmount(component); }
  });

  it("loads a new thread after navigation and ignores an older in-flight response", async () => {
    let finishSecond!: (value: ThreadDetail) => void;
    const second = new Promise<ThreadDetail>((resolve) => {
      finishSecond = resolve;
    });
    apiMocks.readPage
      .mockResolvedValueOnce(firstPage(makeThread()))
      .mockReturnValueOnce(second.then(firstPage))
      .mockResolvedValueOnce(firstPage({
        ...makeThread(),
        id: 3,
        provider_thread_id: "T-third",
        title: "Third thread",
      }));
    const component = mount(ThreadPage, { target: document.body });
    try {
      await vi.waitFor(() =>
        expect(document.title).toBe("Fix browser tab title · Jieli"),
      );
      navigate("T-second");
      await vi.waitFor(() =>
        expect(apiMocks.readPage.mock.calls.at(-1)?.[0]).toBe("/threads/T-second"),
      );
      navigate("T-third");
      await vi.waitFor(() =>
        expect(document.title).toBe("Third thread · Jieli"),
      );
      finishSecond({ ...makeThread(), id: 2, title: "Stale second thread" });
      await second;
      navigate("T-third", "?turn=turn-0");
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(document.title).toBe("Third thread · Jieli");
      expect(apiMocks.readPage).toHaveBeenCalledTimes(3);
    } finally {
      await unmount(component);
    }
  });

  it("does not apply a previous thread title save after navigating away", async () => {
    session.set({
      user: { id: 1, username: "owner", github_id: "" },
      loading: false,
      loaded: true,
    });
    let finishSave!: (value: { title: string }) => void;
    const saved = new Promise<{ title: string }>((resolve) => {
      finishSave = resolve;
    });
    apiMocks.updateMeta.mockReturnValue(saved);
    apiMocks.readPage
      .mockResolvedValueOnce(firstPage({ ...makeThread(), owner: { username: "owner" } }))
      .mockResolvedValueOnce(firstPage({
        ...makeThread(),
        id: 2,
        provider_thread_id: "T-second",
        title: "Second thread",
      }));
    const component = mount(ThreadPage, { target: document.body });
    try {
      await vi.waitFor(() =>
        expect(document.querySelector(".edit-title")).not.toBeNull(),
      );
      document.querySelector<HTMLButtonElement>(".edit-title")!.click();
      await vi.waitFor(() =>
        expect(document.querySelector(".title-edit input")).not.toBeNull(),
      );
      const input =
        document.querySelector<HTMLInputElement>(".title-edit input")!;
      input.value = "Saved on previous thread";
      input.dispatchEvent(new Event("input", { bubbles: true }));
      input.dispatchEvent(
        new KeyboardEvent("keydown", { key: "Enter", bubbles: true }),
      );
      await vi.waitFor(() =>
        expect(apiMocks.updateMeta).toHaveBeenCalledWith(1, {
          title: "Saved on previous thread",
        }),
      );
      navigate("T-second");
      await vi.waitFor(() =>
        expect(document.title).toBe("Second thread · Jieli"),
      );
      finishSave({ title: "Saved on previous thread" });
      await saved;
      await new Promise((resolve) => setTimeout(resolve, 0));
      expect(document.title).toBe("Second thread · Jieli");
    } finally {
      await unmount(component);
    }
  });

  it('shares one bookmark across replies when their question is outside the page', async () => {
    session.set({ user: { id: 1, username: 'reader' } as User, loading: false, loaded: true });
    apiMocks.readPage.mockResolvedValue({ ...firstPage(makeThread()), entries: [
      { position: 101, message: { role: 'assistant', content: 'First', timestamp_ms: Date.UTC(2026, 0, 1, 6, 28) } },
      { position: 102, message: { role: 'assistant', content: [
        { type: 'text', text: 'Start' }, { type: 'thinking', thinking: 'hidden' }, { type: 'text', text: '**End**' }
      ] } }
    ] });
    apiMocks.prompts.mockResolvedValue([0, 50, 105].map(position => ({ position, preview: `Q${position}` })));
    const writeText = vi.fn().mockResolvedValue(undefined);
    vi.stubGlobal('isSecureContext', true);
    vi.stubGlobal('navigator', { clipboard: { writeText } });
    vi.stubGlobal('ClipboardItem', undefined);
    apiMocks.message.mockResolvedValue({ role: 'user', content: 'Full **question**' });
    apiMocks.bookmark.mockResolvedValue(true);
    vi.stubGlobal('IntersectionObserver', class {
      constructor(private notify: IntersectionObserverCallback) {}
      observe(target: Element) {
        if (!target.id) this.notify([{ target, isIntersecting: true } as IntersectionObserverEntry], this as unknown as IntersectionObserver);
      }
      unobserve() {}
      disconnect() {}
    });
    const component = mount(ThreadPage, { target: document.body });
    try {
      await vi.waitFor(() => expect(document.querySelector('time')?.getAttribute('datetime')).toBe('2026-01-01T06:28:00.000Z'));
      const expectPlainNavigation = () => {
        expect(document.querySelectorAll('.popup-item')).toHaveLength(3);
        expect(document.querySelector('.filters, .star-slot, .bar-track.personal')).toBeNull();
      };
      expectPlainNavigation();
      document.querySelector<HTMLButtonElement>('#turn-101 button[aria-expanded]')!.click();
      await vi.waitFor(() => expect(document.querySelector('.msg [role=menuitem]')).toBeTruthy());
      document.querySelector<HTMLButtonElement>('.msg [role=menuitem]')!.click();
      await vi.waitFor(() => expect(apiMocks.bookmark).toHaveBeenCalledWith('/threads/T-browser-title', 'first', 50, true));
      await vi.waitFor(() => expect(document.querySelector<HTMLElement>('.bar-item.marked')?.title).toBe('Q50'));
      document.querySelectorAll<HTMLButtonElement>('.prompt-nav button[aria-pressed]')[1].click();
      await vi.waitFor(() => expect(document.querySelectorAll('.popup-item')).toHaveLength(1));
      expect(document.querySelector('.popup-index')?.textContent).toBe('2');
      document.querySelector<HTMLButtonElement>('#turn-102 button[aria-expanded]')!.click();
      await vi.waitFor(() => expect(document.querySelector('.msg [role=menuitem]')?.textContent).toMatch(/Remove bookmark|取消收藏/));
      document.querySelectorAll<HTMLButtonElement>('.msg [role=menuitem]')[2].click();
      await vi.waitFor(() => expect(writeText).toHaveBeenCalled());
      const pair = writeText.mock.calls[0][0];
      expect(pair).toContain('Full **question**');
      expect(pair).toContain('Start\n\n**End**');
      expect(pair).not.toContain('hidden');
      for (const enabled of [false, true]) {
        apiMocks.bookmark.mockResolvedValueOnce(enabled);
        document.querySelector<HTMLButtonElement>('#turn-102 button[aria-expanded]')!.click();
        await vi.waitFor(() => expect(document.querySelector('.msg [role=menuitem]')).toBeTruthy());
        document.querySelector<HTMLButtonElement>('.msg [role=menuitem]')!.click();
        if (!enabled) await vi.waitFor(expectPlainNavigation);
        else await vi.waitFor(() => expect(document.querySelector('.filters button[aria-pressed=true]')?.textContent).toMatch(/All|全部/));
      }
    } finally {
      await unmount(component);
    }
  });

  it('ignores a slow first jump after the user has selected another question', async () => {
    const batch = (position: number) => ({entries: [{position, message: {role: 'user', content: `Message ${position}`}}], revision: 'same', prev_before: position || null, next_after: null});
    apiMocks.readPage.mockResolvedValue({...batch(0), thread: makeThread()});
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

function firstPage(thread: ThreadDetail) {
  return { thread, entries: [], prev_before: null, next_after: null, revision: 'first' };
}

it('preserves explicit deep links beyond a first page without draining the cursor', async () => {
  navigate('T-browser-title', '?turn=turn-2');
  apiMocks.readPage.mockResolvedValue({...firstPage(makeThread()), next_after: 0});
  apiMocks.window.mockResolvedValue({ entries: [{ position: 2, message: { role: 'assistant', content: 'target' } }], prev_before: null, next_after: null, revision: 'first' });
  vi.stubGlobal('IntersectionObserver', class { observe() {} unobserve() {} disconnect() {} });
  const previous = Element.prototype.scrollIntoView;
  Element.prototype.scrollIntoView = vi.fn();
  const component = mount(ThreadPage, { target: document.body });
  try {
    await vi.waitFor(() => expect(document.querySelector('.deep-target')?.textContent).toContain('target'));
    expect(apiMocks.window.mock.calls[0][1]).toEqual({ from: 2 });
    expect(apiMocks.detail).not.toHaveBeenCalled();
    expect(apiMocks.readPage).toHaveBeenCalledTimes(1);
  } finally { await unmount(component); Element.prototype.scrollIntoView = previous; vi.unstubAllGlobals(); }
});

function navigate(id: string, query = "") {
  apiMocks.page = {
    params: { id },
    url: new URL(`http://localhost/threads/${id}${query}`),
  };
  for (const notify of apiMocks.subscribers) notify(apiMocks.page);
}
