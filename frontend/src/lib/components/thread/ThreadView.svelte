<script lang="ts">
  import { t } from '$lib/stores/locale';
  import { timeAgo } from '$lib/utils';
  import { normalizeMessages, userAnchors } from './normalize';
  import { groupThreadBlocks, type ThreadBlock } from './work-groups';
  import MarkdownView from './MarkdownView.svelte';
  import MessageActions from './MessageActions.svelte';
  import MessageBody from './MessageBody.svelte';
  import WorkGroup from './WorkGroup.svelte';
  import type { ThreadDetail, TranscriptEntry } from '$lib/api/types';
  import type { RenderUnit, UserAnchor } from './normalize';
  import { onMount, tick, type Snippet } from 'svelte';

  let {
    thread,
    entries, expansion, footer, navigation, onnavigate, onend, hasMore = false, hasEarlier = false, loadingEarlier = false,
    readQuestion, onbookmark, saving = false,
    pendingEnd = false,
    editableTitle = false,
    ontitlechange = undefined,
    titleAction = undefined,
    targetTurn = '',
    targetTool = ''
  }: {
    thread: ThreadDetail;
    entries?: TranscriptEntry[];
    navigation?: UserAnchor[];
    readQuestion?: (anchor: UserAnchor) => Promise<string>;
    onbookmark?: (anchor: UserAnchor) => void;
    saving?: boolean;
    onnavigate?: (id: string) => void;
    onend?: () => void;
    pendingEnd?: boolean;
    hasMore?: boolean;
    hasEarlier?: boolean;
    loadingEarlier?: boolean;
    expansion?: Snippet<[number, number, boolean]>;
    footer?: Snippet;
    editableTitle?: boolean;
    ontitlechange?: (title: string) => Promise<void> | void;
    titleAction?: Snippet;
    targetTurn?: string;
    targetTool?: string;
  } = $props();

  const turns = $derived(normalizeMessages(thread, entries));
  const anchors = $derived(navigation ?? userAnchors(turns));
  const anchorIds = $derived(new Set(anchors.map((anchor) => anchor.id)));
  let onlyBookmarks = $state(false);
  let tapped = $state('');
  const bookmarks = $derived(anchors.filter(anchor => anchor.bookmarked));
  const showBookmarks = $derived(!!onbookmark && bookmarks.length > 0);
  $effect(() => {
    if (!showBookmarks) onlyBookmarks = false;
  });

  const questions = $derived.by(() => {
    // Both lists are ordered, but a page may start in the middle of an answer.
    const result = new Map<string, UserAnchor>();
    let index = 0;
    for (const turn of turns) {
      const position = Number(turn.id.slice(5));
      while (index < anchors.length && Number(anchors[index].id.slice(5)) <= position) index++;
      if (index > 0) result.set(turn.id, anchors[index - 1]);
    }
    return result;
  });

  let windowOrigin = $state(0);
  const blocks = $derived(groupThreadBlocks(turns, windowOrigin));

  // Progressive rendering: a long thread (hundreds of turns) would otherwise
  // run markdown-it + DOMPurify for every block synchronously on first paint,
  // blocking the main thread for seconds even when all data is cached. Render
  // an initial slice immediately, then grow during idle time until complete.
  const INITIAL_RENDER = 40;
  const RENDER_BATCH = 40;
  let renderCount = $state(INITIAL_RENDER);
  const visibleBlocks = $derived(blocks.slice(0, renderCount));

  let body: HTMLDivElement;
  export function nearEdge(up: boolean, margin = up ? 0.5 : 2) {
    const bounds = body.getBoundingClientRect();
    return up ? bounds.top > -window.innerHeight * margin : renderCount >= blocks.length && bounds.bottom < window.innerHeight * (1 + margin);
  }

  export function preserveViewport() {
    const count = blocks.length;
    const landmarks: {node: Element; top: number}[] = [];
    for (const node of body.children) {
      const rect = node.getBoundingClientRect();
      if (rect.bottom >= 0) {
        const item = Array.from(node.querySelectorAll('.item')).find((unit) => unit.getBoundingClientRect().bottom >= 0);
        if (item && item.getBoundingClientRect().top < window.innerHeight) landmarks.push({node: item, top: item.getBoundingClientRect().top});
        landmarks.push({node, top: rect.top});
      }
      if (landmarks.length >= 2) break;
    }
    const bottom = body.getBoundingClientRect().bottom;
    return async () => {
      renderCount = Math.min(blocks.length, renderCount + Math.max(0, blocks.length - count));
      await tick();
      if (!body?.isConnected) return;
      const match = landmarks.find(({node}) => node.isConnected);
      const delta = match ? match.node.getBoundingClientRect().top - match.top : body.getBoundingClientRect().bottom - bottom;
      window.scrollBy({top: delta, behavior: 'instant'});
    };
  }
  export async function contentHeight(target: number) {
    await tick();
    while (body?.isConnected && body.offsetHeight < target && renderCount < blocks.length) {
      renderCount = Math.min(renderCount + 5, blocks.length);
      await tick();
    }
    return body?.offsetHeight ?? 0;
  }

  $effect(() => {
    void thread.provider_thread_id;
    renderCount = expansion ? 1 : INITIAL_RENDER;
  });

  function contentId(block: Extract<ThreadBlock, { kind: 'turn' }>) {
    return block.id.endsWith('-content-0') ? block.turn.id : block.id;
  }

  let lastTarget = '';
  $effect(() => {
    const turn = targetTurn;
    const tool = targetTool;
    const key = `${thread.provider_thread_id}:${turn}:${tool}`;
    if (onnavigate && !tool) return;
    if (!turn && !tool) {
      lastTarget = '';
      return;
    }
    if (key === lastTarget) return;
    const index = blocks.findIndex((block) => tool
      ? block.kind === 'workGroup' && block.units.some((unit) => unit.kind === 'tool' && unit.id === tool)
      : block.kind === 'turn' && contentId(block) === turn);
    if (index < 0) return;
    lastTarget = key;
    renderCount = Math.max(renderCount, index + 1);
    void tick().then(() => {
      document.getElementById(tool ? `tool-${tool}` : turn)?.scrollIntoView({ block: 'center' });
    });
  });

  const requestIdle: (cb: () => void) => number =
    typeof requestIdleCallback === 'function'
      ? (cb) => requestIdleCallback(() => cb())
      : (cb) => window.setTimeout(cb, 16);
  const cancelIdle: (handle: number) => void =
    typeof cancelIdleCallback === 'function' ? cancelIdleCallback : clearTimeout;

  // Grow the render window during idle time until every block is mounted, so
  // navigation (anchors, in-page search) eventually sees the full transcript.
  // Reading renderCount synchronously makes this effect re-run after each
  // batch, scheduling the next one until the whole thread is rendered.
  $effect(() => {
    const current = renderCount;
    const total = blocks.length;
    if (current >= total) return;
    if (expansion) {
      if (!sentinel) return;
      const observer = new IntersectionObserver(([entry]) => {
        if (entry.isIntersecting) renderCount = Math.min(current + 5, total);
      }, { rootMargin: '100% 0px 200%' });
      observer.observe(sentinel);
      return () => observer.disconnect();
    }
    const handle = requestIdle(() => {
      renderCount = Math.min(current + RENDER_BATCH, total);
    });
    return () => cancelIdle(handle);
  });

  let activeId = $state<string>('');
  let sentinel = $state<HTMLDivElement>();
  let editingTitle = $state(false);
  let titleDraft = $state('');
  let titleBusy = $state(false);
  let previewImage = $state<string | null>(null);
  let showScrollBottom = $state(false);
  let lastScrollY = 0;

  export function resetWindow(position: number) { windowOrigin = position; renderCount = 1; }

  export async function reveal(id: string, signal?: AbortSignal) {
    const index = blocks.findIndex((block) => block.kind === 'turn' && contentId(block) === id);
    if (index < 0) return;
    renderCount = Math.max(renderCount, index + 1);
    await tick();
    if (signal?.aborted || !body?.isConnected) return;
    const target = document.getElementById(id);
    if (!target || !body.contains(target)) return;
    target.focus({preventScroll: true});
    target.scrollIntoView({behavior: 'instant', block: 'start'});
    activeId = questions.get(id.split('-content-')[0])?.id ?? id;
  }

  function jumpTo(id: string) {
    mobileMenu = false;
    if (onnavigate) onnavigate(id);
    else void reveal(id);
  }

  let mobileMenu = $state(false);

  function updateScrollBottomButton() {
    const currentY = window.scrollY;
    const distanceToBottom = document.documentElement.scrollHeight - (currentY + window.innerHeight);
    const isScrollingDown = currentY > lastScrollY;
    showScrollBottom = isScrollingDown && currentY > 320 && distanceToBottom > window.innerHeight;
    lastScrollY = currentY;
  }

  export async function revealEnd(signal?: AbortSignal) {
    await tick();
    if (signal?.aborted || !body?.isConnected) return;
    renderCount = blocks.length;
    showScrollBottom = false;
    await tick();
    if (signal?.aborted || !body?.isConnected) return;
    if (signal) body.scrollIntoView({block: 'end', behavior: 'instant'});
    else window.scrollTo({top: document.documentElement.scrollHeight, behavior: 'smooth'});
  }

  function scrollToBottom() {
    showScrollBottom = false;
    if (onend) onend();
    else void revealEnd();
  }

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') previewImage = null;
  }

  function imageUnits(units: RenderUnit[]) {
    return units.filter((unit): unit is Extract<RenderUnit, { kind: 'image' }> => unit.kind === 'image');
  }

  function textUnits(units: RenderUnit[]) {
    return units.filter((unit): unit is Extract<RenderUnit, { kind: 'text' }> => unit.kind === 'text');
  }

  let scrollObserver = $state.raw<IntersectionObserver | null>(null);

  onMount(() => {
    scrollObserver = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            activeId = entry.target.id;
          }
        }
      },
      { rootMargin: '-20% 0px -60% 0px', threshold: 0 }
    );
    updateScrollBottomButton();
    return () => {
      scrollObserver?.disconnect();
      scrollObserver = null;
    };
  });

  function observePrompt(node: HTMLElement) {
    $effect(() => {
      if (!scrollObserver || !anchorIds.has(node.id)) return;
      const observer = scrollObserver;
      observer.observe(node);
      return () => observer.unobserve(node);
    });
  }

  function toolBody(input: unknown, output?: string): string {
    const parts: string[] = [];
    if (input !== undefined && input !== null && !(typeof input === 'object' && Object.keys(input).length === 0)) {
      parts.push('```json\n' + JSON.stringify(input, null, 2) + '\n```');
    }
    if (output) {
      parts.push('```\n' + output + '\n```');
    }
    return parts.join('\n\n');
  }

  const displayTitle = $derived(thread.title || thread.provider_thread_id);
  const ownerName = $derived(thread.owner?.display_name || thread.owner?.username || '');
  const ownerProfileUrl = $derived(thread.owner?.username ? `/@${encodeURIComponent(thread.owner.username)}` : '');

  function startTitleEdit() {
    titleDraft = displayTitle;
    editingTitle = true;
  }

  function cancelTitleEdit() {
    titleDraft = '';
    editingTitle = false;
  }

  async function saveTitle() {
    const next = titleDraft.trim();
    if (!next || next === displayTitle) {
      cancelTitleEdit();
      return;
    }
    titleBusy = true;
    try {
      await ontitlechange?.(next);
      editingTitle = false;
      titleDraft = '';
    } finally {
      titleBusy = false;
    }
  }
