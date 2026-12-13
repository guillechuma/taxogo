<script lang="ts">
  import { onMount } from 'svelte'
  import { Button } from '@ui-sdk/svelte/button'
  import Selection from './Selection.svelte'
  import TaxonList from './TaxonList.svelte'
  import { restoreSelection, selectionHash, launchCommand, type Prepared } from './lib/selection'
  import { SegmentedControl, SegmentedControlItem } from '@ui-sdk/svelte/segmented-control'
  import {
    GitFork,
    Orbit,
    Database,
    X,
    GitCompare,
    ListTree,
    Plus,
    Check,
    ChevronRight,
    Download,
    BookOpen,
  } from '@lucide/svelte'
  import {
    chain,
    snapshot,
    query,
    message,
    short,
    type Session,
    type Identity,
    type Entry,
    type Taxon,
    type Reply,
  } from './lib/taxa'
  import Living from './Living.svelte'
  import Atlas from './Atlas.svelte'
  import Compare from './Compare.svelte'
  import Search from './Search.svelte'
  import Command from './Command.svelte'
  import Details from './Details.svelte'
  const modes = [
    { name: 'Living tree', icon: GitFork },
    { name: 'Radial atlas', icon: Orbit },
    { name: 'Compare', icon: GitCompare },
    { name: 'Selection', icon: ListTree },
  ]
  type Pages = Record<number, Reply<Taxon[]>>
  type BranchView = { requested: string; root: Taxon; lineage: Taxon[] }
  let pages = $state.raw<Pages>({})
  let deferred = $state(false)
  let retry = $state<() => void>(() => {})
  const visible = (id: number) =>
    Object.values(pages)
      .flatMap((page) => page.data)
      .find((n) => n.taxid === id)
  $effect(() => {
    if (!branch || !selection || busy || error) return
    const offsets = Object.fromEntries(
      Object.entries(pages).map(([id, result]) => [id, result.page!.offset]),
    )
    const url = new URL(location.href)
    url.hash = view === 'Selection' && entries.length ? validatedHash : ''
    history.replaceState(
      deferred ? history.state : { offsets, selection: selection.taxid },
      '',
      url,
    )
  })
  function changeView(next: string | null) {
    if (!branch || !selection || next !== 'Living tree') return
    if (selection === branch.root) {
      if (deferred) load(branch.requested, false)
      return
    }
    const row = visible(selection.taxid)
    if (row) selection = row
    else focus(String(selection.taxid))
  }
  let session = $state.raw<Session>()
  let branch = $state.raw<BranchView>()
  let selection = $state.raw<Taxon>()
  let view = $state('Living tree')
  let panel = $state(''),
    error = $state(''),
    busy = $state(false),
    full = $state(false)
  let entries = $state.raw<Entry[]>([])
  let simple = $state(true)
  let feedback = $state('')
  // The input count can fit while the full connection exceeds the node budget.
  let validatedHash = $state('')
  let repair = $state<{ ids: string[]; simple: boolean }>()
  let prepared = $state.raw<Prepared>()
  function apply(result: Prepared) {
    validatedHash = selectionHash(result.entries, result.simple)
    prepared = result
    entries = result.entries
    simple = result.simple
    feedback = result.duplicates ? 'Duplicate inputs skipped: ' + result.duplicates : ''
  }
  function remove(id: number) {
    entries = entries.filter((n) => n.taxid !== id)
    if (!entries.length) validatedHash = ''
    feedback = ''
  }
  function add(n: Identity, requested = String(n.taxid)) {
    appendTaxa([{ ...n, requested }])
  }
  function appendTaxa(candidates: Entry[]) {
    const seen = new Set(entries.map((n) => n.taxid))
    const additions: Entry[] = []
    for (const n of candidates) {
      if (seen.has(n.taxid)) continue
      seen.add(n.taxid)
      additions.push(n)
    }
    if (!additions.length) {
      feedback =
        candidates.length === 1
          ? candidates[0]!.name + ' is already selected.'
          : 'Both taxa are already selected.'
      return
    }
    if (seen.size > 1000) {
      feedback =
        candidates.length === 1
          ? 'Selection full. Remove a taxon first.'
          : 'Pair not added. The selection can hold up to 1,000 taxa.'
      return
    }
    entries = [...entries, ...additions]
    feedback = ''
  }
  let second = $state('')
  let controller: AbortController | undefined
  let operand = $derived(selection === branch?.root ? branch?.requested : String(selection?.taxid))
  let dialog: HTMLDialogElement
  function show(name: string) {
    panel = name
    dialog.showModal()
  }
  function inspect(t: Taxon) {
    selection = t
  }
  function focus(id: string, push = true) {
    return load(id, push)
  }
  async function load(id: string, push: boolean, hash = '', repaired?: Prepared) {
    controller?.abort()
    const request = (controller = new AbortController())
    retry = () => load(id, push, hash, repaired)
    repair = undefined
    busy = true
    error = ''
    try {
      const signal = request.signal
      session ??= (await query<Session>('session', {}, signal)).data
      const start = repaired ?? (await restoreSelection(hash, signal))
      if (signal.aborted) return
      const requested = id || String(session.taxid)
      const lineage = await chain('lineage', { id: requested }, signal)
      const root = lineage.at(-1)!
      const restored = !push ? history.state : null
      const offsets: Record<string, number> = restored?.offsets ?? { [root.taxid]: 0 }
      const loaded: Pages = {}
      // A linked selection needs no descendant pages until Living tree opens.
      const queue = start ? [] : [root]
      while (queue.length && Object.keys(loaded).length < 20) {
        const parent = queue.shift()!
        if (!parent.child_count || !Object.hasOwn(offsets, parent.taxid)) continue
        const page = await query<Taxon[]>(
          'children',
          {
            id: parent === root ? requested : parent.taxid,
            offset: offsets[parent.taxid]!,
            limit: 50,
          },
          signal,
        )
        loaded[parent.taxid] = page
        queue.push(...page.data)
      }
      if (signal.aborted) return
      deferred = !!start
      pages = loaded
      branch = { requested, root, lineage }
      selection = visible(restored?.selection) ?? root
      if (start) {
        apply(start)
        view = 'Selection'
      }
      full = false
      const url = new URL(location.href)
      url.searchParams.set('taxid', requested)
      if (push) {
        url.hash = ''
        history.pushState(null, '', url)
      } else history.replaceState(restored, '', url)
      document.title = root.name + ' · TaxoGo'
    } catch (e) {
      if (!request.signal.aborted) {
        error = message(e)
        if (hash) {
          const params = new URLSearchParams(hash.slice(1))
          const ids = params.get('selection')
          if (ids) repair = { ids: ids.split(','), simple: !params.has('full') }
        }
      }
    } finally {
      if (!request.signal.aborted) busy = false
    }
  }
  function restore() {
    dialog?.close()
    const url = new URL(location.href)
    if (!url.hash && view === 'Selection') view = 'Living tree'
    load(url.searchParams.get('taxid') ?? '', false, url.hash)
  }
  onMount(() => {
    restore()
    return () => controller?.abort()
  })
  let crumbs = $derived(branch?.lineage ?? [])
  let shown = $derived(!full && crumbs.length > 4 ? [crumbs[0]!, ...crumbs.slice(-2)] : crumbs)
