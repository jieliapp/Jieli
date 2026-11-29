<script lang="ts">
  import { t } from '$lib/stores/locale';
  import { providerMeta } from '$lib/providers/registry';
  import { timeAgo } from '$lib/utils';
  import type { MemorySummary } from '$lib/api/types';

  let { memory }: { memory: MemorySummary } = $props();

  const provider = $derived(providerMeta(memory.provider) ?? { id: memory.provider, label: memory.provider });

  function kindLabel(kind: MemorySummary['kind']): string {
    if (kind === 'session_summary') return $t('memories.kindSessionSummary');
    if (kind === 'index') return $t('memories.kindIndex');
    return $t('memories.kindTopic');
  }
</script>

<a class="card" href={`/memories/${memory.public_id}`}>
  <div class="doc-icon" aria-hidden="true">
    <svg viewBox="0 0 20 20" width="18" height="18" fill="none">
      <path
        d="M5.5 3.25h6.75L15.75 6.75v9a1.5 1.5 0 0 1-1.5 1.5H5.5a1.5 1.5 0 0 1-1.5-1.5v-11a1.5 1.5 0 0 1 1.5-1.5Z"
        stroke="currentColor"
        stroke-width="1.6"
        stroke-linejoin="round"
      />
      <path d="M12 3.5v3.5h3.5" stroke="currentColor" stroke-width="1.6" stroke-linejoin="round" />
      <path d="M7.25 10.25h5.5M7.25 13.25h4" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" opacity="0.7" />
    </svg>
  </div>

  <div class="body">
    <div class="head">
      <span class="title">{memory.title || memory.relative_path}</span>
      <span class={`kind-badge kind-${memory.kind}`}>
        {kindLabel(memory.kind)}
      </span>
    </div>

    <div class="meta">
      <span class="provider">{provider.label}</span>
      <span class="sep">·</span>
      <span class="repo">{memory.repo}</span>
      <span class="sep">·</span>
      <span class="path">{memory.relative_path}</span>
      <span class="sep">·</span>
      <span>{$t('memories.updatedAt')} {timeAgo(memory.content_updated_at)}</span>
    </div>

    {#if memory.summary}
      <p class="summary"><span class="summary-text">{memory.summary}</span></p>
    {/if}
  </div>
</a>

<style>
  .card {
    display: flex;
    gap: var(--space-3);
    background: transparent;
    border-radius: var(--radius-md);
    padding: var(--space-4) var(--space-3);
    color: var(--color-text);
    transition: background 0.15s ease;
  }

  .card:hover {
    background: var(--color-bg-hover);
  }

  .doc-icon {
    flex-shrink: 0;
    width: 32px;
    height: 32px;
    border-radius: var(--radius-md);
    background: var(--color-bg-inset);
    color: var(--color-text-muted);
    display: inline-flex;
    align-items: center;
    justify-content: center;
    margin-top: 1px;
  }

  .body {
    flex: 1;
    min-width: 0;
  }

  .head {
    display: flex;
    align-items: center;
    gap: var(--space-2);
    margin-bottom: var(--space-1);
  }

  .title {
    flex: 1 1 auto;
    min-width: 0;
    font-weight: 600;
    font-size: var(--text-base);
    overflow: hidden;
    text-overflow: ellipsis;
    white-space: nowrap;
  }

  .kind-badge {
    flex: 0 0 auto;
    display: inline-flex;
    align-items: center;
    min-height: 22px;
    padding: 2px 9px;
    border: 1px solid var(--color-border);
    border-radius: var(--radius-full);
    background: var(--color-bg-inset);
    color: var(--color-text-muted);
    font-size: var(--text-xs);
    font-weight: 600;
    white-space: nowrap;
  }

  .kind-session_summary {
    border-color: rgba(166, 124, 82, 0.35);
    background: rgba(166, 124, 82, 0.12);
    color: var(--color-warning);
  }

  .meta {
    display: flex;
    align-items: center;
    flex-wrap: wrap;
    gap: var(--space-2);
    color: var(--color-text-subtle);
    font-size: var(--text-xs);
  }

  .provider {
    color: var(--color-text-muted);
    font-weight: 500;
  }

  .path {
    font-family: var(--font-code);
  }

  .sep {
    opacity: 0.5;
  }

  .summary {
    margin: var(--space-2) 0 0;
    color: var(--color-text-muted);
    font-size: var(--text-sm);
    line-height: 1.5;
  }

  .summary-text {
    display: -webkit-box;
    -webkit-line-clamp: 2;
    line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow: hidden;
  }
</style>
