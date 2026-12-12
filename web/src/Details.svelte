<script lang="ts">
  import { onDestroy } from 'svelte'
  import {
    read,
    query,
    message,
    command,
    snapshot,
    type Taxon,
    type Name,
    type Reply,
    type Branch,
  } from './lib/taxa'
  import Command from './Command.svelte'
  let { taxon, id, exporting }: { taxon: Taxon; id: string; exporting: boolean } = $props()
  let depth = $state(2),
    limit = $state(50),
    offset = $state(0),
    failure = $state('')
  let names = $state.raw<Reply<Name[]>>()
  let preview = $state.raw<Reply<Branch>>()
  let json = $state('')
  let params = $derived({ id, depth, limit })
  let refresh = $state(0)
  const life = new AbortController()
  onDestroy(() => life.abort())
  $effect(() => {
    const request = new AbortController()
    failure = ''
    void refresh
    async function load() {
      if (exporting) {
        preview = undefined
        if (
          !Number.isInteger(depth) ||
          !Number.isInteger(limit) ||
          depth < 0 ||
          depth > 64 ||
          limit < 1 ||
          limit > 1000
        ) {
          failure = 'Choose a depth from 0 to 64 and a node limit from 1 to 1,000.'
          return
        }
        const raw = await (await read('tree', params, request.signal)).text()
        const result: Reply<Branch> = JSON.parse(raw)
        if (result.snapshot !== snapshot || result.schema_version !== 1)
          throw Error('Snapshot or contract changed.')
        if (!request.signal.aborted) {
          json = raw
          preview = result
        }
      } else {
        names = undefined
        const page = await query<Name[]>('names', { id, offset, limit: 50 }, request.signal)
        if (!request.signal.aborted) names = page
      }
    }
    load().catch((e) => {
      if (!request.signal.aborted) failure = message(e)
    })
    return () => request.abort()
  })
  async function download(newick: boolean) {
    try {
      const name = taxon.taxid + '-' + snapshot.slice(7, 15) + '-d' + depth + '-n' + limit
      const text = newick
        ? await (await read('tree', { ...params, format: 'newick' }, life.signal)).text()
        : json
      if (life.signal.aborted) return
      const a = document.createElement('a')
      a.href = URL.createObjectURL(
        new Blob([text], { type: newick ? 'text/plain' : 'application/json' }),
      )
      a.download = name + (newick ? '.nwk' : '.json')
      a.click()
      setTimeout(() => URL.revokeObjectURL(a.href), 1000)
    } catch (e) {
      failure = message(e)
    }
  }
</script>

<h2>{taxon.name}</h2>
<p>{taxon.rank} · TaxID {taxon.taxid} · {snapshot.slice(7, 15)}</p>
{#if id !== String(taxon.taxid)}<p class="warning">{id} merged into {taxon.taxid}</p>{/if}
{#if exporting}
  <p>
    Export starts at this taxon, independent of open branches. The root counts toward the limit.
  </p>
  <div class="line">
    <label>Edge depth <input type="number" min="0" max="64" bind:value={depth} /></label>
    <label>Node limit <input type="number" min="1" max="1000" bind:value={limit} /></label>
  </div>
  {#if preview}
    {@const tree = preview.data}
    <p class:warning={tree.truncated}>
      {tree.nodes.length} nodes · {tree.truncated ? 'Truncated' : 'Complete'}
    </p>
    <div class="list">
      {#each tree.nodes as node (node.taxid)}
        <p style:padding-left={node.level * 14 + 'px'}>
          {node.name} <small>{node.taxid}</small>
          {#if node.omitted_children}<span class="warning">
              · {node.omitted_children} direct children omitted
            </span>{/if}
        </p>
      {/each}
    </div>
    <p>Some readers discard Newick comments. Keep JSON for snapshot and cutoff details.</p>
    <div class="line">
      <button class="pill primary" onclick={() => download(false)}>Save JSON</button>
      <button class="pill" onclick={() => download(true)}>Save Newick</button>
    </div>
    <div class="line">
      <Command text={command('tree', params)} label="Copy JSON command" />
      <Command
        text={command('tree', { ...params, format: 'newick' })}
        label="Copy Newick command"
      />
    </div>
  {/if}
{:else}
  <p>Parent {taxon.parent ?? '—'} · Depth {taxon.depth} · {taxon.child_count} direct children</p>
  <div class="line">
    <Command text={command('get', { id })} label="Copy lookup" /><Command
      text={command('lineage', { id, limit: 1000, offset: 0 })}
      label="Copy lineage"
    />
  </div>
  <h3>Names in this snapshot</h3>
  {#if names}
    <div class="list">
      {#each names.data as n}<p>
          {n.name} <small>{n.name_class}{n.unique_name ? ' · ' + n.unique_name : ''}</small>
        </p>{/each}
    </div>
    <div class="line">
      {#if offset}<button onclick={() => (offset -= 50)}>Previous</button>{/if}
      {#if names.page!.next_offset !== null}<button
          onclick={() => (offset = names!.page!.next_offset!)}
        >
          Next
        </button>{/if}
      <Command text={command('names', { id, limit: 50, offset })} label="Copy names query" />
    </div>
  {/if}
{/if}
{#if failure}<p role="alert">{failure}</p>
  <button onclick={() => refresh++}>Retry</button>
{:else if !preview && !names}<p>Loading…</p>{/if}

<style>
  input {
    border: 1px solid var(--rule);
    padding: 8px;
    width: 78px;
    border-radius: 8px;
  }
  .list {
    max-height: 30vh;
    overflow: auto;
    background: var(--bg);
    border-radius: 8px;
    padding: 12px;
  }
  .list p {
    padding: 5px 0;
    overflow-wrap: anywhere;
  }
</style>
