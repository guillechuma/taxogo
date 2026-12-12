<script lang="ts">
  import { hierarchy, tree } from 'd3-hierarchy'
  import { Plus, Minus, Maximize, ChevronLeft, ChevronRight } from '@lucide/svelte'
  import * as Map from './lib/viewport'
  import { short, query, message, command, type Reply, type Taxon } from './lib/taxa'
  import Command from './Command.svelte'
  import { onDestroy } from 'svelte'
  let {
    root,
    pages = $bindable(),
    selected,
    inspect,
    focus,
  }: {
    root: Taxon
    pages: Pages
    selected: Taxon
    inspect: (n: Taxon) => void
    focus: (id: string) => void
  } = $props()
  type Pages = Record<number, Reply<Taxon[]>>
  let width = $state(1100),
    height = $state(550)
  let board: HTMLDivElement
  let hover = $state.raw<Taxon>()
  let pending = $state.raw<Taxon>()
  let failure = $state(''),
    retryOffset = 0
  let request: AbortController | undefined
  onDestroy(() => request?.abort())
  let layout = $derived.by(() => {
    const h = hierarchy(root, (n) => pages[n.taxid]?.data)
    const dx = Math.max(265, Math.min(394, (width - 345) / Math.max(1, h.height)))
    const dy = Math.max(height - 82, h.leaves().length * 49)
    const t = tree<Taxon>()
      .size([dy, dx * h.height])
      .separation((a, b) => (a.parent === b.parent ? 1 : 1.55))(h)
    const start = Math.max(36, (width - 255 - dx * h.height) / 2)
    for (const n of t.descendants()) {
      n.y += start
      n.x += 46
    }
    return t
  })
  let path = $derived(
    layout
      .find((n) => n.data.taxid === (hover ?? selected).taxid)
      ?.ancestors()
      .map((n) => n.data.taxid) ?? [],
  )
  let parent = $derived(layout.find((n) => n.data.taxid === selected.taxid)?.parent?.data)
  let group = $derived(pages[selected.taxid] ? selected : (parent ?? root))
  let page = $derived(pages[group.taxid]?.page)
  $effect(() => {
    if (!width || !height || !layout.find((n) => n.data.taxid === selected.taxid)) return
    const frame = requestAnimationFrame(() =>
      board.querySelector('.frame')?.dispatchEvent(new Event('follow-selection')),
    )
    return () => cancelAnimationFrame(frame)
  })
  function prune(n: Taxon) {
    const keep = { ...pages }
    for (const item of layout.find((p) => p.data.taxid === n.taxid)?.descendants() ?? [])
      delete keep[item.data.taxid]
    return keep
  }
  async function expand(n: Taxon, offset = 0) {
    request?.abort()
    const controller = (request = new AbortController())
    pending = n
    failure = ''
    retryOffset = offset
    try {
      const keep = prune(n)
      if (Object.keys(keep).length >= 20)
        throw Error('Collapse a branch or focus this taxon before expanding another page.')
      const next = await query<Taxon[]>(
        'children',
        { id: n.taxid, limit: 50, offset },
        controller.signal,
      )
      if (controller.signal.aborted) return
      pages = { ...keep, [n.taxid]: next }
      inspect(n)
    } catch (e) {
      if (!controller.signal.aborted) failure = message(e)
    } finally {
      if (!controller.signal.aborted && !failure) pending = undefined
    }
  }
  function pick(n: Taxon) {
    request?.abort()
    pending = undefined
    failure = ''
    inspect(n)
  }
  $effect(() => {
    if (!width) {
      request?.abort()
      pending = undefined
      failure = ''
    }
  })
  function toggle(n: Taxon) {
    if (!pages[n.taxid]) {
      expand(n)
      return
    }
    request?.abort()
    failure = ''
    pending = undefined
    pages = prune(n)
    inspect(n)
  }
</script>

