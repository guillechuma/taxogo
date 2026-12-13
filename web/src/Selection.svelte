<script lang="ts">
  import { tick } from 'svelte'
  import { stratify, tree } from 'd3-hierarchy'
  import { Button } from '@ui-sdk/svelte/button'
  import { SegmentedControl, SegmentedControlItem } from '@ui-sdk/svelte/segmented-control'
  import { Download, X, Plus, Minus, Maximize, Scan, GitFork } from '@lucide/svelte'
  import * as Camera from './lib/viewport'
  import { query, read, message, snapshot, type Entry, type Identity } from './lib/taxa'
  import Command from './Command.svelte'
  import TaxonList from './TaxonList.svelte'

  import {
    launchCommand,
    selectionHash,
    type Prepared,
    type ConnectionNode as Node,
    type Connection,
  } from './lib/selection'
  let {
    entries,
    prepared,
    validated,
    apply,
    simple = $bindable(),
    feedback,
    add,
    remove,
    clear,
    current,
    requested,
    focus,
  }: {
    entries: Entry[]
    prepared?: Prepared
    validated: (hash: string) => void
    apply: (result: Prepared) => void
    simple: boolean
    feedback: string
    add: (n: Identity, id?: string) => void
    remove: (id: number) => void
    clear: () => void
    current: Identity
    requested: string
    focus: (id: number) => void
  } = $props()
  let ids = $derived(entries.map((n) => n.requested))
  let args = $derived({ ids: ids.join(','), ...(simple ? { simplify: 'true' } : {}) })
  let cmd = $derived(
    [
      'taxogo',
      'subtree',
      ...ids,
      ...(simple ? ['--simplify'] : []),
      '--snapshot',
      snapshot,
      '--json',
    ].join(' '),
  )
  let data = $state.raw<Connection>()
  let failure = $state(''),
    downloadError = $state(''),
    retry = $state(0)
  let active = $state<number>()
  let life: AbortController
  $effect(() => {
    const request = (life = new AbortController())
    retry
    failure = ''
    downloadError = ''
    data = undefined
    if (!args.ids) return
    const hash = selectionHash(entries, simple)
    if (prepared?.entries === entries && prepared.simple === simple) {
      data = prepared.tree
      validated(hash)
      return () => request.abort()
    }
    query<Connection>('subtree', args, request.signal)
      .then((result) => {
        if (!request.signal.aborted) {
          data = result.data
          validated(hash)
        }
      })
      .catch((e) => {
        if (!request.signal.aborted) failure = message(e)
      })
    return () => request.abort()
  })
  async function download() {
    const signal = life.signal
    downloadError = ''
    try {
      const res = await read('subtree', { ...args, format: 'bundle' }, signal)
      const blob = await res.blob()
      if (signal.aborted) return
      const link = document.createElement('a')
      link.href = URL.createObjectURL(blob)
      link.download =
        'selection-' + snapshot.slice(7, 15) + (simple ? '-compact' : '-full') + '.zip'
      link.click()
      setTimeout(() => URL.revokeObjectURL(link.href), 1000)
    } catch (e) {
      if (!signal.aborted) downloadError = message(e)
    }
  }
  let width = $state(0),
    height = $state(0)
  let board = $state<HTMLDivElement>()
  let layout = $derived.by(() => {
    if (!data) return
    const root = stratify<Node>()
      .id((n) => String(n.taxid))
      .parentId((n) => (n.parent === null ? null : String(n.parent)))(data.nodes)
    const gap = Math.min(300, Math.max(207, (width - 208) / Math.max(1, root.height)))
    const rows = Math.max(0, root.leaves().length - 1)
    const spacing = Math.max(98, Math.min(140, (height - 100) / Math.max(1, rows)))
    const t = tree<Node>()
      .nodeSize([spacing, gap])
      .separation(() => 1)(root)
    const nodes = t.descendants()
    const min = Math.min(...nodes.map((n) => n.x)),
      max = Math.max(...nodes.map((n) => n.x))
    const left = Math.max(26, (width - 166 - gap * root.height) / 2)
    for (const n of nodes) {
      n.y += left
      n.x += Math.max(55, (height - max + min) / 2) - min
    }
    return t
  })
  let chosen = $derived(layout?.find((n) => n.data.taxid === active) ?? layout)
  let trail = $derived(new Set(chosen?.ancestors()))
  let hidden = $derived(
    data?.nodes.reduce((sum, n) => sum + (n.collapsed_taxids?.length ?? 0), 0) ?? 0,
  )
  function fit() {
    board?.querySelector('.frame')?.dispatchEvent(new Event('fit-tree'))
  }
  $effect(() => {
    if (!layout || !width || !height) return
    const compact = simple
    const frame = requestAnimationFrame(() => {
      if (compact) fit()
      else board?.querySelector('.frame')?.dispatchEvent(new Event('follow-selection'))
    })
    return () => cancelAnimationFrame(frame)
  })
  async function locate(id: number) {
    active = id
    await tick()
    board?.querySelector('.frame')?.dispatchEvent(new Event('locate-node'))
  }
