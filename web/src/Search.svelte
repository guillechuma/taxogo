<script lang="ts">
  import { Search, X } from '@lucide/svelte'
  import {
    command,
    query,
    message,
    type Identity,
    type Match,
    type Reply,
    type Taxon,
  } from './lib/taxa'
  import Command from './Command.svelte'
  let {
    choose,
    label = 'Find a taxon',
  }: { choose: (id: string, record: Identity) => void; label?: string } = $props()
  let input: HTMLInputElement
  let term = $state(''),
    idMode = $state(false),
    rank = $state(''),
    cls = $state(''),
    exact = $state(false)
  let opened = $state(false),
    busy = $state(false),
    error = $state('')
  let data = $state.raw<Reply<Match[]>>()
  let applied = $state.raw<Record<string, string | number>>({})
  let request: AbortController | undefined
  function clear() {
    request?.abort()
    data = undefined
    error = ''
    busy = false
  }
  function close() {
    clear()
    opened = false
    term = ''
  }
  function pick(id: string, record: Identity) {
    close()
    choose(id, record)
  }
  async function find(offset = 0) {
    clear()
    const controller = (request = new AbortController())
    busy = true
    try {
      if (idMode) {
        const value = term
        const record = await query<Taxon>('get', { id: value }, controller.signal)
        if (!controller.signal.aborted) pick(value, record.data)
        return
      }
      applied = {
        q: term,
        limit: 20,
        offset,
        ...(rank && { rank }),
        ...(cls && { class: cls }),
        ...(exact && { exact: 'true' }),
      }
      data = await query<Match[]>('search', applied, controller.signal)
    } catch (e) {
      if (!controller.signal.aborted) error = message(e)
    } finally {
      if (!controller.signal.aborted) busy = false
    }
  }
  $effect(() => () => request?.abort())
  function key(e: KeyboardEvent) {
    if (e.key === 'Escape') close()
    if (
      e.key === '/' &&
      !(e.target instanceof HTMLInputElement) &&
      !document.querySelector('dialog[open]')
    ) {
      e.preventDefault()
      input.focus()
    }
  }
</script>

<svelte:window
  onkeydown={key}
  onpointerdown={(e) => {
    if (opened && e.target instanceof Element && !e.target.closest('.finder')) close()
  }}
/>
<form
  class="finder"
  onsubmit={(e) => {
    e.preventDefault()
    find()
  }}
  oninput={clear}
>
  <div class="search">
    <button aria-label="Run search" type="submit" onclick={() => (opened = true)}>
      <Search size={16} />
    </button>
    <input
      bind:this={input}
      aria-label={label}
      bind:value={term}
      onfocus={() => (opened = true)}
      placeholder={idMode ? 'TaxID' : label}
    />
    {#if opened}<button aria-label="Close search" type="button" onclick={close}>
        <X size={15} />
      </button>{:else}<kbd>/</kbd>{/if}
  </div>
  {#if opened}
    <section class="results panel">
      <div class="line">
        <button
          type="button"
          class="pill"
          aria-pressed={!idMode}
          onclick={() => {
            clear()
            idMode = false
            input.focus()
          }}
        >
          Name
        </button>
        <button
          type="button"
          class="pill"
          aria-pressed={idMode}
          onclick={() => {
            clear()
            idMode = true
            input.focus()
          }}
        >
          TaxID
        </button>
        {#if !idMode}<label><input type="checkbox" bind:checked={exact} /> Exact only</label>{/if}
      </div>
      {#if !idMode}<div class="line filters">
          <input placeholder="Rank" aria-label="Rank" bind:value={rank} /><input
            aria-label="Name class"
            placeholder="Name class"
            bind:value={cls}
          />
        </div>{/if}
      <button class="pill primary" type="submit" disabled={!term || busy}>
        {busy ? 'Searching…' : 'Search snapshot'}
      </button>
      {#if error}<p role="alert">{error}</p>{/if}
    </section>
  {/if}
</form>
{#if opened && data}
  <section class="results panel matches finder">
    <div class="line">
      <small>{data.data.length} matches on page</small><Command text={command('search', applied)} />
    </div>
    {#each data.data as n (n.taxid)}
      <button class="match" onclick={() => pick(String(n.taxid), n)}>
        <strong>{n.name}</strong>
        <small>{n.rank} · {n.taxid}</small><small>
          {n.matched_name} · {n.name_class} · {n.match_type}
        </small>
      </button>
    {:else}<p>No matches with these filters.</p>{/each}
    <div class="line">
      {#if data.page!.offset}<button onclick={() => find(data!.page!.offset - 20)}>
          Previous
        </button>{/if}
      {#if data.page!.next_offset !== null}<button onclick={() => find(data!.page!.next_offset!)}>
          Next
        </button>{/if}
    </div>
  </section>
{/if}

<style>
  .results {
    display: grid;
    gap: 12px;
    padding: 15px;
    width: min(420px, 94vw);
    max-height: calc(100dvh - 130px);
  }
  .results button {
    width: auto;
    padding: 8px 13px;
  }
  .results .match {
    display: grid;
    justify-content: stretch;
    gap: 3px;
    overflow-wrap: anywhere;
    border-bottom: 1px solid var(--rule);
  }
  .results .primary {
    justify-content: center;
  }
  .results .primary:hover {
    color: var(--inverse);
    background: var(--accent);
  }
  .results [aria-pressed='true'] {
    background: var(--tint);
    color: var(--accent);
  }
  .filters input {
    width: 48%;
    border-bottom: 1px solid var(--rule);
    padding: 4px;
  }
  input[type='checkbox'] {
    width: auto;
  }
  .matches {
    top: calc(85% + 185px);
    max-height: calc(100dvh - 310px);
    min-height: 145px;
  }
  @media (max-width: 900px) {
    .matches {
      top: 237px;
    }
  }
</style>
