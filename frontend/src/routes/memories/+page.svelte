<script lang="ts">
  import { onMount } from 'svelte';
  import { t } from '$lib/stores/locale';
  import { memoriesApi } from '$lib/api/memories';
  import { ApiError } from '$lib/api/client';
  import { providerMeta } from '$lib/providers/registry';
  import { timeAgo } from '$lib/utils';
  import type { MemoryListResult, MemorySummary, ProviderInfo } from '$lib/api/types';
  import MemoryCard from '$lib/components/memory/MemoryCard.svelte';
  import Button from '$lib/components/ui/Button.svelte';
  import Dropdown from '$lib/components/ui/Dropdown.svelte';
  import Spinner from '$lib/components/ui/Spinner.svelte';

  const AUTO_LOAD_PAGES = 2;

  let memories = $state<MemorySummary[]>([]);
  let indexes = $state<MemorySummary[]>([]);
  let total = $state(0);
  let pageSize = $state(20);
  let currentPage = $state(1);
  let loading = $state(true);
  let loadingMore = $state(false);
  let error = $state(false);
  let unauthorized = $state(false);
  let loadMoreError = $state(false);
  let autoLoadsRemaining = $state(AUTO_LOAD_PAGES);
  let manualLoadMode = $state(false);
  let sentinel = $state<HTMLDivElement | null>(null);

  let searchTerm = $state('');
  let repo = $state('');
  let provider = $state('');

  let repoOptions = $state<string[]>([]);
  let providerOptions = $state<ProviderInfo[]>([]);

  const repoSelectOptions = $derived([
    { value: '', label: $t('memories.filterRepo') },
    ...repoOptions.map((r) => ({ value: r, label: r }))
  ]);
  const providerSelectOptions = $derived([
    { value: '', label: $t('memories.filterProvider') },
    ...providerOptions.map((p) => ({ value: p.id, label: p.label }))
  ]);

  let debounce: ReturnType<typeof setTimeout> | undefined;
  let composing = false;
  let controller: AbortController | undefined;
  let observer: IntersectionObserver | undefined;
  let requestID = 0;

  const totalPages = $derived(Math.max(1, Math.ceil(total / pageSize)));
  const hasMore = $derived(currentPage < totalPages);
  const showMoreButton = $derived(hasMore && (manualLoadMode || autoLoadsRemaining <= 0 || loadMoreError));

  async function loadFacets() {
    try {
      const facets = await memoriesApi.facets();
      repoOptions = facets.repos ?? [];
      providerOptions = facets.providers ?? [];
      if (provider && !providerOptions.some((option) => option.id === provider)) provider = '';
    } catch {
      repoOptions = [];
      providerOptions = [];
    }
  }

  async function loadFirstPage() {
    loading = true;
    error = false;
    unauthorized = false;
    loadMoreError = false;
    manualLoadMode = false;
    autoLoadsRemaining = AUTO_LOAD_PAGES;
    currentPage = 1;
    controller?.abort();
    controller = new AbortController();
    const id = ++requestID;
    try {
      const res: MemoryListResult = await memoriesApi.list(
        { search: searchTerm, repo, provider, page: 1, page_size: pageSize },
        controller.signal
      );
      if (id !== requestID) return;
      memories = res.memories ?? [];
      indexes = res.indexes ?? [];
      total = res.total ?? memories.length;
      currentPage = res.page ?? 1;
      pageSize = res.page_size ?? pageSize;
    } catch (err) {
      if (id !== requestID) return;
      if (err instanceof ApiError && err.status === 401) unauthorized = true;
      else if ((err as Error).name !== 'AbortError') error = true;
    } finally {
      if (id === requestID) loading = false;
    }
  }

  async function loadNextPage(manual = false) {
    if (loading || loadingMore || !hasMore) return;
    if (!manual && (manualLoadMode || autoLoadsRemaining <= 0)) return;
    if (manual) manualLoadMode = true;
    loadingMore = true;
    loadMoreError = false;
    const nextPage = currentPage + 1;
    const id = requestID;
    try {
      const res: MemoryListResult = await memoriesApi.list({
        search: searchTerm,
        repo,
        provider,
        page: nextPage,
        page_size: pageSize
      });
      if (id !== requestID) return;
      const seen = new Set(memories.map((item) => item.public_id));
      memories = [...memories, ...(res.memories ?? []).filter((item) => !seen.has(item.public_id))];
      total = res.total ?? total;
      currentPage = res.page ?? nextPage;
      pageSize = res.page_size ?? pageSize;
      if (!manual) autoLoadsRemaining = Math.max(0, autoLoadsRemaining - 1);
    } catch {
      loadMoreError = true;
      manualLoadMode = true;
    } finally {
      if (id === requestID) loadingMore = false;
    }
  }

  function onSearchInput() {
    if (composing) return;
    clearTimeout(debounce);
    debounce = setTimeout(() => {
      loadFirstPage();
    }, 300);
  }

  function onCompositionStart() {
    composing = true;
  }

  function onCompositionEnd() {
    composing = false;
    onSearchInput();
  }

  onMount(() => {
    loadFacets();
    loadFirstPage();
    return () => {
      clearTimeout(debounce);
      controller?.abort();
      observer?.disconnect();
    };
  });

  $effect(() => {
    if (!sentinel) return;
    observer?.disconnect();
    observer = new IntersectionObserver(
      ([entry]) => {
        if (entry?.isIntersecting) loadNextPage(false);
      },
      { rootMargin: '360px 0px' }
    );
    observer.observe(sentinel);
    return () => observer?.disconnect();
  });
