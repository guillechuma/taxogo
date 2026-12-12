<script lang="ts">
  import { SegmentedControl, SegmentedControlItem } from '@ui-sdk/svelte/segmented-control'
  import { GitFork, Orbit, GitCompare, Search, Database, X, Check, Copy } from '@lucide/svelte'
  import { taxa, byID, snapshot, type Taxon } from './lib/taxa'
  import Living from './Living.svelte'
  import Atlas from './Atlas.svelte'
  import Compare from './Compare.svelte'

  const modes = [
    { name: 'Living tree', icon: GitFork },
    { name: 'Radial atlas', icon: Orbit },
    { name: 'Compare', icon: GitCompare },
  ]
  let view = $state('Living tree')
  let selected = $state.raw(byID(9606))
  let second = $state.raw(byID(9598))
  let query = $state('')
  let info = $state(false)
  let copied = $state(false)
  let search = $state<HTMLInputElement>()
  const command = 'taxogo tree 9604 --depth 12 --limit 1000 --snapshot ' + snapshot + ' --json'
  let results = $derived(
    taxa.filter(
      (n) =>
        n.data.name.toLowerCase().includes(query.trim().toLowerCase()) ||
        String(n.data.taxid) === query.trim(),
    ),
  )
  function select(n: Taxon) {
    selected = n
    query = ''
    info = false
  }
  function keyboard(e: KeyboardEvent) {
    if (e.key === 'Escape') {
      query = ''
      info = false
    }
    if (e.key === '/' && e.target !== search && view !== 'Compare') {
      e.preventDefault()
      search?.focus()
    }
  }
</script>

<svelte:window onkeydown={keyboard} />
<div class="shell" class:night={view === 'Radial atlas'} class:plum={view === 'Compare'}>
  <header>
    <div class="brand"><GitFork size={28} strokeWidth={2.2} />TaxoGo</div>
    <SegmentedControl
      aria-label="Explorer view"
      bind:value={view}
      onValueChange={() => {
        query = ''
        info = false
      }}
    >
      {#each modes as mode (mode.name)}
        <SegmentedControlItem value={mode.name}>
          <mode.icon size={16} />{mode.name}
        </SegmentedControlItem>
      {/each}
    </SegmentedControl>
    {#if view !== 'Compare'}
      <label class="search">
        <Search size={16} /><input
          aria-label="Search Hominidae"
          bind:this={search}
          bind:value={query}
          onfocus={() => (info = false)}
          placeholder="Find name or TaxID"
        />
        {#if query}<button aria-label="Clear search" onclick={() => (query = '')}>
            <X size={15} />
          </button>{:else}<kbd>/</kbd>{/if}
      </label>
    {:else}<span class="scope">Hominidae · {taxa.length} taxa</span>{/if}
    {#if query.trim()}
      <div class="results panel">
        {#each results as n (n.id)}
          <button onclick={() => select(n)}>{n.data.name} <small>{n.id}</small></button>
        {:else}No match in Hominidae{/each}
      </div>
    {/if}
  </header>
  <main>
    {#if view === 'Living tree'}
      <Living {selected} {select} compare={() => (view = 'Compare')} />
    {:else if view === 'Radial atlas'}
      <Atlas {selected} {select} />
    {:else}
      <Compare bind:a={selected} bind:b={second} />
    {/if}
  </main>
  <footer>
    <button
      onclick={() => {
        info = !info
        query = ''
      }}
      aria-expanded={info}
    >
      <Database size={14} /> NCBI Taxonomy <span>{snapshot.slice(7, 15)}</span>
    </button>
    <span>Hominidae · {taxa.length} taxa</span>
    <span>Classification edges only</span>
  </footer>
  {#if info}
    <section class="info panel">
      <button aria-label="Close snapshot" onclick={() => (info = false)}><X size={18} /></button>
      <h2>Reproduce this branch</h2>
      <p>Complete Hominidae extract · {taxa.length} taxa · schema v1</p>
      <code>{command}</code>
      <button
        class="pill"
        onclick={async () => {
          try {
            await navigator.clipboard.writeText(command)
            copied = true
          } catch {
            window.getSelection()?.selectAllChildren(document.querySelector('code')!)
          }
        }}
      >
        {#if copied}<Check size={16} /> Copied{:else}<Copy size={16} /> Copy command{/if}
      </button>
    </section>
  {/if}
</div>
