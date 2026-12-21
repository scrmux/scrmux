<script lang="ts">
  import { pluginsStore } from '../stores/plugins.svelte';

  let {
    icon,
    iconPath,
    name,
    size = 42,
  }: {
    icon?: string;
    iconPath?: string;
    name: string;
    size?: number;
  } = $props();

  let imgFailed = $state(false);

  const trimmedIcon = $derived((icon || '').trim());
  const trimmedPath = $derived((iconPath || '').trim());

  // 切换插件时重置图片加载失败状态
  $effect(() => {
    trimmedIcon;
    imgFailed = false;
  });

  const iconMode = $derived.by(() => {
    if (trimmedIcon && !imgFailed) {
      if (trimmedIcon.startsWith('<svg')) {
        const svg = trimmedIcon.includes('xmlns=')
          ? trimmedIcon
          : trimmedIcon.replace('<svg', '<svg xmlns="http://www.w3.org/2000/svg"');
        return {
          kind: 'img' as const,
          value: `data:image/svg+xml;charset=utf-8,${encodeURIComponent(svg)}`,
        };
      }
      if (/^data:image\//i.test(trimmedIcon)) {
        return { kind: 'img' as const, value: trimmedIcon };
      }
      if (
        /^(https?:|\/|\.\.?\/)/i.test(trimmedIcon) ||
        /\.(png|jpe?g|webp|svg|gif|ico)(\?.*)?$/i.test(trimmedIcon)
      ) {
        return {
          kind: 'img' as const,
          value: pluginsStore.resolveAssetUrl(trimmedIcon),
        };
      }
    }

    if (trimmedPath) {
      return { kind: 'path' as const, value: trimmedPath };
    }

    return { kind: 'initials' as const, value: '' };
  });

  const initials = $derived(
    (name || 'P')
      .replace(/[^a-zA-Z0-9\u4e00-\u9fa5]/g, '')
      .slice(0, 2)
      .toUpperCase() || 'PL'
  );
</script>

<div class="plugin-icon" style:width={`${size}px`} style:height={`${size}px`}>
  {#if iconMode.kind === 'img'}
    <img src={iconMode.value} alt="" onerror={() => (imgFailed = true)} />
  {:else if iconMode.kind === 'path'}
    <svg class="path-svg" viewBox="0 0 24 24" fill="currentColor" aria-hidden="true">
      <path d={iconMode.value} />
    </svg>
  {:else}
    <span class="initials">{initials}</span>
  {/if}
</div>

<style>
  .plugin-icon {
    border-radius: 10px;
    background: var(--accent-soft);
    color: var(--accent);
    display: flex;
    align-items: center;
    justify-content: center;
    overflow: hidden;
    flex-shrink: 0;
    border: 1px solid var(--border);

    img {
      width: 100%;
      height: 100%;
      object-fit: cover;
    }
  }

  .path-svg {
    width: 56%;
    height: 56%;
    display: block;
  }

  .initials {
    font-size: 13px;
    font-weight: 700;
    letter-spacing: 0.04em;
  }
</style>