</script>

{#snippet star()}
  <svg class="star" viewBox="0 0 24 24" aria-hidden="true" fill="currentColor">
    <path d="m12 1 3.3 7 7.7 1-5.6 5.4 1.4 7.6-6.8-3.7L5.2 22l1.4-7.6L1 9l7.7-1Z" />
  </svg>
{/snippet}

<div class="thread-view">
  {#if anchors.length > 0}
    <nav class="prompt-nav" aria-label={$t('detail.userMessages')}>
      <div class="nav-inner" class:mobile-open={mobileMenu}>
        <button class="mobile-nav" aria-label={$t('detail.userMessages')} aria-expanded={mobileMenu} onclick={() => mobileMenu = !mobileMenu}>☰</button>
        <div class="bar-track" class:personal={showBookmarks}>
          {#each anchors as anchor (anchor.id)}
            <button
              class="bar-item"
              class:marked={!!onbookmark && !!anchor.bookmarked}
              class:active={anchor.id === activeId}
              onclick={() => jumpTo(anchor.id)}
              aria-label={onbookmark && anchor.bookmarked ? `${$t('detail.bookmarks')} · ${anchor.preview}` : anchor.preview}
              title={anchor.preview}
            >{#if onbookmark && anchor.bookmarked}{@render star()}{/if}</button>
          {/each}
        </div>

        <div class="prompt-popup" class:personal={showBookmarks} role="menu" onwheel={(event) => event.stopPropagation()}>
          {#if showBookmarks}
            <div class="filters">
              <button aria-pressed={!onlyBookmarks} onclick={() => onlyBookmarks = false}>{$t('detail.all')} {anchors.length}</button>
              <button aria-pressed={onlyBookmarks} onclick={() => onlyBookmarks = true}>{@render star()} {$t('detail.bookmarks')} {bookmarks.length}</button>
            </div>
          {/if}
          {#each showBookmarks && onlyBookmarks ? bookmarks : anchors as anchor (anchor.id)}
            <button
              class="popup-item"
              class:active={anchor.id === activeId}
              onclick={() => jumpTo(anchor.id)}
              role="menuitem"
            >
              {#if showBookmarks}<span class="star-slot">{#if anchor.bookmarked}{@render star()}{/if}</span>{/if}
              <span class="popup-index">{anchor.index + 1}</span>
              <span class="popup-preview">{anchor.preview}</span>
            </button>
          {/each}
        </div>
      </div>
    </nav>
  {/if}

  <article class="messages">
    {#if !hasEarlier}
    <header class="thread-head">
      {#if editableTitle && editingTitle}
        <div class="title-edit">
          <input
            bind:value={titleDraft}
            disabled={titleBusy}
            aria-label={$t('detail.title')}
            onkeydown={(e) => {
              if (e.key === 'Enter') saveTitle();
              if (e.key === 'Escape') cancelTitleEdit();
            }}
          />
          <button class="title-action" onclick={saveTitle} disabled={titleBusy || !titleDraft.trim()}>
            {$t('common.save')}
          </button>
          <button class="title-action ghost" onclick={cancelTitleEdit} disabled={titleBusy}>
            {$t('common.cancel')}
          </button>
        </div>
      {:else}
        <div class="title-row">
          <h1>{displayTitle}</h1>
          {#if editableTitle}
            <button class="edit-title" onclick={startTitleEdit} aria-label={$t('detail.editTitle')}>✎</button>
          {/if}
          {#if titleAction}
            <div class="title-action-slot">
              {@render titleAction()}
            </div>
          {/if}
        </div>
      {/if}
      <div class="thread-meta">
        <div class="byline">
          {#if ownerProfileUrl}
            <a class="owner-link" href={ownerProfileUrl} aria-label={`View @${thread.owner?.username} profile`}>
              {#if thread.owner?.avatar_url}
                <img class="avatar" src={thread.owner.avatar_url} alt="" loading="lazy" />
              {/if}
              {#if ownerName}<span class="owner">{ownerName}</span>{/if}
              {#if ownerName && thread.owner?.username}<span class="dot">·</span>{/if}
              <span class="handle">@{thread.owner?.username}</span>
            </a>
          {:else}
            {#if thread.owner?.avatar_url}
              <img class="avatar" src={thread.owner.avatar_url} alt="" loading="lazy" />
            {/if}
            {#if ownerName}<span class="owner">{ownerName}</span>{/if}
          {/if}
          <span class="time">{timeAgo(thread.updated_at)}</span>
        </div>
      </div>
    </header>
    {:else}
      <div class="earlier-status" role="status">{loadingEarlier ? $t('detail.loadingEarlier') : ''}</div>
    {/if}

    <div bind:this={body} class="transcript-body" role="group" onpointerup={(event) => {
      if (event.pointerType !== 'touch' || !(event.target instanceof Element) || event.target.closest('button, a')) return;
      const id = event.target.closest('.msg')?.id ?? '';
      tapped = tapped === id ? '' : id;
    }}>
    {#each visibleBlocks as block (block.id)}
      {#if block.kind === 'workGroup'}
        <div><WorkGroup {targetTool} units={block.units} keyFromEnd={Number(block.id.split('-')[1]) < windowOrigin} bodyFor={(work) => work.kind === 'tool' ? toolBody(work.input, work.output) : work.text} /></div>
      {:else}
        {@const turn = block.turn}
        {@const userBubble = turn.role === 'user' && turn.units.every((u) => u.kind === 'text' || u.kind === 'image')}
        {@const id = contentId(block)}
        {@const actionable = readQuestion && (userBubble || turn.role === 'assistant') && turn.units.some(u => u.kind === 'text' || u.kind === 'image')}
        <div {id} tabindex="-1" use:observePrompt class="msg msg-{turn.role}" class:actionable class:tapped={tapped === id} class:deep-target={id === targetTurn}>
          <MessageBody role={userBubble ? 'user' : 'assistant'}>
            {#if userBubble}
              {#if imageUnits(turn.units).length}
                <div class="attach-grid">
                  {#each imageUnits(turn.units) as unit, ui (`image-${ui}`)}
                    <button class="attach-button" type="button" onclick={() => (previewImage = unit.url)} aria-label="Open attachment preview">
                      <img class="attach" src={unit.url} alt="attachment" loading="lazy" />
                    </button>
                  {/each}
                </div>
              {/if}
              {#each textUnits(turn.units) as unit, ui (`text-${ui}`)}
                <MarkdownView source={unit.text} />
              {/each}
            {:else}
              {#each turn.units as unit, ui (ui)}
                {#if unit.kind === 'deferred' && expansion}
                  {@render expansion(unit.position, unit.size, !!unit.compressed)}
                {:else if unit.kind === 'original'}
                  {#if unit.tools.length}
                    <WorkGroup units={unit.tools} bodyFor={(work) => work.kind === 'tool' ? toolBody(work.input, work.output) : work.text} />
                  {/if}
                  <pre class="original-message">{JSON.stringify(unit.message, null, 2)}</pre>
                {:else if unit.kind === 'text'}
                  <MarkdownView source={unit.text} codeComments />
                {:else if unit.kind === 'image'}
                  <button class="attach-button" type="button" onclick={() => (previewImage = unit.url)} aria-label="Open attachment preview">
                    <img class="attach" src={unit.url} alt="attachment" loading="lazy" />
                  </button>
                {/if}
              {/each}
            {/if}
          </MessageBody>
          {#if actionable && turn.message}
            <MessageActions message={turn.message} user={userBubble} {id} question={questions.get(turn.id)} {readQuestion} {onbookmark} {saving} />
          {/if}
        </div>
      {/if}
    {/each}
    </div>
    {#if expansion && renderCount < blocks.length}<div bind:this={sentinel}></div>{/if}
    {#if footer && renderCount >= blocks.length}{@render footer()}{/if}
  </article>

  {#if pendingEnd || hasMore || showScrollBottom}
    <button
      class="scroll-bottom"
      type="button"
      disabled={pendingEnd}
      aria-busy={pendingEnd}
      aria-label={pendingEnd ? $t('common.loading') : 'Scroll to latest message'}
      title={pendingEnd ? $t('common.loading') : 'Scroll to latest message'}
      onclick={scrollToBottom}
    >
      <svg viewBox="0 0 24 24" aria-hidden="true">
        {#if pendingEnd}
          <g fill="currentColor" stroke="none">
            <circle cx="5" cy="12" r="2" />
            <circle cx="12" cy="12" r="2" />
            <circle cx="19" cy="12" r="2" />
          </g>
        {:else}
          <path d="M12 5v14m0 0 7-7m-7 7-7-7" />
        {/if}
      </svg>
    </button>
  {/if}
</div>

<svelte:window onkeydown={onKeydown} onscroll={updateScrollBottomButton} onresize={updateScrollBottomButton} />

{#if previewImage}
  <button class="image-preview-backdrop" type="button" aria-label="Close attachment preview" onclick={() => (previewImage = null)}>
    <img class="image-preview" src={previewImage} alt="attachment preview" />
  </button>
{/if}

<style>
  .deep-target { animation: highlight 2.4s ease-out; border-radius: var(--radius-md); }
  @keyframes highlight {
    0%, 50% { background: var(--color-bg-hover); box-shadow: 0 0 0 5px var(--color-bg-hover); }
    100% { background: transparent; box-shadow: none; }
  }
  .msg.actionable { margin-bottom: 0; }
  .thread-view {
    display: flex;
    justify-content: center;
    gap: var(--space-4);
    width: 100%;
    font-size: 0.86rem;
  }

  .prompt-nav {
    position: fixed;
    left: 16px;
    top: 50%;
    transform: translateY(-50%);
    z-index: 20;
  }

  /* flex row: bars + popup sit side-by-side with no gap to cross */
  .nav-inner {
    display: flex;
    flex-direction: row;
    align-items: center;
    gap: 0;
  }

  /* vertical strip of bars */
  .bar-track {
    max-height: 80vh;
    overflow-y: auto;
    overscroll-behavior: contain;
    scrollbar-width: none;
    display: flex;
    flex-direction: column;
    gap: 4px;
    align-items: flex-start;
    width: 40px;
    flex: 0 0 40px;
    box-sizing: border-box;
    padding: var(--space-2) var(--space-2) var(--space-2) 0;
    /* extend hit area so mouse can bridge into the popup */
    cursor: default;
  }

  .bar-item {
    flex-shrink: 0;
    display: block;
    height: 3px;
    width: 20px;
    background: var(--color-border);
    border: none;
    border-radius: 2px;
    padding: 0;
    cursor: pointer;
    transition: width 0.15s ease, background 0.15s ease;
  }

  .bar-item.marked { position: relative; background: var(--color-text-muted); }
  .bar-track.personal { padding-left: 11px; width: 51px; flex-basis: 51px; }
  .star { width: 12px; height: 12px; color: var(--color-text-muted); }
  .bar-item .star { position: absolute; width: 7px; height: 7px; top: -2px; left: -10px; }
  .star-slot { flex: 0 0 12px; display: inline-flex; align-self: center; }
  .filters {
    position: sticky;
    top: calc(-1 * var(--space-2));
    padding-top: var(--space-2);
    margin-top: calc(-1 * var(--space-2));
    background: var(--color-bg-elevated);
    display: flex;
    gap: 4px;
    padding-bottom: var(--space-2);
    border-bottom: 1px solid var(--color-border);
    margin-bottom: 4px;
  }
  .filters button {
    flex: 1;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 5px;
    border-radius: var(--radius-md);
    border: 0;
    padding: 6px;
    font-size: .8rem;
    background: transparent;
    color: var(--color-text-muted);
    cursor: pointer;
  }
  .filters button[aria-pressed=true] { background: var(--color-bg-hover); color: var(--color-text); }

  .bar-item.active {
    width: 32px;
    background: var(--color-text-subtle);
  }

  .bar-item:hover {
    width: 32px;
    background: var(--color-text-muted);
  }

  /* popup hidden by default, shown when nav-inner is hovered */
  .prompt-popup {
    display: none;
    flex-direction: column;
    gap: 2px;
    width: min(280px, 40vw);
    max-height: min(64vh, 520px);
    overflow-y: auto;
    overscroll-behavior: contain;
    background: var(--color-bg-elevated);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-sm);
    padding: var(--space-2);
    scrollbar-width: thin;
    scrollbar-color: var(--color-text-subtle) transparent;
  }

  .prompt-popup.personal { width: min(300px, 85vw); }
  .prompt-popup.personal .popup-item { padding-inline: var(--space-1); }

  .prompt-popup::-webkit-scrollbar {
    width: 8px;
  }

  .prompt-popup::-webkit-scrollbar-track {
    background: transparent;
  }

  .prompt-popup::-webkit-scrollbar-thumb {
    background: var(--color-text-subtle);
    border-radius: var(--radius-full);
  }

  .nav-inner:hover .prompt-popup, .nav-inner:focus-within .prompt-popup {
    display: flex;
  }

  .popup-item {
    flex-shrink: 0;
    display: flex;
    align-items: baseline;
    gap: var(--space-2);
    width: 100%;
    padding: 0.38rem var(--space-3);
    background: transparent;
    border: none;
    border-radius: var(--radius-md);
    cursor: pointer;
    text-align: left;
  }

  .popup-item:hover,
  .popup-item.active {
    background: var(--color-bg-hover);
  }

  .popup-index {
    flex-shrink: 0;
    font-size: var(--text-xs);
    color: var(--color-text-subtle);
    width: 1.4rem;
    text-align: right;
  }

  .popup-preview {
    flex: 1;
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
    font-size: var(--text-sm);
    color: var(--color-text-muted);
  }

  .popup-item:hover .popup-preview,
  .popup-item.active .popup-preview {
    color: var(--color-text);
  }

  .messages {
    flex: 1;
    min-width: 0;
    max-width: 840px;
    margin: 0 auto;
  }

  .original-message { max-height: 65vh; overflow: auto; white-space: pre-wrap; overflow-wrap: anywhere; }

  .scroll-bottom {
    position: fixed;
    left: 50%;
    bottom: calc(var(--space-6) + env(safe-area-inset-bottom));
    z-index: 30;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 40px;
    height: 40px;
    transform: translateX(-50%);
    border: 1px solid rgba(0, 0, 0, 0.12);
    border-radius: var(--radius-full);
    background: rgba(255, 255, 255, 0.92);
    color: var(--color-text);
    box-shadow: 0 8px 22px rgba(0, 0, 0, 0.14);
    cursor: pointer;
    backdrop-filter: blur(10px);
    transition: transform 0.15s ease, box-shadow 0.15s ease, background 0.15s ease;
  }

  .scroll-bottom:disabled { cursor: progress; }

  .scroll-bottom:enabled:hover {
    transform: translateX(-50%) translateY(-1px);
    background: var(--color-bg-elevated);
    box-shadow: 0 10px 26px rgba(0, 0, 0, 0.18);
  }

  .scroll-bottom:focus-visible {
    outline: 2px solid var(--color-primary);
    outline-offset: 3px;
  }

  .scroll-bottom svg {
    width: 23px;
    height: 23px;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .title-row {
    display: flex;
    align-items: center;
    justify-content: center;
    gap: var(--space-2);
    min-width: 0;
    position: relative;
  }

  .title-action-slot {
    display: none;
    flex: 0 0 auto;
    align-self: flex-start;
    margin-top: -0.35rem;
  }

  .earlier-status {
    min-height: 1.5rem;
    line-height: 1.5rem;
    color: var(--color-text-muted);
    font-size: 0.875rem;
    text-align: center;
  }

  .thread-head h1 {
    font-size: clamp(1.25rem, 1.55vw, 1.55rem);
    flex: 1;
    min-width: 0;
    margin-bottom: var(--space-3);
    text-align: center;
    font-weight: 650;
    line-height: 1.16;
    max-width: 100%;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .edit-title {
    flex-shrink: 0;
    margin-top: 0.35rem;
    padding: var(--space-1);
    background: transparent;
    border: none;
    color: var(--color-text-subtle);
    cursor: pointer;
    font-size: var(--text-sm);
    opacity: 0;
    transition: opacity 0.15s ease, color 0.15s ease;
  }

  .title-row:hover .edit-title,
  .edit-title:focus-visible {
    opacity: 1;
  }

  .edit-title:hover {
    color: var(--color-text);
  }

  .title-edit {
    display: grid;
    grid-template-columns: minmax(0, 1fr) auto auto;
    gap: var(--space-2);
    margin-bottom: var(--space-3);
    max-width: 760px;
    margin-left: auto;
    margin-right: auto;
  }

  .title-edit input {
    min-width: 0;
    padding: 0.45rem var(--space-3);
    background: var(--color-bg-elevated);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-md);
    color: var(--color-text);
    font-family: inherit;
    font-size: 0.95rem;
    font-weight: 500;
  }

  .title-action {
    padding: 0.45rem var(--space-3);
    border: 1px solid var(--color-primary);
    border-radius: var(--radius-md);
    background: var(--color-primary);
    color: var(--color-primary-contrast);
    cursor: pointer;
    font-size: 0.82rem;
  }

  .title-action.ghost {
    border-color: var(--color-border);
    background: transparent;
    color: var(--color-text-muted);
  }

  .title-action:disabled {
    opacity: 0.5;
    cursor: default;
  }

  .thread-meta {
    display: flex;
    flex-direction: column;
    align-items: center;
    width: 100%;
    max-width: 100%;
    margin: 0 auto var(--space-6);
    gap: 0.45rem;
  }

  .byline {
    display: flex;
    justify-content: center;
    flex-wrap: wrap;
    gap: 0.4rem;
    align-items: center;
    color: var(--color-text-muted);
    font-size: 0.82rem;
    line-height: 1.2;
    text-align: center;
  }

  .owner-link {
    display: inline-flex;
    align-items: center;
    gap: 0.4rem;
    color: inherit;
    text-decoration: none;
  }

  .owner-link:hover .owner,
  .owner-link:hover .handle {
    color: var(--color-text);
  }

  .avatar {
    width: 1.45rem;
    height: 1.45rem;
    border-radius: var(--radius-full);
    object-fit: cover;
    border: 1px solid var(--color-border);
  }

  .owner {
    color: var(--color-text);
    font-weight: 600;
  }

  .dot {
    color: var(--color-text-subtle);
  }

  .handle {
    font-family: inherit;
  }

  .mode {
    text-transform: uppercase;
    letter-spacing: 0.04em;
    font-size: var(--text-xs);
    padding: 1px 6px;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-sm);
    color: var(--color-accent);
  }

  .msg {
    scroll-margin-top: calc(var(--topbar-height) + var(--space-2));
    min-width: 0;
    max-width: 100%;
    margin-bottom: 2rem;
  }

  .attach-grid {
    display: flex;
    flex-wrap: wrap;
    justify-content: flex-end;
    gap: var(--space-2);
    width: 100%;
    margin-bottom: var(--space-2);
  }

  .attach-button {
    display: block;
    width: 80px;
    height: 80px;
    padding: 0;
    background: transparent;
    border: none;
    cursor: zoom-in;
  }

  .attach {
    display: block;
    width: 80px;
    height: 80px;
    object-fit: cover;
    border-radius: var(--radius-md);
    border: 1px solid var(--color-border);
    background: var(--color-bg-inset);
  }

  .msg :global(.assistant .attach-button),
  .msg :global(.assistant .attach) {
    width: auto;
    height: auto;
    max-width: min(320px, 100%);
    max-height: 320px;
    object-fit: contain;
  }

  .image-preview-backdrop {
    position: fixed;
    inset: 0;
    z-index: 100;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: var(--space-6);
    background: rgba(0, 0, 0, 0.72);
    border: none;
    cursor: zoom-out;
  }

  .image-preview {
    max-width: min(960px, 92vw);
    max-height: 88vh;
    object-fit: contain;
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-lg);
  }

  .mobile-nav { display: none; }
  @media (max-width: 1180px) {
    .prompt-nav { left: 2px; }
    .bar-track { display: none; }
    .mobile-nav { display: block; }
    .nav-inner:not(.mobile-open) .prompt-popup { display: none; }
    .mobile-open .prompt-popup { display: flex; }
  }

  @media (max-width: 880px) {
    .thread-view {
      font-size: 0.95rem;
    }

    .title-row {
      display: grid;
      grid-template-columns: 2rem minmax(0, 1fr) 2rem;
      gap: var(--space-2);
    }

    .thread-head h1 {
      grid-column: 2;
      font-size: 1.32rem;
    }

    .byline {
      font-size: 0.85rem;
    }

    .edit-title {
      display: none;
    }

    .title-action-slot {
      display: block;
      grid-column: 3;
    }
  }
</style>