</script>

<section class="collection" aria-label="Taxon selection">
  <aside class="panel">
    <div class="line heading">
      <h2>Selected taxa <small>{entries.length}</small></h2>
      <div class="line">
        <TaxonList
          {ids}
          {simple}
          apply={(result) => {
            active = undefined
            apply(result)
          }}
        />
        {#if entries.length}<Button onclick={clear}>Clear</Button>{/if}
      </div>
    </div>
    <div class="items">
      {#each entries as item (item.taxid)}
        <div class="item line" class:current={chosen?.data.taxid === item.taxid}>
          <button
            class="jump"
            disabled={!data}
            onclick={() => locate(item.taxid)}
            aria-label={'Locate ' + item.name}
          >
            <strong>{item.name}</strong>
            <small>
              {item.rank} · {item.requested !== String(item.taxid)
                ? item.requested + ' → '
                : ''}{item.taxid}
            </small>
          </button>
          <Button aria-label={'Remove ' + item.name} onclick={() => remove(item.taxid)}>
            <X size={16} />
          </Button>
        </div>
      {:else}
        <p>Start with the current taxon or use the search above to add one by name or TaxID.</p>
      {/each}
    </div>
    {#if !entries.some((n) => n.taxid === current.taxid)}
      <Button class="pill" onclick={() => add(current, requested)}>
        <Plus size={16} />Add {current.name}
      </Button>
    {/if}
    {#if feedback}<p role="status">{feedback}</p>{/if}
    {#if data}
      <div class="actions line">
        <Command
          text={location.origin +
            '/?snapshot=' +
            encodeURIComponent(snapshot) +
            '&taxid=' +
            data.root +
            selectionHash(entries, simple)}
          label="Copy link"
        />
        <Command text={launchCommand(entries, simple)} label="Copy launch" />
        <Command text={cmd} label="Copy query" />
        <Button class="pill primary" onclick={download}><Download size={15} />Export ZIP</Button>
      </div>
    {/if}
    {#if downloadError}<p role="alert">{downloadError}</p>{/if}
  </aside>
  <div class="workspace">
    {#if entries.length}
      <div class="heading line">
        <div aria-live="polite">
          {#if data}
            <div class="eyebrow">
              {entries.length === 1 ? 'One taxon' : 'Lowest common ancestor'}
            </div>
            <h2>{data.nodes[0]!.name}</h2>
            <small>
              {data.nodes.length} visible · {hidden} hidden · {data.nodes.length + hidden - 1} edges
            </small>
          {/if}
        </div>
        <SegmentedControl
          aria-label="Connection detail"
          value={simple ? 'Compact' : 'Full'}
          onValueChange={(v) => (simple = v === 'Compact')}
        >
          <SegmentedControlItem value="Compact">Compact</SegmentedControlItem>
          <SegmentedControlItem value="Full">Full</SegmentedControlItem>
        </SegmentedControl>
      </div>
      <div class="board" bind:this={board} bind:clientWidth={width} bind:clientHeight={height}>
        {#if failure}
          <div class="center" role="alert">
            {failure}<Button onclick={() => retry++}>Retry</Button>
          </div>
        {:else if layout}
          <Camera.Root>
            <Camera.Frame class="frame" aria-label="Pan and zoom connecting tree">
              <Camera.World class="world">
                <svg width="100%" height="100%" aria-hidden="true">
                  {#each layout.links() as { source: s, target: t } (t.data.taxid)}
                    {@const middle = (s.y + 158 + t.y) / 2}
                    <path
                      class:lit={trail.has(t)}
                      d={`M${s.y + 158},${s.x} C${middle},${s.x} ${middle},${t.x} ${t.y},${t.x}`}
                    />
                  {/each}
                </svg>
                {#each layout.descendants() as p (p.data.taxid)}
                  {@const n = p.data}
                  <div
                    class="vertex"
                    class:picked={chosen === p}
                    class:marked={n.selected}
                    style:left={p.y + 'px'}
                    style:top={p.x + 'px'}
                  >
                    {#if n.collapsed_taxids?.length}
                      <button
                        class="skipped"
                        aria-label={'Reveal ' +
                          n.collapsed_taxids.length +
                          ' hidden ancestors before ' +
                          n.name}
                        onclick={() => {
                          active = n.collapsed_taxids![0]
                          simple = false
                        }}
                        title={'Hidden TaxIDs: ' + n.collapsed_taxids.join(' → ')}
                      >
                        +{n.collapsed_taxids.length}
                      </button>
                    {/if}
                    <button
                      class="name"
                      aria-pressed={chosen === p}
                      aria-label={'Trace ' + n.name + (n.selected ? ', selected' : '')}
                      title={n.name}
                      onclick={() => locate(n.taxid)}
                    >
                      <strong>{n.name}</strong>
                      <small>{n.rank} · {n.taxid}</small>
                    </button>
                  </div>
                {/each}
              </Camera.World>
            </Camera.Frame>
            <div class="camera line panel">
              <Camera.Minus aria-label="Zoom out of connection"><Minus size={16} /></Camera.Minus>
              <Camera.Plus aria-label="Zoom into connection"><Plus size={16} /></Camera.Plus>
              <button aria-label="Fit connecting tree" onclick={fit}>
                <Maximize size={16} />
              </button>
            </div>
          </Camera.Root>
        {:else}<p class="center" role="status">Tracing parent paths…</p>{/if}
      </div>
      {#if chosen}
        {@const n = chosen.data}
        <div class="line panel infoBar">
          <div>
            <strong>{n.name}</strong>
            <small>
              {n.selected ? 'Selected' : 'Connector'} · {n.rank} · {n.taxid}{n.collapsed_taxids
                ?.length
                ? ' · ' + n.collapsed_taxids.length + ' hidden ancestors'
                : ''}
            </small>
          </div>
          {#if !n.selected}<Button class="pill" onclick={() => add(n)}>
              <Plus size={14} />Select
            </Button>{/if}
          <Button class="pill" onclick={() => focus(n.taxid)}><Scan size={15} />Focus</Button>
        </div>
      {/if}
    {:else}
      <div class="center">
        <GitFork size={46} />
        <h1>Trace shared ancestry</h1>
        <p>
          Connect taxa across branches. Selected ancestors stay visible even when intermediate paths
          are hidden.
        </p>
      </div>
    {/if}
  </div>
</section>

<style>
  .collection {
    display: grid;
    grid-template-columns: minmax(290px, 22vw) minmax(0, 1fr);
    height: 100%;
    min-height: 0;
    gap: 2vw;
    padding: 26px 3vw;
  }
  aside,
  .workspace,
  .center {
    display: flex;
    flex-direction: column;
    min-height: 0;
    gap: 16px;
  }
  aside {
    padding: 18px;
    overflow: auto;
    align-self: start;
    max-height: 100%;
    background: linear-gradient(150deg, #183535, var(--paper) 50%);
  }
  aside :global(.pill) {
    overflow-wrap: anywhere;
    flex-shrink: 0;
  }
  .heading {
    justify-content: space-between;
  }
  .heading :global([data-slot='segmented-control']) {
    position: static;
    transform: none;
  }
  .heading :global([data-slot='segmented-control-item']) {
    padding: 8px 13px;
  }
  aside .heading {
    flex-wrap: wrap;
    font-size: 12px;
  }
  aside .heading h2 {
    font-size: 24px;
  }
  .heading h2 {
    margin: 2px 0;
  }
  .heading h2 small {
    color: var(--accent);
  }
  .items {
    overflow: auto;
    min-height: 64px;
  }
  .item {
    border-top: 1px solid var(--rule);
    padding: 4px;
    gap: 2px;
  }
  .item.current {
    background: var(--tint);
    border-radius: 8px;
  }
  .item :global(button:last-child) {
    padding: 8px;
    color: var(--mute);
  }
  .jump,
  .name {
    display: block;
    text-align: left;
    overflow: hidden;
    padding: 7px;
    flex: 1;
  }
  small,
  strong {
    display: block;
  }
  small {
    font-size: 11px;
  }
  h2 small {
    display: inline;
  }
  .jump strong,
  .name strong,
  .name small {
    white-space: nowrap;
    overflow: hidden;
    text-overflow: ellipsis;
  }
  .actions {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    border-top: 1px solid var(--rule);
    padding-top: 14px;
    justify-content: space-between;
    gap: 6px;
  }
  .actions :global(code) {
    grid-column: 1/-1;
  }
  .actions :global(.pill) {
    padding: 9px 5px;
    font-size: 12px;
  }
  .center {
    align-items: center;
    text-align: center;
    max-width: 380px;
    color: var(--accent);
    margin: auto;
  }
  p {
    color: var(--mute);
    line-height: 1.55;
  }
  p[role='alert'] {
    color: #ffcb8c;
  }
  .board {
    position: relative;
    min-height: 0;
    flex: 1;
    display: flex;
  }
  .board :global(.frame) {
    position: absolute;
    inset: 0;
    overflow: clip;
    touch-action: none;
    cursor: grab;
  }
  .board :global(.world) {
    position: absolute;
    inset: 0;
    pointer-events: none;
  }
  svg {
    overflow: visible;
  }
  path {
    fill: none;
    stroke: #588881;
    stroke-width: 1.8;
  }
  path.lit {
    stroke: var(--accent);
    stroke-width: 2.6;
  }
  .vertex {
    position: absolute;
    transform: translateY(-50%);
    width: 162px;
  }
  .name {
    width: 100%;
    padding: 10px 12px;
    border: 1px solid #406260;
    border-radius: 12px;
    background: #102527;
    pointer-events: auto;
  }
  .name strong {
    font: 400 20px/1.12 var(--serif);
    margin-bottom: 5px;
  }
  .marked .name strong {
    white-space: normal;
    display: -webkit-box;
    line-clamp: 2;
    -webkit-line-clamp: 2;
    -webkit-box-orient: vertical;
    overflow-wrap: anywhere;
  }
  .marked .name {
    border-color: #80c8a9;
    background: #183c34;
    color: var(--accent);
  }
  .marked .name strong:before {
    content: '';
    display: inline-block;
    width: 6px;
    height: 6px;
    margin: 0 6px 4px 0;
    border-radius: 100%;
    background: var(--accent);
  }
  .name:hover,
  .picked .name {
    box-shadow: 0 0 0 3px #8ee3bf30;
    border-color: var(--accent);
  }
  .picked .name,
  .picked .name small {
    background: var(--accent);
    color: var(--inverse);
  }
  .picked .name strong:before {
    background: var(--inverse);
  }
  .skipped {
    position: absolute;
    top: 50%;
    right: calc(100% + 6px);
    transform: translateY(-50%);
    font: 11px monospace;
    color: #ffce90;
    background: #312d21;
    border: 1px solid #8e7147;
    padding: 3px 4px;
    border-radius: 10px;
    pointer-events: auto;
  }
  .skipped:hover {
    border-color: #ffce90;
  }
  .camera {
    position: absolute;
    bottom: 2px;
    right: 2px;
    gap: 0;
    padding: 4px;
  }
  .camera :global(button) {
    padding: 9px;
  }
  .infoBar {
    padding: 12px 16px;
    align-self: center;
    max-width: 100%;
    font-size: 14px;
  }
  .infoBar div {
    min-width: 0;
    overflow-wrap: anywhere;
  }
  .infoBar strong {
    max-height: 3em;
    overflow: auto;
  }
  .infoBar small {
    margin-top: 4px;
  }
  .infoBar :global(button) {
    flex-shrink: 0;
  }
  @media (max-width: 800px) {
    .collection {
      grid-template-columns: minmax(0, 1fr);
      grid-template-rows: auto minmax(0, 1fr);
      padding-block: 10px;
      gap: 12px;
    }
    aside {
      gap: 6px;
      padding: 8px 12px;
      max-height: 29dvh;
    }
    .items {
      display: flex;
      gap: 6px;
      min-height: 52px;
      flex-shrink: 0;
    }
    .item {
      width: 195px;
      flex-shrink: 0;
      border: 1px solid var(--rule);
      border-radius: 8px;
      padding: 0;
    }
    .item strong {
      font-size: 12px;
    }
    .items p {
      font-size: 12px;
    }
    aside :global(.pill),
    .actions :global(.pill),
    .infoBar :global(.pill) {
      padding: 6px 9px;
      font-size: 12px;
    }
    .actions {
      padding-top: 4px;
    }
    .workspace {
      gap: 6px;
    }
    aside .heading {
      flex-wrap: wrap;
      font-size: 12px;
    }
    aside .heading h2 {
      font-size: 24px;
    }
    .heading h2 {
      font-size: 23px;
    }
    .heading :global([data-slot='segmented-control-item']) {
      font-size: 11px;
      padding: 6px 8px;
    }
    .heading small,
    .infoBar small {
      font-size: 10px;
    }
    .infoBar {
      padding: 8px;
      gap: 4px;
      font-size: 12px;
    }
  }
</style>
