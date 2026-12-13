<script lang="ts">
  import { stratify, partition } from 'd3-hierarchy'
  import { ArrowUpLeft, Scan, RotateCcw } from '@lucide/svelte'
  import {
    query,
    short,
    command,
    message,
    type Taxon,
    type Branch,
    type NodeRecord,
  } from './lib/taxa'
  import Command from './Command.svelte'
  let {
    show,
    pin,
    root,
    selected,
    inspect,
    focus,
  }: {
    pin: import('svelte').Snippet<[NodeRecord]>
    show: (name: string) => void
    root: Taxon
    selected: Taxon
    inspect: (n: Taxon) => void
    focus: (id: string) => void
  } = $props()
  let branch = $state.raw<Branch>()
  let over = $state.raw<NodeRecord>()
  let error = $state(''),
    refresh = $state(0)
  let args = $derived({ id: root.taxid, depth: 4, limit: 120 })
  $effect(() => {
    const request = new AbortController()
    void refresh
    error = ''
    query<Branch>('tree', args, request.signal)
      .then((result) => {
        if (!request.signal.aborted) {
          branch = result.data
          if (!branch.nodes.some((n) => n.taxid === selected.taxid)) inspect(root)
        }
      })
      .catch((e) => {
        if (!request.signal.aborted) error = message(e)
      })
    return () => request.abort()
  })
  let center = $derived(
    stratify<NodeRecord>()
      .id((n) => String(n.taxid))
      .parentId((n) => n.parent?.toString())(
      branch?.nodes ?? [{ ...root, parent: null, level: 0, omitted_children: root.child_count }],
    ),
  )
  let detail = $derived(
    over ?? center.find((n) => n.data.taxid === selected.taxid)?.data ?? center.data,
  )
  function pick(n: NodeRecord) {
    over = undefined
    inspect(n.level ? { ...n, depth: root.depth + n.level } : root)
  }
  const palette = ['#74ddc6', '#a2adff', '#e1bf80', '#f49d88']
  const tau = Math.PI * 2
  let chart = $derived(partition<NodeRecord>().size([tau, 1])(center.count()))
  let highlighted = $derived(chart.find((n) => n.data === detail)?.ancestors() ?? [])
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
        {#each chart.descendants().slice(1) as p (p.data.taxid)}
          {@const angle = (p.x0 + p.x1) / 2}
          {@const r = 81 + (p.depth - 1) * step}
          {@const color =
            palette[chart.children!.indexOf(p.ancestors()[p.depth - 1]!) % palette.length]}
          {@const active = highlighted.includes(p)}
          <g
            role="button"
            tabindex="0"
            aria-label={'Inspect ' + p.data.name}
            onkeydown={(e) => {
              if (e.key === 'Enter' || e.key === ' ') {
                e.preventDefault()
                pick(p.data)
              }
            }}
            onmouseenter={() => (over = p.data)}
            onmouseleave={() => (over = undefined)}
            onfocus={() => (over = p.data)}
            onblur={() => (over = undefined)}
            onclick={() => {
              over = undefined
              pick(p.data)
            }}
          >
            <path
              d={arc(r, p.x0, p.x1)}
              fill={color}
              fill-opacity={active ? 1 : 0.94 - p.depth * 0.085}
              stroke={active ? '#fff' : p.data.omitted_children ? '#ffc482' : 'none'}
              stroke-width="1.6"
            />
            {#if (p.x1 - p.x0) * (r + step / 2) > Math.max(85, p.data.name.length * 9) && p.data.name.length < 17}
              <text
                transform={'rotate(' +
                  (angle * 180) / Math.PI +
                  ') translate(0 ' +
                  (-r - step / 2) +
                  ') rotate(' +
                  (angle > Math.PI / 2 && angle < 1.5 * Math.PI ? 180 : 0) +
                  ')'}
              >
                {p.data.name}
              </text>
            {/if}
          </g>
        {/each}
        <circle r="74" stroke="#60858b" fill="#0c2b36" />
        <text class="center" y="-7">{short(root, 13)}</text>
        <text class="id" y="16">{center.id}</text>
      </svg>
    {/key}
  </div>
  <article>
    <div class="eyebrow">Radial atlas / {short(root)}</div>
    {#if error}<p role="alert">{error}</p>
      <button onclick={() => refresh++}>Retry</button>
    {:else if branch}
      <h1>{detail.name}</h1>
      <small>{detail.rank} · TaxID {detail.taxid}</small>
      <div class="stats">
        <div>
          <h2>{detail.child_count}</h2>
          Direct children
        </div>
        <div>
          <h2>{detail.omitted_children}</h2>
          Children omitted
        </div>
      </div>
      <div class="line">
        {#if detail.level && detail.child_count}
          <button class="pill primary" onclick={() => focus(String(detail.taxid))}>
            <Scan size={16} />Center here
          </button>
        {/if}
        {#if root.parent}<button class="pill" onclick={() => focus(String(root.parent))}>
            <ArrowUpLeft size={16} />Parent
          </button>{/if}
        <button class="pill" onclick={() => inspect(root)}><RotateCcw size={15} />Reset</button>
      </div>
      <p class:warning={branch.truncated}>
        {branch.nodes.length} nodes · {branch.truncated
          ? 'Truncated · gold outlines mark cutoffs'
          : 'Complete branch'}
      </p>
      <p>
        One ring per generation. Sector width counts visible tips, including cutoffs. The atlas
        shows up to four generations and 120 nodes.
      </p>
      <div class="line">
        {@render pin(detail)}
        <button
          class="pill"
          onclick={() => {
            pick(detail)
            show('Taxon details')
          }}
        >
          Inspect
        </button>
        <button
          class="pill"
          onclick={() => {
            pick(detail)
            show('Export tree')
          }}
        >
          Export
        </button>
        <Command text={command('tree', args)} />
      </div>
    {:else}<p>Loading atlas…</p>{/if}
  </article>
</div>

<style>
  .atlas {
    height: 100%;
    overflow: auto;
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
    max-height: 100%;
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
    max-height: 100%;
    overflow: auto;
    padding: 16px 0;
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
  p.warning {
    color: #ffcb8c;
  }
  p {
    font-size: 13px;
    line-height: 1.75;
    color: var(--mute);
    margin: 12px 0;
  }
  @media (max-width: 750px) {
    .atlas {
      flex-direction: column;
      justify-content: start;
      gap: 0;
      overflow: auto;
    }
    .dial {
      width: min(98vw, 44vh);
      flex-shrink: 0;
      height: auto;
    }
    article {
      width: 90vw;
      max-height: none;
      overflow: visible;
      flex-shrink: 0;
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
