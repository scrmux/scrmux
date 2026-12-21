<script lang="ts">
  import { fly } from 'svelte/transition';
  import { toast } from '../stores/toast.svelte';
</script>

<div class="toast-stack" aria-live="polite">
  {#each toast.items as item (item.id)}
    <div
      class={['toast', item.type]}
      transition:fly={{ y: 12, duration: 160 }}
      role="status"
    >
      <span class="icon">
        {item.type === 'error' ? 'error' : item.type === 'success' ? 'check_circle' : 'info'}
      </span>
      <span class="msg">{item.message}</span>
      <button class="close" onclick={() => toast.dismiss(item.id)} aria-label="Close">
        <span class="icon">close</span>
      </button>
    </div>
  {/each}
</div>

<style>
  .toast-stack {
    position: fixed;
    right: 20px;
    bottom: 20px;
    z-index: 100;
    display: flex;
    flex-direction: column;
    gap: 8px;
    max-width: min(360px, calc(100vw - 32px));
  }

  .toast {
    display: flex;
    align-items: center;
    gap: 10px;
    padding: 10px 14px;
    border-radius: var(--radius-md);
    background: var(--bg-elevated);
    border: 1px solid var(--border-strong);
    box-shadow: var(--shadow-lg);
    font-size: 13px;

    &.error { border-color: var(--danger); .icon:first-child { color: var(--danger); } }
    &.success { border-color: var(--success); .icon:first-child { color: var(--success); } }
    &.info .icon:first-child { color: var(--accent); }
  }

  .msg { flex: 1; line-height: 1.4; }
  .close {
    display: inline-flex;
    color: var(--text-muted);
    .icon { font-size: 16px; }
    &:hover { color: var(--text-primary); }
  }
</style>