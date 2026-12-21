<script lang="ts">
  import type { Snippet } from 'svelte';
  import { fade, scale } from 'svelte/transition';

  let {
    open,
    title,
    width = '460px',
    onClose,
    children,
    footer,
  }: {
    open: boolean;
    title: string;
    width?: string;
    onClose: () => void;
    children: Snippet;
    footer?: Snippet;
  } = $props();

  function handleKeydown(e: KeyboardEvent) {
    if (open && e.key === 'Escape') {
      onClose();
    }
  }
</script>

<svelte:window onkeydown={handleKeydown} />

{#if open}
  <div class="overlay" transition:fade={{ duration: 140 }} role="presentation">
    <button type="button" class="backdrop" aria-label="Close modal" onclick={onClose}></button>

    <div
      class="dialog"
      style:max-width={width}
      role="dialog"
      aria-modal="true"
      aria-label={title}
      transition:scale={{ start: 0.96, duration: 150 }}
    >
      <header class="dialog-header">
        <h2>{title}</h2>
        <button type="button" class="icon-btn" onclick={onClose} aria-label="Close">
          <span class="icon">close</span>
        </button>
      </header>

      <div class="dialog-body">
        {@render children()}
      </div>

      {#if footer}
        <footer class="dialog-footer">
          {@render footer()}
        </footer>
      {/if}
    </div>
  </div>
{/if}

<style>
  .overlay {
    position: fixed;
    inset: 0;
    z-index: 80;
    display: flex;
    align-items: center;
    justify-content: center;
    padding: 16px;
  }

  .backdrop {
    position: absolute;
    inset: 0;
    background: rgba(0, 0, 0, 0.58);
    backdrop-filter: blur(4px);
    cursor: default;
  }

  .dialog {
    position: relative;
    width: 100%;
    max-height: calc(100vh - 32px);
    display: flex;
    flex-direction: column;
    background: var(--bg-surface);
    border: 1px solid var(--border-strong);
    border-radius: 16px;
    box-shadow: var(--shadow-lg);
    overflow: hidden;
  }

  .dialog-header {
    display: flex;
    align-items: center;
    justify-content: space-between;
    padding: 16px 20px;
    border-bottom: 1px solid var(--border);

    h2 { margin: 0; font-size: 16px; font-weight: 600; }
  }

  .icon-btn {
    width: 32px;
    height: 32px;
    border-radius: 8px;
    display: inline-flex;
    align-items: center;
    justify-content: center;
    color: var(--text-secondary);

    &:hover { background: var(--bg-hover); color: var(--text-primary); }
  }

  .dialog-body {
    padding: 20px;
    overflow-y: auto;
  }

  .dialog-footer {
    display: flex;
    justify-content: flex-end;
    gap: 8px;
    padding: 14px 20px;
    border-top: 1px solid var(--border);
  }
</style>