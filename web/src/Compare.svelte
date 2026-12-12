<script lang="ts">
  import { ArrowLeftRight } from '@lucide/svelte'
  import { taxa, type Taxon } from './lib/taxa'
  let { a = $bindable(), b = $bindable() }: { a: Taxon; b: Taxon } = $props()
  let lca = $derived(a.ancestors().find((n) => b.ancestors().includes(n))!)
  let path = $derived(a.path(b))
  let branches = $derived(
    [a, b].map((n) =>
      n
        .ancestors()
        .slice(0, n.depth - lca.depth)
        .reverse(),
    ),
  )
</script>

<div class="compare">
  <div class="pickers">
    {#each [a, b] as end, i (i)}
      <label class:right={i === 1}>
        <span class="eyebrow">Taxon {i ? 'B' : 'A'} · {end.id}</span>
        <select
          aria-label={i ? 'Taxon B' : 'Taxon A'}
          value={end.id}
          onchange={(e) => {
            const n = taxa.find((t) => t.id === e.currentTarget.value)!
            if (i) b = n
            else a = n
          }}
        >
          {#each taxa as n (n.id)}<option value={n.id}>{n.data.name}</option>{/each}
        </select>
      </label>
      {#if !i}<button
          class="swap"
          aria-label="Swap taxa"
          onclick={() => {
            ;[a, b] = [b, a]
          }}
        >
          <ArrowLeftRight size={20} />
        </button>{/if}
    {/each}
  </div>
  <div class="fork">
    <div class="ancestor" aria-live="polite">
      <span class="eyebrow">{a === b ? 'Same taxon' : 'Lowest common ancestor'}</span>
      <h1>{lca.data.name}</h1>
      <small>{lca.data.rank} · {lca.id}</small>
    </div>
    <div class="arms">
      {#each branches as arm, i (i)}
        <div class:right={i === 1}>
          {#if arm.length}
            <svg viewBox="0 0 300 90" preserveAspectRatio="none" aria-hidden="true">
              <path d="M300 0 C300 58 0 25 0 90" vector-effect="non-scaling-stroke" />
            </svg>
            {#each arm as n (n.id)}
              <button
                onclick={() => {
                  if (i) b = n
                  else a = n
                }}
                title={'Use as taxon ' + (i ? 'B' : 'A')}
              >
                <span>{n.data.name}</span><small>{n.data.rank} · {n.id}</small>
              </button>
            {/each}
          {:else}<p>{i ? 'B' : 'A'} is the shared ancestor</p>{/if}
        </div>
      {/each}
    </div>
  </div>
  <div class="summary panel">
    <span>{branches[0].length} up</span>
    <h2>{path.length - 1} {path.length === 2 ? 'edge' : 'edges'}</h2>
    <span>{branches[1].length} down</span>
  </div>
  <small>From A to B · {path.length} {path.length === 1 ? 'node' : 'nodes'} on the path</small>
</div>

<style>
  .compare {
    height: 100%;
    text-align: center;
    overflow: auto;
    padding: 4vh 5vw;
    background:
      radial-gradient(ellipse at bottom left, #ebddff, transparent 65%),
      radial-gradient(ellipse at bottom right, #fce1d6, transparent 60%);
    display: flex;
    flex-direction: column;
    align-items: center;
  }
  .pickers {
    display: grid;
    grid-template-columns: 1fr auto 1fr;
    align-items: center;
    gap: 2vw;
    width: min(100%, 900px);
  }
  label {
    display: grid;
    text-align: left;
    gap: 6px;
    min-width: 0;
  }
  select {
    font: italic 26px var(--serif);
    width: 100%;
    padding: 10px;
    border: 1px solid var(--rule);
    border-radius: 12px;
    background: var(--paper);
  }
  .swap {
    border-radius: 50%;
    background: var(--paper);
    width: 42px;
    height: 42px;
    margin-top: 20px;
  }
  .fork {
    width: min(96%, 960px);
    margin: auto;
    padding: 32px 0;
  }
  .ancestor {
    max-width: 70%;
    margin: auto;
  }
  h1 {
    margin: 6px 0;
  }
  .arms {
    display: grid;
    grid-template-columns: 1fr 1fr;
    margin-top: 12px;
  }
  .arms > div {
    color: var(--accent);
    min-width: 0;
  }
  .right {
    --accent: #a44223;
    --tint: #ffd9c6;
  }
  svg {
    display: block;
    width: 50%;
    height: clamp(50px, 10vh, 120px);
    margin-left: 50%;
    overflow: visible;
  }
  .right svg {
    transform: scaleX(-1);
    margin-left: 0;
  }
  path {
    fill: none;
    stroke: currentColor;
    stroke-width: 3;
  }
  .arms button {
    display: grid;
    margin: auto;
    gap: 4px;
    position: relative;
    max-width: 95%;
    animation: grow 0.3s ease-out;
  }
  @keyframes grow {
    from {
      transform: translateY(-8px);
      opacity: 0.4;
    }
  }
  .arms button:before {
    content: '';
    margin: auto;
    width: 12px;
    height: 12px;
    background: currentColor;
    border-radius: 100%;
    box-shadow: 0 0 0 5px var(--tint);
  }
  .arms button + button {
    margin-top: 38px;
  }
  .arms button + button:after {
    content: '';
    position: absolute;
    bottom: 100%;
    height: 34px;
    border-left: 2px solid;
    left: 50%;
  }
  button span {
    font: 28px var(--serif);
    overflow-wrap: anywhere;
  }
  .arms button:last-child span {
    font-style: italic;
  }
  .arms button:hover span {
    text-decoration: underline;
  }
  p {
    margin-top: 36px;
  }
  .summary {
    padding: 12px 22px;
    display: flex;
    align-items: center;
    gap: 24px;
    margin-bottom: 10px;
  }
  @media (max-width: 650px) {
    select,
    button span {
      font-size: 20px;
    }
    h1 {
      font-size: 32px;
    }
    .eyebrow {
      letter-spacing: 0;
      font-size: 10px;
    }
  }
</style>
