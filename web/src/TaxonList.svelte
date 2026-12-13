<script lang="ts">
  import { onDestroy } from 'svelte'
  import { Button } from '@ui-sdk/svelte/button'
  import { Textarea } from '@ui-sdk/svelte/textarea'
  import { message } from './lib/taxa'
  import { resolveSelection, type Prepared } from './lib/selection'
  let {
    ids,
    simple,
    apply,
  }: { ids: string[]; simple: boolean; apply: (result: Prepared) => void } = $props()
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
    const controller = (request = new AbortController())
    pending = true
    failure = ''
    try {
      const result = await resolveSelection(values, simple, controller.signal)
      if (controller.signal.aborted || !dialog.open) return
      apply(result)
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