</script>

{#snippet pin(n: Identity)}
  {@const saved = entries.some((item) => item.taxid === n.taxid)}
  <Button
    class="pill"
    aria-pressed={saved}
    aria-label={(saved ? 'Remove from selection: ' : 'Add to selection: ') + n.name}
    disabled={!saved && entries.length >= 1000}
    onclick={() =>
      saved
        ? remove(n.taxid)
        : add(n, n.taxid === branch?.root.taxid ? branch.requested : String(n.taxid))}
  >
    {#if saved}<Check size={15} />Selected{:else}<Plus size={15} />Select{/if}
  </Button>
{/snippet}
<svelte:window onpopstate={restore} />
<div class="shell">
  <header>
    <div class="brand"><GitFork size={28} strokeWidth={2.2} />TaxoGo</div>
    <SegmentedControl aria-label="Explorer view" bind:value={view} onValueChange={changeView}>
      {#each modes as mode (mode.name)}
        <SegmentedControlItem value={mode.name}>
          <mode.icon size={16} />{mode.name}{#if mode.name === 'Selection' && entries.length}<span
              class="count"
            >
              {entries.length}
            </span>{/if}
        </SegmentedControlItem>
      {/each}
    </SegmentedControl>
    {#key view}<Search
        label={view === 'Compare'
          ? 'Find second taxon'
          : view === 'Selection'
            ? 'Add a taxon'
            : 'Find a taxon'}
        choose={(id, record) => {
          if (view === 'Compare') second = id
          else if (view === 'Selection') add(record, id)
          else focus(id)
        }}
      />{/key}
  </header>
  <main>
    {#if busy}<div class="notice panel" aria-live="polite">Loading snapshot…</div>{/if}
    {#if error}<div class="notice panel" role="alert">
        {error}<button onclick={retry}>Retry</button>
        {#if repair}
          <TaxonList
            ids={repair.ids}
            simple={repair.simple}
            apply={(result) => load(String(result.tree.root), false, '', result)}
          />
        {/if}
      </div>{/if}
    {#if branch && selection}
      {@const current = branch}
      {@const chosen = selection}
      {#if view !== 'Compare' && view !== 'Selection'}
        <nav class="crumb line" aria-label="Lineage">
          {#each shown as n, i (n.taxid)}
            {#if i}<ChevronRight size={13} />{/if}
            {#if i === 1 && shown.length !== crumbs.length}
              <button onclick={() => (full = true)}>
                +{crumbs.length - 3} ancestors
              </button><ChevronRight size={13} />
            {/if}
            <button onclick={() => focus(String(n.taxid))} title={n.rank + ' · ' + n.taxid}>
              {short(n, 24)}
            </button>
          {/each}
          {#if full}<button onclick={() => (full = false)}>Condense</button>{/if}
          {#if current.requested !== String(current.root.taxid)}<span class="warning">
              {current.requested} merged into {current.root.taxid}
            </span>{/if}
        </nav>
      {/if}
      {#key current}
        <div hidden={view !== 'Living tree'} class="surface">
          <Living root={current.root} bind:pages selected={chosen} {inspect} {focus} />
        </div>
        {#if view === 'Radial atlas'}
          <div class="surface">
            <Atlas {pin} {show} root={current.root} selected={chosen} {inspect} {focus} />
          </div>
        {/if}
      {/key}
      {#if view === 'Selection'}
        <Selection
          {entries}
          {prepared}
          validated={(hash) => (validatedHash = hash)}
          {apply}
          bind:simple
          {feedback}
          {add}
          {remove}
          current={chosen}
          requested={operand ?? String(chosen.taxid)}
          clear={() => {
            entries = []
            validatedHash = ''
            feedback = ''
          }}
          focus={(id) => {
            view = 'Living tree'
            focus(String(id))
          }}
        />
      {:else if view === 'Compare'}
        <Compare
          connect={(first, last) => {
            appendTaxa(
              [first, last].map((n) => ({
                ...n,
                requested: n.taxid === chosen.taxid ? (operand ?? String(n.taxid)) : second,
              })),
            )
            view = 'Selection'
          }}
          a={chosen}
          bind:second
          {focus}
          back={() => (view = 'Living tree')}
        />
      {:else if view === 'Living tree'}
        <section class="dock panel">
          <div aria-live="polite" class="selected">
            <small>
              {chosen.rank} · TaxID {chosen.taxid} · {chosen.child_count}
              {chosen.child_count === 1 ? 'child' : 'children'}
            </small>
            <h2 title={chosen.name}>{chosen.name}</h2>
          </div>
          <div class="line">
            {#if chosen !== current.root}<button
                class="pill primary"
                onclick={() => focus(String(chosen.taxid))}
              >
                Focus
              </button>
            {:else if chosen.parent}<button
                class="pill primary"
                onclick={() => focus(String(chosen.parent))}
              >
                Parent
              </button>{/if}
            {@render pin(chosen)}
            <button class="pill" onclick={() => show('Taxon details')}>
              <BookOpen size={15} />Inspect
            </button>
            <button class="pill" onclick={() => show('Export tree')}>
              <Download size={15} />Export
            </button>
          </div>
        </section>
      {/if}
    {/if}
  </main>
  <footer>
    <button onclick={() => show('Pinned snapshot')}>
      <Database size={14} />NCBI Taxonomy <span>{snapshot.slice(7, 15)}</span>
    </button>
    <span>{session?.info.current_count.toLocaleString()} taxa</span>
    <span>Classification edges only</span>
  </footer>
  <dialog bind:this={dialog} onclose={() => (panel = '')} aria-label={panel} class="panel">
    <button class="close" aria-label="Close dialog" onclick={() => dialog.close()}>
      <X size={20} />
    </button>
    <div class="eyebrow">{panel}</div>
    {#if panel === 'Pinned snapshot' && session}
      <h2>NCBI Taxonomy</h2>
      <code>{snapshot}</code>
      <p>{session.info.source} · Imported {session.info.imported_at}</p>
      <p>TaxoGo {session.version} · Index {session.info.index_format} · Schema 1</p>
      <Command
        text={view === 'Selection' && entries.length
          ? launchCommand(entries, simple)
          : 'taxogo serve ' + (branch?.requested ?? session.taxid) + ' --snapshot ' + snapshot}
        label="Copy launch command"
      />
      <p><a href="/assets/licenses.txt" target="_blank" rel="noreferrer">Interface licenses</a></p>
    {:else if panel && selection && operand}
      {#key panel + operand}<Details
          taxon={selection}
          id={operand}
          exporting={panel === 'Export tree'}
        />{/key}
    {/if}
  </dialog>
</div>
