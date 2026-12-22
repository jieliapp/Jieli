<script lang="ts">
  import type { Snippet } from 'svelte';

  let { role, children }: { role: 'user' | 'assistant'; children: Snippet } = $props();
</script>

<div class="message-body" class:user={role === 'user'}>
  <div class={role === 'user' ? 'bubble' : 'assistant'}>{@render children()}</div>
</div>

<style>
  .message-body {
    display: flex;
    min-width: 0;
    width: 100%;
  }
  .user { justify-content: flex-end; }
  .bubble {
    display: flex;
    flex-direction: column;
    align-items: flex-end;
    min-width: 0;
    background: #e3e3e1;
    border-radius: var(--radius-lg);
    padding: 0.72rem 0.9rem;
    max-width: min(560px, 78%);
    color: #0b0c0b;
    font-size: 0.85rem;
    line-height: 1.46;
  }
  .bubble :global(.markdown > :first-child) { margin-top: 0; }
  .bubble :global(.markdown) { width: 100%; }
  .bubble :global(.markdown h1),
  .bubble :global(.markdown h2),
  .bubble :global(.markdown h3),
  .bubble :global(.markdown h4) {
    margin: 0.45rem 0 0.35rem;
    font-size: 1em;
    line-height: 1.35;
  }
  .bubble :global(.markdown > :last-child) { margin-bottom: 0; }
  .assistant {
    min-width: 0;
    width: 100%;
    max-width: 100%;
    margin: 0 auto;
    font-size: 0.85rem;
    line-height: 1.52;
  }
  @media (max-width: 880px) {
    .bubble {
      max-width: min(620px, 84%);
      font-size: 0.95rem;
      line-height: 1.58;
    }
    .assistant {
      font-size: 0.95rem;
      line-height: 1.56;
    }
  }
</style>