<div class="living">
  <div class="board" bind:this={board} bind:clientWidth={width} bind:clientHeight={height}>
    <Map.Root>
      <Map.Frame class="frame" aria-label="Pan and zoom taxonomy">
        <Map.World class="world">
          <svg aria-hidden="true" width="100%" height="100%">
            {#each layout.links() as { source: s, target: t } (t.data.taxid)}
              <path
                class:lit={path.includes(t.data.taxid)}
                d={'M' +
                  s.y +
                  ' ' +
                  s.x +
                  ' C' +
                  (s.y + (t.y - s.y) * 0.65) +
                  ' ' +
                  s.x +
                  ' ' +
                  (t.y - (t.y - s.y) * 0.55) +
                  ' ' +
                  t.x +
                  ' ' +
                  t.y +
                  ' ' +
                  t.x}
              />
            {/each}
          </svg>
          {#each layout.descendants() as p (p.data.taxid)}
            {@const n = p.data}
            <div
              class="node"
              class:branch={!!p.children}
              class:species={n.rank === 'species' || n.rank === 'subspecies'}
              class:picked={selected.taxid === n.taxid}
              style:left={p.y + 'px'}
              style:top={p.x + 'px'}
            >
              <button
                class="point"
                aria-label={!n.child_count
                  ? 'Leaf ' + n.name
                  : (p.children ? 'Collapse ' : 'Expand ') + n.name}
                disabled={!n.child_count}
                aria-expanded={n.child_count ? !!p.children : undefined}
                onclick={() => toggle(n)}
              >
                {#if pending === n && !failure}…{:else if p.children}<Minus
                    size={13}
                  />{:else if n.child_count}<Plus size={13} />{/if}
              </button>
              <button
                class="name"
                aria-label={'Inspect ' + n.name}
                aria-pressed={selected.taxid === n.taxid}
                title={n.name}
                onmouseenter={() => (hover = n)}
                onmouseleave={() => (hover = undefined)}
                onclick={() => pick(n)}
              >
                {short(n, 24)}
                <span class="extra">{n.rank} · {n.taxid}</span>
                {#if !p.children && n.child_count}<small>{n.child_count}</small>{/if}
              </button>
            </div>
          {/each}
        </Map.World>
      </Map.Frame>
      <div class="tools panel">
        <Map.Minus aria-label="Zoom out"><Minus size={17} /></Map.Minus>
        <Map.Plus aria-label="Zoom in"><Plus size={17} /></Map.Plus>
        <Map.Reset aria-label="Reset camera"><Maximize size={16} /></Map.Reset>
      </div>
    </Map.Root>
  </div>
  {#if failure && pending}
    <div class="notice panel" role="alert">
      {pending.name} · {failure}<button onclick={() => expand(pending!, retryOffset)}>
        Retry
      </button><button onclick={() => focus(String(pending!.taxid))}>Focus</button>
    </div>
  {/if}
  {#if page}
    <div class="paging line">
      {#if page.offset > 0}<button
          aria-label="Previous children"
          onclick={() => expand(group, page!.offset - 50)}
        >
          <ChevronLeft size={16} /> Previous
        </button>{/if}
      <small>
        {short(group, 20)} · {page.offset + 1}–{page.offset + page.returned} of {group.child_count} direct
        children
      </small>
      {#if page.next_offset !== null}<button
          aria-label="Next children"
          onclick={() => expand(group, page!.next_offset!)}
        >
          Next <ChevronRight size={16} />
        </button>{/if}
      <Command
        text={command('children', { id: group.taxid, limit: 50, offset: page.offset })}
        label="Copy query"
      />
    </div>
  {:else if !root.child_count}<small class="paging">No direct children in this snapshot</small>{/if}
</div>

<style>
  .living {
    height: 100%;
    display: grid;
    grid-template-rows: minmax(0, 1fr) auto;
  }
  .paging {
    justify-self: center;
    justify-content: center;
    flex-wrap: wrap;
    padding: 6px;
    max-width: 96vw;
  }
  .paging :global(.pill) {
    font-size: 11px;
    padding: 5px 8px;
  }
  .species .name {
    font-style: italic;
  }
  .board {
    position: relative;
    min-height: 0;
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
    stroke: #4b7779;
    stroke-width: 1.7;
    transition: stroke 0.25s;
  }
  .lit {
    stroke: var(--accent);
    stroke-width: 3;
  }
  .node {
    position: absolute;
    display: flex;
    align-items: center;
    pointer-events: auto;
    transform: translate(-12px, -50%);
    white-space: nowrap;
    animation: appear 0.24s ease-out;
  }
  @keyframes appear {
    from {
      opacity: 0;
    }
  }
  .name {
    border-radius: 8px;
    background: var(--bg);
    padding: 4px 8px;
    font: 23px/1.1 var(--serif);
  }
  .extra {
    display: none;
    font: 10px monospace;
    position: absolute;
    top: 100%;
    left: 5px;
    color: var(--mute);
    font-style: normal;
    background: var(--bg);
  }
  .name {
    position: relative;
  }
  :global([data-detail='close']) .extra {
    display: block;
  }
  :global([data-detail='far']) .node:not(.branch, .picked) .name:not(:focus-visible, :hover) {
    opacity: 0;
  }
  .branch .name {
    position: absolute;
    bottom: 25px;
    left: -4px;
    font: 28px/1 var(--serif);
  }
  .point {
    height: 24px;
    width: 24px;
    border-radius: 100%;
    background: var(--paper);
    border: 1.5px solid var(--accent);
    color: var(--accent);
  }
  .branch .point,
  .picked .name {
    background: var(--accent);
    color: var(--inverse);
  }
  .point:disabled {
    opacity: 1;
    background: var(--accent);
    transform: scale(0.38);
    cursor: default;
  }
  small {
    font-size: 11px;
  }
  .name small {
    padding: 3px 5px;
    border-radius: 5px;
    background: var(--tint);
    color: var(--accent);
  }
  .name:hover:not([aria-pressed='true']),
  .point:hover:enabled {
    box-shadow: 0 0 0 4px var(--tint);
  }
  .tools {
    position: absolute;
    right: 3vw;
    top: -47px;
    display: flex;
    padding: 3px;
    border-radius: 13px;
  }
  .tools :global(button) {
    height: 34px;
    width: 36px;
  }
</style>
