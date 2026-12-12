import { createAgent } from '@ui-sdk/svelte/agent'

const agent = createAgent()
await import('../src/main')
export async function inspect() {
  const labels = agent.snapshot().map((entry) => entry.label)
  const result = await agent.act({
    steps: [{ ref: 'Explorer view', action: 'setValue', args: ['Compare'] }],
  })
  return { labels, result }
}
