<script lang="ts">
  import { hierarchy, tree } from 'd3-hierarchy'
  import {
    Plus,
    Minus,
    Maximize,
    Scan,
    GitCompare,
    ChevronRight,
    ArrowUpLeft,
  } from '@lucide/svelte'
  import * as Map from './lib/viewport'
  import { byID, short, type Taxon } from './lib/taxa'

  let {
    selected,
    select,
    compare,
  }: { selected: Taxon; select: (n: Taxon) => void; compare: () => void } = $props()
  const initial = byID(207598)
  let root = $state.raw(initial)
  let open = $state.raw<Taxon[]>([initial, ...initial.children!])
  let width = $state(1100),
    height = $state(550)
  let generation = $state(0)
  let board: HTMLDivElement
  $effect(() => {
    const id = selected.id
    const node = layout.find((n) => n.data.id === id)
    if (!node) return
    const frame = requestAnimationFrame(() => {
      board.querySelector('.frame')?.dispatchEvent(new Event('follow-selection'))
    })
    return () => cancelAnimationFrame(frame)
  })
  let hover = $state.raw<Taxon>()
  let path = $derived((hover ?? selected).ancestors())
  let layout = $derived.by(() => {
    const h = hierarchy(root, (n) => (open.includes(n) ? n.children : undefined))
    const w = Math.max(790, width - 100)
    const end = 255
    const dx = Math.max(240, Math.min(390, (w - end) / Math.max(1, h.height)))
    const dy = Math.max(height - 60, h.leaves().length * 51)
    const t = tree<Taxon>()
      .size([dy, dx * h.height])
      .separation((a, b) => (a.parent === b.parent ? 1 : 1.55))(h)
    const start = Math.max(32, (width - end - dx * h.height) / 2)
    for (const n of t.descendants()) {
      n.y += start
      n.x += 42
    }
    return t
  })
  function focus(n: Taxon) {
    root = n
    open = [n, ...(n.children ?? [])]
    select(n)
    generation++
  }
  function toggle(n: Taxon) {
    select(n)
    open = open.includes(n) ? open.filter((v) => v !== n) : [...open, n]
  }
  $effect(() => {
    const chain = selected.ancestors()
    if (!chain.includes(root)) {
      root = selected.parent ?? selected
      open = [root]
      generation++
    } else if (chain.slice(1, chain.indexOf(root) + 1).some((n) => !open.includes(n))) {
      open = [...new Set([...open, ...chain.slice(1, chain.indexOf(root) + 1)])]
    }
  })
</script>

<div class="living">
  <div class="crumb line">
    {#each root.ancestors().reverse() as n (n.id)}
      {#if n.parent}<ChevronRight size={14} />{/if}
      <button onclick={() => focus(n)}>{short(n, 20)}</button>
    {/each}
  </div>
  <div class="board" bind:this={board} bind:clientWidth={width} bind:clientHeight={height}>
    {#key generation}
      <Map.Root>
        <Map.Frame class="frame" aria-label="Pan and zoom taxonomy">
          <Map.World class="world">
            <svg aria-hidden="true" width="100%" height="100%">
              {#each layout.links() as { source: s, target: t } (t.data.id)}
                <path
                  class:lit={path.includes(t.data)}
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
            {#each layout.descendants() as p (p.data.id)}
              {@const n = p.data}
              <div
                class="node"
                class:branch={!!p.children}
                class:picked={selected === n}
                style:left={p.y + 'px'}
                style:top={p.x + 'px'}
              >
                <button
                  class="point"
                  aria-label={!n.children
                    ? 'Leaf ' + n.data.name
                    : (p.children ? 'Collapse ' : 'Expand ') + n.data.name}
                  disabled={!n.children}
                  aria-expanded={n.children ? !!p.children : undefined}
                  onclick={() => toggle(n)}
                >
                  {#if p.children}<Minus size={13} />{:else if n.children}<Plus size={13} />{/if}
                </button>
                <button
                  class="name"
                  aria-label={'Inspect ' + n.data.name}
                  aria-pressed={selected === n}
                  title={n.data.name}
                  onmouseenter={() => (hover = n)}
                  onmouseleave={() => (hover = undefined)}
                  onclick={() => select(n)}
                >
                  {short(n, 24)}
                  <span class="extra">{n.data.rank} · {n.id}</span>
                  {#if !p.children && n.children}<small>{n.data.child_count}</small>{/if}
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
    {/key}
  </div>
  <div class="dock panel">
    <div aria-live="polite">
      <small>
        {selected.data.rank} · TaxID {selected.id} · {selected.data.child_count}
        {selected.data.child_count === 1 ? 'child' : 'children'}
      </small>
      <h2>{selected.data.name}</h2>
    </div>
    <div class="line">
      {#if selected === root && root.parent}
        <button class="pill" onclick={() => focus(root.parent!)}>
          <ArrowUpLeft size={16} />Parent
        </button>
      {:else}
        <button class="pill" onclick={() => focus(selected)}><Scan size={16} />Focus</button>
      {/if}
      <button class="pill primary" onclick={compare}><GitCompare size={16} />Compare</button>
    </div>
  </div>
</div>

<style>
  .living {
    height: 100%;
    display: grid;
    grid-template-rows: 48px minmax(0, 1fr) auto;
    background: radial-gradient(#62796b24 0.85px, transparent 1px) center/19px 19px;
  }
  .crumb {
    padding: 10px 3vw 0;
    color: var(--mute);
    font-size: 13px;
    overflow: auto;
    white-space: nowrap;
  }
  .crumb button:last-child {
    color: var(--ink);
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
    stroke: #9cb7a8;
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
    font: italic 23px/1.1 var(--serif);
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
    :global([data-detail='far'])
    .node:not(.branch, .picked)
    .name:not(:focus-visible, :hover) {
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
    color: white;
  }
  .point:disabled {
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
    top: -37px;
    display: flex;
    padding: 3px;
    border-radius: 13px;
  }
  .tools :global(button) {
    height: 34px;
    width: 36px;
  }
  .dock {
    display: flex;
    gap: 26px;
    align-items: center;
    justify-content: space-between;
    margin: 10px auto 22px;
    padding: 14px 20px;
    max-width: min(94vw, 740px);
  }
  @media (max-width: 700px) {
    .dock {
      gap: 9px;
      flex-direction: column;
      text-align: center;
      padding: 10px;
      margin-bottom: 12px;
    }
    .crumb {
      max-width: calc(100vw - 130px);
    }
    h2 {
      font-size: 24px;
    }
  }
</style>
