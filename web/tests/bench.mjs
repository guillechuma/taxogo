import { chromium } from 'playwright'

const address = new URL(process.argv[2])
if (address.hostname !== '127.0.0.1' || address.protocol !== 'http:')
  throw Error('Use the loopback URL from taxogo serve')
address.searchParams.set('taxid', '207598')
const browser = await chromium.launch({ channel: 'chrome' })
try {
  const page = await browser.newPage({ reducedMotion: 'reduce' })
  await page.goto(address.href)
  await page.getByLabel('Expand Homo', { exact: true }).waitFor({ timeout: 5000 })
  const output = await page.evaluate(async () => {
    performance.setResourceTimingBufferSize(1000)
    const frame = () => new Promise((resolve) => requestAnimationFrame(resolve))
    const button = (label) => document.querySelector('[aria-label="' + label + '"]')
    const measure = async (start, done, reset) => {
      const samples = []
      for (let i = 0; i < 101; i++) {
        const t = performance.now()
        start()
        while (!done()) {
          if (performance.now() - t > 2500) throw Error('Interaction did not finish')
          await frame()
        }
        await frame()
        if (i) samples.push(performance.now() - t)
        reset()
        await frame()
      }
      samples.sort((a, b) => a - b)
      return { p50: samples[49], p95: samples[94] }
    }
    const children = await measure(
      () => button('Expand Homo').click(),
      () => button('Inspect Homo sapiens'),
      () => button('Collapse Homo').click(),
    )
    const input = button('Find a taxon')
    input.focus()
    input.value = 'a'
    input.dispatchEvent(new Event('input', { bubbles: true }))
    await frame()
    const search = await measure(
      () => button('Run search').click(),
      () => document.querySelector('.match'),
      () => input.dispatchEvent(new Event('input', { bubbles: true })),
    )
    const queries = performance.getEntriesByType('resource').filter((e) => e.name.includes('/api/'))
    return {
      children,
      search,
      requests: queries.length,
      bytes: queries.reduce((sum, e) => sum + e.encodedBodySize, 0),
    }
  })
  console.log(
    JSON.stringify({
      snapshot: address.searchParams.get('snapshot'),
      chrome: browser.version(),
      ...output,
    }),
  )
} finally {
  await browser.close()
}
