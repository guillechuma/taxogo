<script lang="ts">
  import { hierarchy, partition } from 'd3-hierarchy'
  import { ArrowUpLeft, Scan, RotateCcw } from '@lucide/svelte'
  import { tree, short, type Taxon } from './lib/taxa'

  let { selected, select }: { selected: Taxon; select: (n: Taxon) => void } = $props()
  let center = $state.raw(tree)
  let over = $state.raw<Taxon>()
  let detail = $derived(over ?? selected)
  const palette = ['#74ddc6', '#a2adff', '#e1bf80', '#f49d88']
  const tau = Math.PI * 2
  let chart = $derived(
    partition<Taxon>().size([tau, 1])(hierarchy(center, (n) => n.children).count()),
  )
  let step = $derived(222 / Math.max(1, chart.height))
  function point(r: number, a: number) {
    return [Math.sin(a) * r, -Math.cos(a) * r].join(' ')
  }
  function arc(r: number, a: number, b: number) {
    const R = r + step - 4
    a += 0.005
    b -= 0.005
    const flag = b - a > Math.PI ? 1 : 0
    return (
      'M' +
      point(r, a) +
      'L' +
      point(R, a) +
      'A' +
      R +
      ' ' +
      R +
      ' 0 ' +
      flag +
      ' 1 ' +
      point(R, b) +
      'L' +
      point(r, b) +
      'A' +
      r +
      ' ' +
      r +
      ' 0 ' +
      flag +
      ' 0 ' +
      point(r, a) +
      'Z'
    )
  }
  function focus(n: Taxon) {
    center = n
    over = undefined
    select(n)
  }
  $effect(() => {
    if (!selected.ancestors().includes(center)) center = tree
  })
</script>

<div class="atlas">
  <div class="dial">
    {#key center}
      <svg viewBox="-355 -355 710 710" aria-label="Classification rings">
        {#each Array(120) as _, i (i)}
          <path
            transform={'rotate(' + i * 3 + ')'}
            d={i % 5 ? 'M0 -316v5' : 'M0 -321v10'}
            stroke="#66858a"
          />
        {/each}
        {#each chart.descendants().slice(1) as p (p.data.id)}
          {@const angle = (p.x0 + p.x1) / 2}
          {@const r = 81 + (p.depth - 1) * step}
          {@const color =
            palette[chart.children!.indexOf(p.ancestors()[p.depth - 1]!) % palette.length]}
          {@const active = detail.ancestors().includes(p.data)}
          <g
            role="button"
            tabindex="0"
            aria-label={'Inspect ' + p.data.data.name}
            onkeydown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault()
                select(p.data)
              }
            }}
            onmouseenter={() => (over = p.data)}
            onmouseleave={() => (over = undefined)}
            onfocus={() => (over = p.data)}
            onblur={() => (over = undefined)}
            onclick={() => {
              over = undefined
              select(p.data)
            }}
          >
            <path
              d={arc(r, p.x0, p.x1)}
              fill={color}
              fill-opacity={active ? 1 : 0.94 - p.depth * 0.085}
              stroke={active ? '#fff' : 'none'}
              stroke-width="1.6"
            />
            {#if (p.x1 - p.x0) * (r + step / 2) > 96 && p.data.data.name.length < 17}
              <text
                transform={'rotate(' +
                  (angle * 180) / Math.PI +
                  ') translate(0 ' +
                  (-r - step / 2) +
                  ') rotate(' +
                  (angle > Math.PI / 2 && angle < 1.5 * Math.PI ? 180 : 0) +
                  ')'}
              >
                {p.data.data.name}
              </text>
            {/if}
          </g>
        {/each}
        <circle r="74" stroke="#60858b" fill="#0c2b36" />
        <text class="center" y="-7">{short(center, 13)}</text>
        <text class="id" y="16">{center.id}</text>
      </svg>
    {/key}
  </div>
  <article>
    <div class="eyebrow">Radial atlas / {center.data.name}</div>
    <h1>{detail.data.name}</h1>
    <small>{detail.data.rank} · TaxID {detail.id}</small>
    <div class="stats">
      <div>
        <h2>{detail.data.child_count}</h2>
        Direct children
      </div>
      <div>
        <h2>{detail.leaves().length}</h2>
        Leaves in subtree
      </div>
    </div>
    <div class="line">
      {#if center !== selected && selected.children}
        <button class="pill primary" onclick={() => focus(selected)}>
          <Scan size={16} />Center here
        </button>
      {/if}
      {#if center.parent}
        <button class="pill" onclick={() => focus(center.parent!)}>
          <ArrowUpLeft size={16} />Parent
        </button>
      {/if}
      <button class="pill" onclick={() => focus(tree)}><RotateCcw size={15} />Reset</button>
    </div>
    <p>
      Each ring adds one generation. Sector width shows the fraction of leaves under the center
      taxon. Select a sector to inspect it.
    </p>
  </article>
</div>

<style>
  .atlas {
    height: 100%;
    display: flex;
    align-items: center;
    justify-content: center;
    gap: 3vw;
    background: radial-gradient(ellipse at 33% 50%, #163c45, transparent 65%);
  }
  .dial {
    width: min(59vw, 78vh);
    height: 100%;
    display: grid;
    place-items: center;
  }
  svg {
    width: 100%;
    height: 100%;
    max-height: calc(100dvh - 135px);
    animation: bloom 0.48s ease-out;
  }
  @keyframes bloom {
    from {
      transform: scale(0.88) rotate(-8deg);
      opacity: 0.4;
    }
  }
  g {
    cursor: pointer;
  }
  g:focus-visible path {
    stroke: white;
    stroke-width: 3;
  }
  text {
    text-anchor: middle;
    dominant-baseline: central;
    font: 700 13px 'Manrope Variable';
    fill: #071c23;
    pointer-events: none;
  }
  .center,
  .id {
    fill: var(--ink);
    font: 24px var(--serif);
  }
  .id {
    font: 12px monospace;
  }
  article {
    width: min(32vw, 350px);
  }
  h1 {
    margin: 14px 0;
    font-size: clamp(34px, 4vw, 64px);
    font-style: italic;
  }
  .stats {
    display: flex;
    gap: 32px;
    margin: 26px 0;
    padding: 20px 0;
    border-block: 1px solid var(--rule);
    font-size: 13px;
  }
  .line {
    flex-wrap: wrap;
  }
  p {
    font-size: 13px;
    line-height: 1.75;
    color: var(--mute);
    margin-top: 24px;
  }
  @media (max-width: 750px) {
    .atlas {
      flex-direction: column;
      justify-content: start;
      gap: 0;
      overflow: auto;
    }
    .dial {
      width: min(98vw, 50vh);
      height: auto;
    }
    article {
      width: 90vw;
      padding-bottom: 24px;
    }
    h1,
    .stats,
    p {
      margin: 8px 0;
    }
    .stats {
      padding: 10px 0;
    }
  }
</style>
