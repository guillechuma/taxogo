<script lang="ts">
  import { ArrowLeftRight } from '@lucide/svelte'
  import { chain, query, message, command, type Taxon } from './lib/taxa'
  import Command from './Command.svelte'
  let {
    a,
    second = $bindable(),
    focus,
    back,
    connect,
  }: {
    connect: (first: Taxon, last: Taxon) => void
    a: Taxon
    second: string
    focus: (id: string) => void
    back: () => void
  } = $props()
  let swap = $state(false)
  let result = $state.raw<{ path: Taxon[]; up: number; redirect?: string }>()
  let error = $state('')
  let args = $derived(swap ? { id: second, to: a.taxid } : { id: a.taxid, to: second })
  $effect(() => {
    result = undefined
    error = ''
    if (!second) return
    const request = new AbortController()
    const signal = request.signal
    Promise.all([chain('path', args, signal), query<{ up: number }>('compare', args, signal)])
      .then(([path, r]) => {
        const current = swap ? path[0]! : path.at(-1)!
        if (!signal.aborted)
          result = {
            path,
            up: r.data.up,
            redirect:
              second !== String(current.taxid)
                ? second + ' merged into ' + current.taxid
                : undefined,
          }
      })
      .catch((e) => {
        if (!signal.aborted) error = message(e)
      })
    return () => request.abort()
  })
  function choose(t: Taxon) {
    focus(String(t.taxid))
    back()
  }
</script>

<div class="compare">
  {#if result}
    {@const path = result.path}
    {@const lca = path[result.up]!}
    {@const branches = [path.slice(0, result.up).reverse(), path.slice(result.up + 1)]}
    <div class="pickers">
      <button onclick={() => choose(path[0]!)}>A · {path[0]!.name}</button>
      <button class="swap" aria-label="Swap taxa" onclick={() => (swap = !swap)}>
        <ArrowLeftRight size={20} />
      </button>
      <button onclick={() => choose(path.at(-1)!)}>B · {path.at(-1)!.name}</button>
    </div>
    {#if result.redirect}<p class="warning">{result.redirect}</p>{/if}
    <div class="fork">
      <div class="ancestor" aria-live="polite">
        <span class="eyebrow">{path.length === 1 ? 'Same taxon' : 'Lowest common ancestor'}</span>
        <h1>{lca.name}</h1>
        <small>{lca.rank} · {lca.taxid}</small>
      </div>
      <div class="arms">
        {#each branches as arm, i (i)}
          <div class:right={i === 1}>
            {#if arm.length}
              <svg viewBox="0 0 300 90" preserveAspectRatio="none" aria-hidden="true">
                <path d="M300 0 C300 58 0 25 0 90" vector-effect="non-scaling-stroke" />
              </svg>
              {#each arm as n (n.taxid)}
                <button onclick={() => choose(n)} title="Focus in living tree">
                  <span>{n.name}</span><small>{n.rank} · {n.taxid}</small>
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
    <div class="line">
      <button class="pill primary" onclick={() => connect(path[0]!, path.at(-1)!)}>
        Add pair to selection
      </button>
      <Command text={command('compare', args)} label="Copy comparison" /><Command
        text={command('path', { ...args, limit: 1000, offset: 0 })}
        label="Copy path"
      />
    </div>
  {:else if error}<p role="alert">{error}</p>
  {:else if !second}<div class="fork">
      <div class="eyebrow">Compare with</div>
      <h1>{a.name}</h1>
      <p>Use “Find second taxon” above to trace the path to another taxon.</p>
    </div>
  {:else}<p>Computing shared ancestry…</p>{/if}
</div>

<style>
  .compare {
    height: 100%;
    text-align: center;
    overflow: auto;
    padding: 4vh 5vw;
    background:
      radial-gradient(ellipse at bottom left, #273458, transparent 65%),
      radial-gradient(ellipse at bottom right, #392e38, transparent 60%);
    display: flex;
    flex-direction: column;
    align-items: center;
  }
  .line {
    margin: 18px 0;
    flex-wrap: wrap;
    justify-content: center;
  }
  .pickers button {
    overflow-wrap: anywhere;
    min-width: 0;
  }
  .pickers {
    display: grid;
    grid-template-columns: 1fr auto 1fr;
    align-items: center;
    gap: 2vw;
    width: min(100%, 900px);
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
    --accent: #ffbd97;
    --tint: #593b3a;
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
