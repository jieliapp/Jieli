<script module lang="ts">
  const clock = new Intl.DateTimeFormat('sv-SE', {
    timeZone: 'Asia/Shanghai', dateStyle: 'short', timeStyle: 'medium', hourCycle: 'h23'
  });
</script>

<script lang="ts">
  import { t } from '$lib/stores/locale';
  import { copyToClipboard } from '$lib/utils';
  import type { ThreadMessage } from '$lib/api/types';
  import { messageMarkdown, type UserAnchor } from './normalize';

  let { message, user, id, question, readQuestion, onbookmark, saving }: {
    message: ThreadMessage;
    user: boolean;
    id: string;
    question?: UserAnchor;
    readQuestion: (anchor: UserAnchor) => Promise<string>;
    onbookmark?: (anchor: UserAnchor) => void;
    saving: boolean;
  } = $props();

  const timestamp = $derived(message.timestamp_ms);
  const date = $derived(typeof timestamp === 'number' && timestamp > 0 && Number.isFinite(new Date(timestamp).getTime())
    ? clock.format(timestamp) : '');
  let open = $state(false);
  let above = $state(false);
  let more = $state<HTMLButtonElement>();
  let actions: HTMLDivElement;
  let feedback = $state<'copied' | 'error' | null>(null);

  $effect(() => {
    if (!feedback) return;
    const timer = setTimeout(() => feedback = null, 1500);
    return () => clearTimeout(timer);
  });

  $effect(() => {
    if (!open) return;
    function dismiss(event: Event) {
      if (!actions.contains(event.target as Node)) open = false;
    }
    function escape(event: KeyboardEvent) {
      if (event.key === 'Escape') {
        open = false;
        more?.focus();
      }
    }
    document.addEventListener('pointerdown', dismiss);
    document.addEventListener('focusin', dismiss);
    document.addEventListener('keydown', escape);
    return () => {
      document.removeEventListener('pointerdown', dismiss);
      document.removeEventListener('focusin', dismiss);
      document.removeEventListener('keydown', escape);
    };
  });

  async function copy(kind: 'message' | 'link' | 'pair') {
    open = false;
    try {
      if (kind === 'pair' && question) {
        const pair = readQuestion(question).then(text =>
          `## ${$t('detail.question')}\n\n${text}\n\n## ${$t('detail.answer')}\n\n${messageMarkdown(message)}`);
        // Start the clipboard write during the gesture even for a paged-out question.
        if (typeof ClipboardItem !== 'undefined' && navigator.clipboard?.write) {
          const blob = pair.then(text => new Blob([text], { type: 'text/plain' }));
          await navigator.clipboard.write([new ClipboardItem({ 'text/plain': blob })]);
          feedback = 'copied';
          return;
        }
        feedback = await copyToClipboard(await pair) ? 'copied' : 'error';
      } else {
        const text = kind === 'link' ? `${location.origin}${location.pathname}?turn=${id}` : messageMarkdown(message);
        feedback = await copyToClipboard(text) ? 'copied' : 'error';
      }
    } catch {
      feedback = 'error';
    }
  }
</script>

