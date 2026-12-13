<script lang="ts">
  import { onDestroy } from 'svelte'
  import { Button } from '@ui-sdk/svelte/button'
  import { Textarea } from '@ui-sdk/svelte/textarea'
  import { query, message, type Entry, type Identity } from './lib/taxa'
  let { ids, apply }: { ids: string[]; apply: (items: Entry[], duplicates: number) => void } =
    $props()
  let dialog: HTMLDialogElement
  let text = $state(''),
    failure = $state(''),
    pending = $state(false)
  let request: AbortController | undefined
  onDestroy(() => request?.abort())
  function open() {
    text = ids.join('\n')
    failure = ''
    dialog.showModal()
  }
  async function submit() {
    const values = text.trim().split(/[\s,]+/)
    if (values.length > 1000) {
      failure = 'Use at most 1,000 TaxIDs.'
      return
    }
    const bad = values.findIndex((v) => !/^[1-9]\d*$/.test(v) || !Number.isSafeInteger(Number(v)))
    if (bad !== -1) {
      failure = 'Check TaxID at input ' + (bad + 1) + '.'
      return
    }
    const controller = (request = new AbortController())
    pending = true
    failure = ''
    try {
      const response = await query<{ nodes: Identity[] }>(
        'subtree',
        { ids: values.join(','), simplify: 'true' },
        controller.signal,
      )
      if (controller.signal.aborted || !dialog.open) return
      const redirects = new Map(response.redirects?.map((r) => [r.position, r.to]))
      const nodes = new Map(response.data.nodes.map((n) => [n.taxid, n]))
      const items = new Map<number, Entry>()
      values.forEach((requested, i) => {
        const id = redirects.get(i + 1) ?? Number(requested)
        const n = nodes.get(id)!
        if (!items.has(id)) items.set(id, { taxid: id, requested, name: n.name, rank: n.rank })
      })
      apply([...items.values()], values.length - items.size)
      dialog.close()
    } catch (e) {
      if (!controller.signal.aborted) failure = message(e)
    } finally {
      if (controller === request) pending = false
    }
  }
</script>

<Button onclick={open}>{ids.length ? 'Edit IDs' : 'Paste IDs'}</Button>
<dialog
  class="panel"
  bind:this={dialog}
  aria-label="Edit selection"
  onclose={() => request?.abort()}
>
  <h2>Selection by TaxID</h2>
  <p>
    Separate IDs with spaces, commas or new lines. The first occurrence of each current taxon is
    kept.
  </p>
  <Textarea
    aria-label="Selection TaxIDs"
    rows={6}
    bind:value={text}
    disabled={pending}
    placeholder="9606, 9598, 10090"
  />
  {#if failure}<p role="alert">{failure}</p>{/if}
  <div class="line">
    <Button class="pill primary" disabled={!text.trim() || pending} onclick={submit}>
      Apply selection
    </Button>
    <Button class="pill" onclick={() => dialog.close()}>Cancel</Button>
  </div>
</dialog>

<style>
  dialog :global(textarea) {
    display: block;
    width: 100%;
    background: var(--bg);
    color: var(--ink);
    font: 14px/1.6 monospace;
    padding: 14px;
    border: 1px solid var(--rule);
    border-radius: 8px;
    resize: vertical;
  }
</style>
