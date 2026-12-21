<script lang="ts">
  import { i18n } from '../stores/i18n.svelte';
  import type { ConfigParamSchema, SchemaOption } from '../types/schema';

  let {
    schema,
    values = $bindable<Record<string, unknown>>({}),
    readonly = false,
    allowEmptyInherit = false,
    globalFallbackValues = {},
  }: {
    schema: ConfigParamSchema[];
    values: Record<string, unknown>;
    readonly?: boolean;
    allowEmptyInherit?: boolean;
    globalFallbackValues?: Record<string, unknown>;
  } = $props();

  function optionValue(opt: SchemaOption): string {
    return typeof opt === 'object' ? String(opt.value) : String(opt);
  }

  function optionLabel(opt: SchemaOption): string {
    const raw = typeof opt === 'object' ? String(opt.label ?? opt.value) : String(opt);
    return raw;
  }

  function isChecked(val: unknown): boolean {
    return val === true || val === 'true';
  }

  function isUnset(val: unknown): boolean {
    return val === undefined || val === null || val === '';
  }

  function formatFallback(param: ConfigParamSchema): string {
    const fb = globalFallbackValues[param.name];
    if (param.type === 'boolean') {
      return isChecked(fb) ? i18n.t('common.enabled') : i18n.t('common.disabled');
    }
    if (fb === undefined || fb === null || fb === '') return i18n.t('common.default');
    const text = String(fb);
    return param.name.includes('codec') || param.name.includes('protocol')
      ? text.toUpperCase()
      : text;
  }

  function booleanTriStateValue(val: unknown): '' | 'true' | 'false' {
    if (isUnset(val)) return '';
    return isChecked(val) ? 'true' : 'false';
  }
</script>