</script>

<svelte:head>
  <title>{$t('memories.title')} · Jieli</title>
</svelte:head>

<div class="app-container">
  <h1 class="page-title">{$t('memories.title')}</h1>

  <div class="toolbar">
    <div class="search">
      <svg class="search-icon" viewBox="0 0 16 16" width="15" height="15" aria-hidden="true">
        <path
          fill="none"
          stroke="currentColor"
          stroke-width="1.5"
          d="M11 11l3 3M7 12a5 5 0 1 0 0-10 5 5 0 0 0 0 10Z"
        />
      </svg>
      <input
        class="search-input"
        placeholder={$t('memories.search')}
        bind:value={searchTerm}
        oninput={onSearchInput}
        oncompositionstart={onCompositionStart}
        oncompositionend={onCompositionEnd}
      />
    </div>
    <Dropdown
      bind:value={repo}
      options={repoSelectOptions}
      placeholder={$t('memories.filterRepo')}
      onchange={loadFirstPage}
    />
    <Dropdown
      bind:value={provider}
      options={providerSelectOptions}
      placeholder={$t('memories.filterProvider')}
      onchange={loadFirstPage}
    />
  </div>

  {#if !loading && !error && !unauthorized && indexes.length > 0}
    <section class="index-bar" aria-label={$t('memories.indexes')}>
      <span class="index-heading">{$t('memories.indexes')}</span>
      <div class="index-links">
        {#each indexes as idx (idx.public_id)}
          <a class="index-pill" href={`/memories/${idx.public_id}`} title={`${idx.repo} · ${idx.source_id}`}>
            <span class="index-repo">{idx.repo}</span>
            <span class="index-file">{idx.relative_path}</span>
            <span class="index-provider">{(providerMeta(idx.provider)?.label ?? idx.provider)} · {timeAgo(idx.content_updated_at)}</span>
          </a>
        {/each}
      </div>
    </section>
  {/if}

  {#if loading}
    <div class="state"><Spinner /></div>
  {:else if unauthorized}
    <div class="state">
      <p class="muted">{$t('memories.privateOnly')}</p>
      <Button href="/web/auth/signin" variant="primary">{$t('nav.signIn')}</Button>
    </div>
  {:else if error}
    <div class="state">
      <p class="muted">{$t('common.error')}</p>
      <Button variant="secondary" onclick={loadFirstPage}>{$t('common.retry')}</Button>
    </div>
  {:else if memories.length === 0}
    <div class="state">
      <p class="muted">{$t('memories.empty')}</p>
    </div>
  {:else}
    <div class="list">
      {#each memories as memory (memory.public_id)}
        <MemoryCard {memory} />
      {/each}
    </div>

    <div class="feed-footer">
      {#if hasMore && !showMoreButton}
        <div class="sentinel" bind:this={sentinel} aria-hidden="true"></div>
      {/if}
      {#if loadingMore}
        <div class="more-state">
          <Spinner />
          <span>{$t('memories.loadingMore')}</span>
        </div>
      {:else if showMoreButton}
        <div class="more-state">
          {#if loadMoreError}
            <span class="muted">{$t('common.error')}</span>
          {/if}
          <Button variant="secondary" onclick={() => loadNextPage(true)}>
            {loadMoreError ? $t('common.retry') : $t('memories.showMore')}
          </Button>
        </div>
      {:else if memories.length > 0}
        <p class="end-note">{$t('memories.end')}</p>
      {/if}
    </div>
  {/if}
</div>

<style>
  .page-title {
    margin: 0 0 var(--space-5);
    font-size: 1.55rem;
    font-weight: 700;
    letter-spacing: -0.02em;
  }

  .toolbar {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    margin-bottom: var(--space-5);
    flex-wrap: wrap;
  }

  .search {
    position: relative;
    flex: 1 1 260px;
    min-width: 220px;
  }

  .search-icon {
    position: absolute;
    left: 12px;
    top: 50%;
    transform: translateY(-50%);
    color: var(--color-text-subtle);
    pointer-events: none;
  }

  .search-input {
    width: 100%;
    height: 38px;
    padding: 0 var(--space-3) 0 36px;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-md);
    background: var(--color-bg-elevated);
    color: var(--color-text);
    font: inherit;
    font-size: var(--text-sm);
  }

  .search-input:focus {
    outline: none;
    border-color: var(--color-border-strong);
  }

  .index-bar {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-2) var(--space-3);
    padding: var(--space-3) var(--space-4);
    margin-bottom: var(--space-4);
    border: 1px solid var(--color-border);
    border-radius: var(--radius-lg);
    background: var(--color-bg-elevated);
  }

  .index-heading {
    font-size: var(--text-xs);
    font-weight: 600;
    color: var(--color-text-muted);
    text-transform: uppercase;
    letter-spacing: 0.04em;
  }

  .index-links {
    display: flex;
    flex-wrap: wrap;
    gap: var(--space-2);
  }

  .index-pill {
    display: inline-flex;
    align-items: center;
    gap: var(--space-2);
    padding: 4px 10px;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-full);
    background: var(--color-bg-inset);
    color: var(--color-text);
    font-size: var(--text-xs);
    text-decoration: none;
    transition: background 0.15s ease, border-color 0.15s ease;
  }

  .index-pill:hover {
    background: var(--color-bg-hover);
    border-color: var(--color-border-strong);
  }

  .index-repo {
    font-weight: 600;
  }

  .index-file {
    font-family: var(--font-code);
    color: var(--color-text-muted);
  }

  .index-provider {
    color: var(--color-text-subtle);
  }

  .list {
    display: flex;
    flex-direction: column;
    gap: var(--space-1);
  }

  .state {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: var(--space-3);
    padding: var(--space-10) 0;
  }

  .muted {
    color: var(--color-text-muted);
  }

  .feed-footer {
    margin-top: var(--space-6);
    display: flex;
    flex-direction: column;
    align-items: center;
  }

  .sentinel {
    width: 100%;
    height: 1px;
  }

  .more-state {
    display: flex;
    align-items: center;
    gap: var(--space-3);
    color: var(--color-text-muted);
    font-size: var(--text-sm);
  }

  .end-note {
    color: var(--color-text-subtle);
    font-size: var(--text-xs);
  }
</style>
