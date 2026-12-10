<script lang="ts">
  import { t } from '$lib/stores/locale';
  import { providerMeta } from '$lib/providers/registry';
  import { copyToClipboard, timeAgo } from '$lib/utils';
  import type { MemoryDetail } from '$lib/api/types';

  let {
    memory,
    mobile = false
  }: {
    memory: MemoryDetail;
    mobile?: boolean;
  } = $props();

  const providerLabel = $derived(providerMeta(memory.provider)?.label ?? memory.provider);
  const kindLabel = $derived.by(() => {
    if (memory.kind === 'session_summary') return $t('memories.kindSessionSummary');
    if (memory.kind === 'index') return $t('memories.kindIndex');
    return $t('memories.kindTopic');
  });

  let copied = $state('');
  let copyTimer: ReturnType<typeof setTimeout> | undefined;
  let menuOpen = $state(false);
  let mobileOpen = $state(false);
  let mobileSubmenu = $state<'copy' | 'export' | null>(null);
  let menuRoot = $state<HTMLDivElement>();
  let mobileRoot = $state<HTMLDivElement>();

  async function copy(text: string | null | undefined, key: string) {
    if (!text) return;
    if (await copyToClipboard(text)) {
      copied = key;
      clearTimeout(copyTimer);
      copyTimer = setTimeout(() => {
        copied = '';
      }, 1500);
    }
  }

  function safeRepoUrl(repoUrl: string | null | undefined): string | null {
    const value = (repoUrl ?? '').trim();
    if (!value) return null;
    try {
      const parsed = new URL(value);
      return parsed.protocol === 'http:' || parsed.protocol === 'https:' ? parsed.href : null;
    } catch {
      return null;
    }
  }

  function memoryUrl(): string {
    return `${location.origin}/memories/${encodeURIComponent(memory.public_id)}`;
  }

  function exportUrl(extension: 'md' | 'json'): string {
    return `/memories/${encodeURIComponent(memory.public_id)}.${extension}`;
  }

  function openExport(extension: 'md' | 'json') {
    const url = exportUrl(extension);
    const opened = window.open(url, '_blank', 'noopener,noreferrer');
    if (!opened) {
      location.href = url;
    }
  }

  function copyMemoryUrl(e?: MouseEvent) {
    e?.stopPropagation();
    void copy(memoryUrl(), 'memory-url');
  }

  function exportMarkdown() {
    menuOpen = false;
    closeMobileMenu();
    openExport('md');
  }

  function exportJSON() {
    menuOpen = false;
    closeMobileMenu();
    openExport('json');
  }

  function toggleMobileMenu() {
    mobileOpen = !mobileOpen;
    if (!mobileOpen) mobileSubmenu = null;
  }

  function closeMobileMenu() {
    mobileOpen = false;
    mobileSubmenu = null;
  }

  function toggleMobileSubmenu(next: 'copy' | 'export') {
    mobileSubmenu = mobileSubmenu === next ? null : next;
  }

  function onKeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      menuOpen = false;
      closeMobileMenu();
    }
  }

  function onWindowClick(e: MouseEvent) {
    if (mobileOpen && mobileRoot && !mobileRoot.contains(e.target as Node)) closeMobileMenu();
    if (menuOpen && menuRoot && !menuRoot.contains(e.target as Node)) menuOpen = false;
  }
</script>