{#if schema.length === 0}
  <p class="empty">{i18n.t('devices.config_empty')}</p>
{:else}
  <div class="schema-form">
    {#each schema as param (param.name)}
      {const hasOptions = $derived(Array.isArray(param.options) && param.options.length > 0)}
      {const isInherited = $derived(allowEmptyInherit && isUnset(values[param.name]))}
      <div class={['row', { inherited: isInherited }]}>
        <div class="meta">
          <div class="label-line">
            <label class="label" for={`param-${param.name}`}>
              {i18n.t(param.name)}
            </label>
            {#if allowEmptyInherit && !isInherited}
              <span class="override-badge">{i18n.t('devices.config_overridden')}</span>
            {/if}
          </div>
          {#if param.description}
            <p class="desc">{param.description}</p>
          {/if}
        </div>

        <div class="control">
          {#if hasOptions}
            <!-- 只要后端返回了 options（无论 type 是 string 还是 select），一律渲染为下拉选项 -->
            <select
              id={`param-${param.name}`}
              disabled={readonly}
              value={isUnset(values[param.name]) ? '' : String(values[param.name])}
              onchange={(e) => {
                const v = (e.currentTarget as HTMLSelectElement).value;
                if (allowEmptyInherit && v === '') {
                  delete values[param.name];
                } else {
                  values[param.name] = v;
                }
              }}
            >
              {#if allowEmptyInherit}
                <option value="">{i18n.t('devices.config_follow_global')}({formatFallback(param)})</option>
              {/if}
              {#each param.options! as opt (optionValue(opt))}
                <option value={optionValue(opt)}>{optionLabel(opt)}</option>
              {/each}
            </select>
          {:else if param.type === 'boolean'}
            {#if allowEmptyInherit}
              <!-- 单设备通用布尔项使用三态下拉，保留“跟随全局”能力 -->
              <select
                id={`param-${param.name}`}
                disabled={readonly}
                value={booleanTriStateValue(values[param.name])}
                onchange={(e) => {
                  const v = (e.currentTarget as HTMLSelectElement).value;
                  if (v === '') {
                    delete values[param.name];
                  } else {
                    values[param.name] = v === 'true';
                  }
                }}
              >
                <option value="">{i18n.t('devices.config_follow_global')}（{formatFallback(param)}）</option>
                <option value="true">{i18n.t('common.enabled')}</option>
                <option value="false">{i18n.t('common.disabled')}</option>
              </select>
            {:else}
              <input
                id={`param-${param.name}`}
                type="checkbox"
                class="switch"
                disabled={readonly}
                checked={isChecked(values[param.name])}
                onchange={(e) => {
                  values[param.name] = (e.currentTarget as HTMLInputElement).checked;
                }}
              />
            {/if}
          {:else if param.type === 'slider'}
            <div class="slider-wrap">
              <input
                id={`param-${param.name}`}
                type="range"
                disabled={readonly}
                min={param.min ?? 0}
                max={param.max ?? 100}
                step={param.step ?? 1}
                value={Number(values[param.name] ?? param.min ?? 0)}
                oninput={(e) => {
                  values[param.name] = Number((e.currentTarget as HTMLInputElement).value);
                }}
              />
              <span class="slider-val">
                {values[param.name] ?? param.min ?? 0}{param.unit ? ` ${param.unit}` : ''}
              </span>
            </div>
          {:else if param.type === 'number'}
            <input
              id={`param-${param.name}`}
              type="number"
              disabled={readonly}
              min={param.min}
              max={param.max}
              step={param.step}
              placeholder={allowEmptyInherit ? i18n.t('devices.config_follow_global') + `（${formatFallback(param)}）` : ''}
              value={isUnset(values[param.name]) ? '' : String(values[param.name])}
              oninput={(e) => {
                const raw = (e.currentTarget as HTMLInputElement).value;
                if (raw === '') {
                  delete values[param.name];
                } else {
                  values[param.name] = Number(raw);
                }
              }}
            />
          {:else}
            <input
              id={`param-${param.name}`}
              type="text"
              disabled={readonly}
              placeholder={allowEmptyInherit ? i18n.t('devices.config_follow_global') + `（${formatFallback(param)}）` : ''}
              value={isUnset(values[param.name]) ? '' : String(values[param.name])}
              oninput={(e) => {
                const raw = (e.currentTarget as HTMLInputElement).value;
                if (allowEmptyInherit && raw === '') {
                  delete values[param.name];
                } else {
                  values[param.name] = raw;
                }
              }}
            />
          {/if}
        </div>
      </div>
    {/each}
  </div>
{/if}

<style>
  .empty { margin: 0; font-size: 13px; color: var(--text-muted); }

  .schema-form {
    display: flex;
    flex-direction: column;
    gap: 10px;
  }

  .row {
    display: flex;
    align-items: center;
    justify-content: space-between;
    gap: 16px;
    padding: 10px 12px;
    border-radius: 10px;
    background: var(--bg-canvas);
    border: 1px solid var(--border);
  }

  .meta { flex: 1; min-width: 0; }
  .label-line { display: flex; align-items: center; gap: 6px; }
  .label { font-size: 13px; font-weight: 500; color: var(--text-primary); }
  .override-badge {
    font-size: 10px;
    padding: 1px 6px;
    border-radius: 999px;
    background: var(--accent-soft);
    color: var(--accent);
  }
  .desc { margin: 2px 0 0; font-size: 11px; color: var(--text-muted); line-height: 1.4; }

  .control { flex-shrink: 0; }

  select,
  input[type='text'],
  input[type='number'] {
    height: 34px;
    min-width: 168px;
    padding: 0 10px;
    border-radius: 8px;
    border: 1px solid var(--border-strong);
    background: var(--bg-surface);
    color: var(--text-primary);
    font-size: 13px;
    outline: none;

    &:focus { border-color: var(--accent); }
    &:disabled { opacity: 0.65; }
  }

  .slider-wrap {
    display: flex;
    align-items: center;
    gap: 10px;
    input[type='range'] { width: 120px; accent-color: var(--accent); }
  }

  .slider-val {
    min-width: 56px;
    text-align: right;
    font-size: 12px;
    font-family: ui-monospace, SFMono-Regular, monospace;
    color: var(--text-secondary);
  }

  .switch {
    appearance: none;
    width: 38px;
    height: 22px;
    border-radius: 999px;
    background: var(--border-strong);
    position: relative;
    cursor: pointer;
    transition: background-color 0.15s;

    &::after {
      content: '';
      position: absolute;
      top: 3px;
      left: 3px;
      width: 16px;
      height: 16px;
      border-radius: 50%;
      background: #fff;
      transition: transform 0.15s;
    }

    &:checked {
      background: var(--accent);
      &::after { transform: translateX(16px); }
    }

    &:disabled { opacity: 0.55; cursor: not-allowed; }
  }
</style>