<div class="actions" class:user class:shown={open || !!feedback} bind:this={actions}>
  <button type="button" aria-label={$t('common.copy')} title={$t('common.copy')} onclick={() => copy('message')}>
    <svg viewBox="0 0 24 24" aria-hidden="true">
      {#if feedback === 'copied'}
        <path d="m5 12 5 5L20 7" />
      {:else}
        <rect x="3" y="8" width="13" height="13" rx="3" />
        <path d="M8 8V6a3 3 0 0 1 3-3h7a3 3 0 0 1 3 3v7a3 3 0 0 1-3 3h-2" />
      {/if}
    </svg>
  </button>
  {#if !user}
    <button type="button" bind:this={more} title={$t('detail.more')} aria-label={$t('detail.more')}
      aria-expanded={open} aria-haspopup="menu" onclick={(event) => {
        above = window.innerHeight - event.currentTarget.getBoundingClientRect().bottom < 150;
        open = !open;
      }}>
      <svg viewBox="0 0 24 24" fill="currentColor" stroke="none" aria-hidden="true">
        {#each [5,12,19] as x}<circle cx={x} cy="12" r="1.7" />{/each}
      </svg>
    </button>
    {#if open}
      <div role="menu" class:above>
        {#if question && onbookmark}
          <button role="menuitem" disabled={saving} onclick={() => {
            open = false;
            if (question) onbookmark?.(question);
          }}>
            <svg viewBox="0 0 24 24" aria-hidden="true" fill={question.bookmarked ? 'currentColor' : 'none'}>
              <path d="m12 3 2.9 5.9 6.5.9-4.7 4.6 1.1 6.5-5.8-3.1-5.8 3.1 1.1-6.5-4.7-4.6 6.5-.9Z" />
            </svg>
            {$t(question.bookmarked ? 'detail.unbookmark' : 'detail.bookmark')}
          </button>
        {/if}
        <button role="menuitem" onclick={() => copy('link')}>
          <svg viewBox="0 0 24 24" aria-hidden="true"><path d="m9 15 6-6m-5 0 4-4a4 4 0 1 1 6 6l-4 4m-2 0-4 4a4 4 0 1 1-6-6l4-4" /></svg>
          {$t('detail.copyLink')}
        </button>
        {#if question}
          <button role="menuitem" onclick={() => copy('pair')}>
            <svg viewBox="0 0 24 24" aria-hidden="true"><path d="M4 4h13v10H9l-5 4zm8 14h5l4 3V9" /></svg>
            {$t('detail.copyPair')}
          </button>
        {/if}
      </div>
    {/if}
  {/if}
  {#if date}<time title={date}>{date.slice(11, 16)}</time>{/if}
  {#if feedback === 'error'}<span role="alert">{$t('detail.copyFailed')}</span>{/if}
</div>

<style>
  .actions {
    position: relative;
    display: flex;
    align-items: center;
    width: fit-content;
    height: 32px;
    margin-left: -6px;
    color: var(--color-text-subtle);
    font-size: .76rem;
    opacity: 0;
    pointer-events: none;
    transition: opacity .12s;
  }
  .user { margin-left: auto; margin-right: -6px; flex-direction: row-reverse; }
  :global(.msg:hover) .actions, :global(.msg.tapped) .actions, :global(.msg:focus-visible) .actions, :global(.msg:has(:focus-visible)) .actions, .actions:focus-within, .shown {
    opacity: 1;
    pointer-events: auto;
  }
  time { margin: 0 6px; font-variant-numeric: tabular-nums; }
  button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: inherit;
    width: 26px;
    height: 26px;
    border: 0;
    border-radius: 50%;
    padding: 0;
    background: transparent;
    cursor: pointer;
  }
  button:hover, button[aria-expanded=true] { background: var(--color-bg-hover); color: var(--color-text); }
  svg { width: 16px; height: 16px; fill: none; stroke: currentColor; stroke-width: 1.65; stroke-linecap: round; stroke-linejoin: round; }
  svg[fill=currentColor] { fill: currentColor; }
  svg[stroke=none] { stroke: none; }
  [role=menu] {
    position: absolute;
    top: 100%;
    left: 26px;
    z-index: 32;
    display: flex;
    flex-direction: column;
    width: max-content;
    padding: 5px;
    border-radius: 16px;
    border: 1px solid var(--color-border);
    background: var(--color-bg-elevated);
    box-shadow: var(--shadow-md);
    color: var(--color-text);
  }
  [role=menu].above { bottom: 100%; top: auto; }
  [role=menuitem] { justify-content: flex-start; width: auto; height: 36px; padding: 0 12px; gap: 9px; border-radius: 11px; font-size: .85rem; }
  [role=menuitem] svg { color: var(--color-text-muted); }
</style>