{#snippet InfoIcon(kind: 'repo' | 'kind' | 'provider' | 'file' | 'clock' | 'thread')}
  <span class="info-icon" aria-hidden="true">
    {#if kind === 'repo'}
      <svg viewBox="0 0 16 16">
        <path d="M4 2.75h6.25A1.75 1.75 0 0 1 12 4.5v8.75H5.5A1.5 1.5 0 0 1 4 11.75v-9Z" />
        <path d="M5.5 13.25A1.5 1.5 0 0 1 4 11.75V4.5A1.75 1.75 0 0 1 5.75 2.75" />
        <path d="M6.25 5.5h3.5M6.25 7.5h3" />
      </svg>
    {:else if kind === 'kind'}
      <svg viewBox="0 0 16 16">
        <path d="M4.25 2.75h7.5v10.5L8 10.65l-3.75 2.6V2.75Z" />
      </svg>
    {:else if kind === 'provider'}
      <svg viewBox="0 0 16 16">
        <path d="M8 2.5 13 13H3L8 2.5Z" />
      </svg>
    {:else if kind === 'file'}
      <svg viewBox="0 0 16 16">
        <path d="M4 2.75h5.25L12 5.5v7.75H4z" />
        <path d="M9.25 2.75V5.5H12" />
      </svg>
    {:else if kind === 'clock'}
      <svg viewBox="0 0 16 16">
        <circle cx="8" cy="8" r="5.5" />
        <path d="M8 5v3.25l2.25 1.35" />
      </svg>
    {:else}
      <svg viewBox="0 0 16 16">
        <path d="M3.25 4.25A2.25 2.25 0 0 1 5.5 2h5A2.25 2.25 0 0 1 12.75 4.25v3.5A2.25 2.25 0 0 1 10.5 10h-3l-3.25 2.5V10A2.25 2.25 0 0 1 2 7.75v-3.5Z" />
      </svg>
    {/if}
  </span>
{/snippet}

{#snippet MenuIcon(kind: 'copy' | 'id' | 'markdown' | 'json' | 'lock' | 'link')}
  <span class="mobile-menu-icon" aria-hidden="true">
    {#if kind === 'copy'}
      <svg viewBox="0 0 24 24">
        <rect width="13" height="13" x="8" y="8" rx="2" />
        <path d="M16 8V5.5A1.5 1.5 0 0 0 14.5 4h-9A1.5 1.5 0 0 0 4 5.5v9A1.5 1.5 0 0 0 5.5 16H8" />
      </svg>
    {:else if kind === 'id'}
      <svg viewBox="0 0 24 24">
        <path d="M8 5H6a2 2 0 0 0-2 2v2a2 2 0 0 1-2 2 2 2 0 0 1 2 2v4a2 2 0 0 0 2 2h2" />
        <path d="M16 5h2a2 2 0 0 1 2 2v2a2 2 0 0 0 2 2 2 2 0 0 0-2 2v4a2 2 0 0 1-2 2h-2" />
      </svg>
    {:else if kind === 'markdown' || kind === 'json'}
      <svg viewBox="0 0 24 24">
        <path d="M6 3.5h8l4 4V20.5H6z" />
        <path d="M14 3.5V8h4" />
        {#if kind === 'json'}
          <path d="M10 12.5 8.5 14 10 15.5M14 12.5l1.5 1.5L14 15.5" />
        {:else}
          <path d="M8.5 15.5v-3l1.7 2 1.7-2v3M14 12.5v3h1.5" />
        {/if}
      </svg>
    {:else if kind === 'lock'}
      <svg viewBox="0 0 24 24">
        <rect width="15" height="10" x="4.5" y="10" rx="2" />
        <path d="M8 10V7a4 4 0 0 1 8 0v3" />
      </svg>
    {:else}
      <svg viewBox="0 0 24 24">
        <path d="M10.5 13.5a3.5 3.5 0 0 0 5 0l3-3a3.5 3.5 0 0 0-5-5l-1 1" />
        <path d="M13.5 10.5a3.5 3.5 0 0 0-5 0l-3 3a3.5 3.5 0 0 0 5 5l1-1" />
      </svg>
    {/if}
  </span>
{/snippet}

<svelte:window onclick={onWindowClick} onkeydown={onKeydown} />

{#snippet SidebarPanel()}
  <div class="top-panel">
    <div class="top-actions">
      <div class="row badges">
        <span class="share-pill readonly-pill">
          <svg class="share-icon" viewBox="0 0 24 24" aria-hidden="true">
            <rect width="14" height="10" x="5" y="11" rx="2" />
            <path d="M8.5 11V7.5a3.5 3.5 0 0 1 7 0V11" />
          </svg>
          <span>{$t('memories.privateOnly')}</span>
        </span>
        <button
          class="copy-url-button"
          type="button"
          title={$t('memories.copyLink')}
          aria-label={$t('memories.copyLink')}
          onclick={copyMemoryUrl}
        >
          {#if copied === 'memory-url'}
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <path d="m5 12 5 5L20 7" />
            </svg>
          {:else}
            <svg viewBox="0 0 24 24" aria-hidden="true">
              <rect width="14" height="14" x="8" y="8" rx="2" />
              <path d="M4 16c-1.1 0-2-.9-2-2V4c0-1.1.9-2 2-2h10c1.1 0 2 .9 2 2" />
            </svg>
          {/if}
        </button>
        {#if copied === 'memory-url'}
          <span class="copied-text">{$t('common.copied')}</span>
        {/if}
      </div>

      <div class="menu-wrap" bind:this={menuRoot}>
        <button
          class="menu-button"
          type="button"
          aria-label={$t('detail.moreActions')}
          aria-haspopup="menu"
          aria-expanded={menuOpen}
          onclick={() => (menuOpen = !menuOpen)}
        >
          ⋯
        </button>
        {#if menuOpen}
          <div class="actions-menu" role="menu">
            <button class="menu-item" role="menuitem" onclick={exportMarkdown}>
              <span class="menu-icon">▣</span>
              <span>{$t('detail.exportMarkdown')}</span>
            </button>
            <button class="menu-item" role="menuitem" onclick={exportJSON}>
              <span class="menu-icon">{'{}'}</span>
              <span>{$t('detail.exportJson')}</span>
            </button>
            <button
              class="menu-item"
              role="menuitem"
              onclick={() => {
                menuOpen = false;
                void copy(memory.public_id, 'id');
              }}
            >
              <span class="menu-icon">#</span>
              <span>{copied === 'id' ? $t('common.copied') : $t('memories.copyMemoryId')}</span>
            </button>
          </div>
        {/if}
      </div>
    </div>

    <div class="status">
      {#if memory.repo}
        {@const repoUrl = safeRepoUrl(memory.repo_url)}
        {#if repoUrl}
          <div class="info-row" title={memory.repo}>
            {@render InfoIcon('repo')}<a class="info-link" href={repoUrl} target="_blank" rel="noreferrer">{memory.repo}</a>
          </div>
        {:else}
          <div class="info-row" title={memory.repo}>
            {@render InfoIcon('repo')}<span>{memory.repo}</span>
          </div>
        {/if}
      {/if}

      <div class="info-row" class:kind-summary-row={memory.kind === 'session_summary'} title={kindLabel}>
        {@render InfoIcon('kind')}<span>{kindLabel}</span>
      </div>

      {#if providerLabel}
        <div class="info-row" title={providerLabel}>
          {@render InfoIcon('provider')}<span>{providerLabel}</span>
        </div>
      {/if}

      {#if memory.relative_path}
        <div class="info-row" title={memory.relative_path}>
          {@render InfoIcon('file')}<span>{memory.relative_path}</span>
        </div>
      {/if}

      <div class="info-row" title={`${$t('memories.updatedAt')}: ${memory.content_updated_at}`}>
        {@render InfoIcon('clock')}<span>{$t('memories.updatedAt')} {timeAgo(memory.content_updated_at)}</span>
      </div>

      {#if memory.origin_thread_url}
        <div class="info-row" title={memory.origin_provider_thread_id || memory.origin_thread_url}>
          {@render InfoIcon('thread')}<a class="info-link" href={memory.origin_thread_url}>{$t('memories.openOriginThread')}</a>
        </div>
      {/if}
    </div>

    {#if memory.kind === 'session_summary'}
      <p class="sidebar-note">{$t('memories.sessionSummaryNotice')}</p>
    {/if}
  </div>
{/snippet}

{#snippet MobileMenu()}
  <div class="mobile-menu">
    <div class="mobile-menu-section">
      <button class="mobile-menu-row has-drawer" class:active={mobileSubmenu === 'copy'} type="button" onclick={() => toggleMobileSubmenu('copy')}>
        {@render MenuIcon('copy')}
        <span class="mobile-menu-label">{$t('detail.copyMenu')}</span>
        <span class="mobile-row-chev">›</span>
      </button>
      <button class="mobile-menu-row has-drawer" class:active={mobileSubmenu === 'export'} type="button" onclick={() => toggleMobileSubmenu('export')}>
        {@render MenuIcon('markdown')}
        <span class="mobile-menu-label">{$t('detail.export')}</span>
        <span class="mobile-row-chev">›</span>
      </button>
    </div>

    {#if mobileSubmenu === 'copy'}
      <div class="mobile-submenu copy-submenu" role="menu" aria-label={$t('detail.copyMenu')}>
        <button class="mobile-menu-row" type="button" onclick={(e) => copyMemoryUrl(e)} role="menuitem">
          {@render MenuIcon('link')}
          <span class="mobile-menu-label">{copied === 'memory-url' ? $t('common.copied') : $t('memories.memoryUrl')}</span>
        </button>
        <button class="mobile-menu-row" type="button" onclick={() => void copy(memory.public_id, 'id')} role="menuitem">
          {@render MenuIcon('id')}
          <span class="mobile-menu-label">{copied === 'id' ? $t('common.copied') : $t('memories.memoryId')}</span>
        </button>
      </div>
    {:else if mobileSubmenu === 'export'}
      <div class="mobile-submenu export-submenu" role="menu" aria-label={$t('detail.export')}>
        <button class="mobile-menu-row" type="button" onclick={exportMarkdown} role="menuitem">
          {@render MenuIcon('markdown')}
          <span class="mobile-menu-label">Markdown</span>
        </button>
        <button class="mobile-menu-row" type="button" onclick={exportJSON} role="menuitem">
          {@render MenuIcon('json')}
          <span class="mobile-menu-label">JSON</span>
        </button>
      </div>
    {/if}

    <div class="mobile-menu-section mobile-facts">
      {#if memory.repo}
        {@const repoUrl = safeRepoUrl(memory.repo_url)}
        <div class="mobile-fact-row" title={memory.repo}>
          {@render InfoIcon('repo')}
          {#if repoUrl}
            <a class="mobile-fact-link" href={repoUrl} target="_blank" rel="noreferrer">{memory.repo}</a>
          {:else}
            <span>{memory.repo}</span>
          {/if}
        </div>
      {/if}
      <div class="mobile-fact-row" title={kindLabel}>
        {@render InfoIcon('kind')}<span>{kindLabel}</span>
      </div>
      {#if providerLabel}
        <div class="mobile-fact-row" title={providerLabel}>
          {@render InfoIcon('provider')}<span>{providerLabel}</span>
        </div>
      {/if}
      {#if memory.relative_path}
        <div class="mobile-fact-row" title={memory.relative_path}>
          {@render InfoIcon('file')}<span>{memory.relative_path}</span>
        </div>
      {/if}
      <div class="mobile-fact-row" title={memory.content_updated_at}>
        {@render InfoIcon('clock')}<span>{timeAgo(memory.content_updated_at)}</span>
      </div>
      {#if memory.origin_thread_url}
        <div class="mobile-fact-row" title={memory.origin_provider_thread_id || memory.origin_thread_url}>
          {@render InfoIcon('thread')}
          <a class="mobile-fact-link" href={memory.origin_thread_url} onclick={closeMobileMenu}>{$t('memories.openOriginThread')}</a>
        </div>
      {/if}
    </div>

    <div class="mobile-menu-section">
      <div class="mobile-fact-row muted-fact">
        {@render MenuIcon('lock')}
        <span>{$t('memories.privateOnly')}</span>
      </div>
      {#if memory.kind === 'session_summary'}
        <p class="mobile-note">{$t('memories.sessionSummaryNotice')}</p>
      {/if}
    </div>
  </div>
{/snippet}

{#if mobile}
  <div class="mobile-sidebar" bind:this={mobileRoot}>
    <button
      class="mobile-sidebar-trigger"
      class:active={mobileOpen}
      type="button"
      aria-label={$t('detail.moreActions')}
      aria-haspopup="dialog"
      aria-expanded={mobileOpen}
      onclick={toggleMobileMenu}
    >
      ⋯
    </button>
    {#if mobileOpen}
      <div class="mobile-sidebar-panel" role="dialog" aria-label={$t('detail.moreActions')}>
        {@render MobileMenu()}
      </div>
    {/if}
  </div>
{:else}
  <aside class="sidebar">
    {@render SidebarPanel()}
  </aside>
{/if}

<style>
  .sidebar {
    width: 260px;
    flex-shrink: 0;
    display: flex;
    flex-direction: column;
    gap: var(--space-6);
    font-family: var(--font-mono);
    position: sticky;
    top: calc(var(--topbar-height) + var(--space-6));
    align-self: flex-start;
  }

  .mobile-sidebar {
    position: relative;
    display: none;
    flex: 0 0 auto;
    margin-bottom: var(--space-3);
  }

  .mobile-sidebar-trigger {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 2rem;
    height: 2rem;
    padding: 0;
    border: 1px solid transparent;
    border-radius: var(--radius-md);
    background: transparent;
    color: var(--color-text-muted);
    font-size: 1.15rem;
    line-height: 1;
    cursor: pointer;
  }

  .mobile-sidebar-trigger:hover,
  .mobile-sidebar-trigger.active {
    border-color: var(--color-border);
    background: color-mix(in srgb, var(--color-bg-inset) 72%, var(--color-bg));
    color: var(--color-text);
  }

  .mobile-sidebar-panel {
    position: absolute;
    top: calc(100% + var(--space-2));
    right: 0.35rem;
    z-index: 45;
    width: min(14rem, calc(100vw - var(--space-8)));
  }

  .mobile-menu {
    position: relative;
    overflow: visible;
    background: var(--color-bg-elevated);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-sm);
    font-family: var(--font-mono);
  }

  .mobile-menu-section {
    padding: var(--space-1);
  }

  .mobile-menu-section + .mobile-menu-section {
    border-top: 1px solid var(--color-border);
  }

  .mobile-menu-row,
  .mobile-fact-row {
    display: grid;
    grid-template-columns: 1.05rem minmax(0, 1fr);
    align-items: center;
    column-gap: 0.45rem;
    width: 100%;
    min-height: 1.95rem;
    padding: 0.28rem var(--space-2);
    color: var(--color-text);
    font-size: 0.76rem;
    line-height: 1.15;
    text-align: left;
  }

  .mobile-menu-row {
    border: none;
    border-radius: var(--radius-md);
    background: transparent;
    cursor: pointer;
  }

  .mobile-menu-row:hover,
  .mobile-menu-row.active {
    background: var(--color-bg-hover);
  }

  .mobile-menu-label,
  .mobile-fact-row span:last-child,
  .mobile-fact-link {
    min-width: 0;
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .mobile-menu-row.has-drawer {
    grid-template-columns: 1.05rem minmax(0, 1fr) 0.5rem;
  }

  .mobile-row-chev {
    color: var(--color-text-muted);
    font-size: 1.15rem;
    line-height: 1;
    justify-self: end;
  }

  .mobile-submenu {
    position: absolute;
    right: calc(100% - 0.35rem);
    z-index: 50;
    width: 8.5rem;
    padding: var(--space-1);
    background: var(--color-bg-elevated);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-sm);
  }

  .copy-submenu {
    top: 0.35rem;
  }

  .export-submenu {
    top: 2.65rem;
  }

  .mobile-facts {
    padding-top: var(--space-2);
    padding-bottom: var(--space-2);
  }

  .mobile-fact-row {
    min-height: 1.7rem;
    padding-top: 0.14rem;
    padding-bottom: 0.14rem;
    color: var(--color-text);
  }

  .muted-fact {
    color: var(--color-text-muted);
  }

  .mobile-fact-row .info-icon {
    color: currentColor;
  }

  .mobile-fact-row .info-icon svg {
    width: 1rem;
    height: 1rem;
    stroke-width: 1.8;
  }

  .mobile-fact-link {
    color: inherit;
    text-decoration: none;
  }

  .mobile-fact-link:hover {
    color: var(--color-link);
    text-decoration: underline;
    text-underline-offset: 2px;
  }

  .mobile-note {
    margin: var(--space-1) var(--space-2) var(--space-2);
    color: var(--color-text-muted);
    font-family: var(--font-sans);
    font-size: 0.72rem;
    line-height: 1.45;
  }

  .mobile-menu-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 1rem;
    height: 1rem;
    color: currentColor;
  }

  .mobile-menu-icon svg {
    width: 1rem;
    height: 1rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.8;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .row {
    display: flex;
    gap: var(--space-2);
    flex-wrap: wrap;
    position: relative;
  }

  .top-panel {
    display: flex;
    flex-direction: column;
    gap: var(--space-4);
    padding: var(--space-4);
    background: var(--color-bg);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: none;
  }

  .top-actions {
    position: relative;
    display: flex;
    align-items: flex-start;
    justify-content: space-between;
    gap: var(--space-2);
  }

  .top-actions .badges {
    position: static;
    min-width: 0;
    align-items: center;
  }

  .share-pill {
    display: inline-flex;
    align-items: center;
    gap: var(--space-1);
    min-height: 1.45rem;
    padding: 0 var(--space-2);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-md);
    background: color-mix(in srgb, var(--color-bg-inset) 72%, var(--color-bg));
    color: var(--color-text-muted);
    font-size: 0.72rem;
    font-weight: 500;
    line-height: 1;
  }

  .readonly-pill {
    cursor: default;
  }

  .share-icon {
    width: 0.82rem;
    height: 0.82rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.7;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .copy-url-button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 1.45rem;
    height: 1.45rem;
    padding: 0;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-sm);
    background: color-mix(in srgb, var(--color-bg-inset) 72%, var(--color-bg));
    color: var(--color-text-muted);
    cursor: pointer;
  }

  .copy-url-button:hover {
    background: var(--color-bg-hover);
    color: var(--color-text);
  }

  .copy-url-button svg {
    width: 0.9rem;
    height: 0.9rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.6;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .copied-text {
    align-self: center;
    color: var(--color-text-muted);
    font-size: 0.72rem;
    line-height: 1;
  }

  .menu-wrap {
    position: relative;
    flex: 0 0 auto;
  }

  .menu-button {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 2rem;
    height: 2rem;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-md);
    background: color-mix(in srgb, var(--color-bg-inset) 72%, var(--color-bg));
    color: var(--color-text);
    font-size: 1.1rem;
    line-height: 1;
    cursor: pointer;
  }

  .menu-button:hover,
  .menu-button[aria-expanded='true'] {
    border-color: var(--color-border-strong);
    background: var(--color-bg-hover);
  }

  .actions-menu {
    position: absolute;
    top: calc(100% + var(--space-2));
    right: 0;
    z-index: 35;
    width: 210px;
    padding: var(--space-1);
    background: var(--color-bg-elevated);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    box-shadow: var(--shadow-sm);
  }

  .menu-item {
    display: grid;
    grid-template-columns: 1.35rem minmax(0, 1fr);
    align-items: center;
    gap: var(--space-2);
    width: 100%;
    padding: 0.38rem var(--space-2);
    border: none;
    border-radius: var(--radius-md);
    background: transparent;
    color: var(--color-text);
    font-size: 0.82rem;
    text-align: left;
    cursor: pointer;
  }

  .menu-item:hover {
    background: var(--color-bg-hover);
  }

  .menu-icon {
    display: inline-flex;
    justify-content: center;
    color: var(--color-text-muted);
    font-family: var(--font-mono);
    font-size: 0.82rem;
  }

  .status {
    display: flex;
    flex-direction: column;
    gap: 0.42rem;
    padding-top: var(--space-1);
  }

  .info-row {
    display: grid;
    grid-template-columns: 1.35rem minmax(0, 1fr);
    align-items: center;
    gap: var(--space-2);
    min-width: 0;
    color: var(--color-text-muted);
    font-size: 0.82rem;
    line-height: 1.25;
  }

  .info-row span:last-child {
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .kind-summary-row {
    color: var(--color-warning);
  }

  .kind-summary-row .info-icon {
    color: var(--color-warning);
  }

  .info-link {
    min-width: 0;
    overflow: hidden;
    color: inherit;
    text-decoration: none;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .info-link:hover {
    color: var(--color-link);
    text-decoration: underline;
    text-underline-offset: 2px;
  }

  .info-icon {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    width: 1rem;
    height: 1rem;
    color: var(--color-text-subtle);
  }

  .info-icon svg {
    width: 0.9rem;
    height: 0.9rem;
    fill: none;
    stroke: currentColor;
    stroke-width: 1.5;
    stroke-linecap: round;
    stroke-linejoin: round;
  }

  .sidebar-note {
    margin: 0;
    padding-top: var(--space-3);
    border-top: 1px solid var(--color-border);
    color: var(--color-text-muted);
    font-family: var(--font-sans);
    font-size: 0.74rem;
    line-height: 1.48;
  }

  @media (max-width: 1180px) {
    .mobile-sidebar {
      display: block;
    }
  }
</style>
