<script lang="ts">
  import { Check, Copy } from '@lucide/svelte'
  let { text, label = 'Copy command' }: { text: string; label?: string } = $props()
  let copied = $state(''),
    fallback = $state(false)
  async function copy() {
    try {
      await navigator.clipboard.writeText(text)
      copied = text
    } catch {
      fallback = true
    }
  }
</script>

<button class="pill" onclick={copy} title={text}>
  {#if copied === text}<Check size={15} />Copied{:else}<Copy size={15} />{label}{/if}
</button>
{#if fallback}<code>{text}</code>{/if}
