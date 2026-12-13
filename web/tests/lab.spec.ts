import { test, expect, type Page } from '@playwright/test'
import { execFileSync, spawn, type ChildProcess } from 'node:child_process'
import { createInterface } from 'node:readline'
import { once } from 'node:events'
import { readFileSync, mkdtempSync, rmSync } from 'node:fs'
import { join } from 'node:path'
import { tmpdir } from 'node:os'

let dir: string, bin: string, db: string, server: ChildProcess, url: string
const full = process.env.TAXOGO_BROWSER_DB
test.beforeAll(async () => {
  dir = mkdtempSync(join(tmpdir(), 'taxogo-web-'))
  db = full || join(dir, 'db')
  bin = join(dir, 'taxogo')
  execFileSync('go', ['build', '-o', bin, './cmd/taxogo'], { cwd: '..' })
  if (!full) execFileSync('go', ['run', './testdata', db], { cwd: '..' })
  server = spawn(bin, ['serve', '1', '--db', db, '--json'], { cwd: dir })
  const lines = createInterface({ input: server.stdout! })
  const [line] = await Promise.race([
    once(lines, 'line'),
    once(server, 'exit').then(() => {
      throw Error('Failed to start explorer')
    }),
  ])
  url = JSON.parse(line).data.url
})
test.afterAll(async () => {
  if (server?.exitCode === null) {
    const done = once(server, 'exit')
    server.kill('SIGINT')
    await done
  }
  if (dir) rmSync(dir, { recursive: true, force: true })
})
async function open(page: Page, id = 9605) {
  const link = new URL(url)
  link.searchParams.set('taxid', String(id))
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  page.on('request', (req) => {
    if (req.url().startsWith('http') && new URL(req.url()).origin !== link.origin)
      errors.push(req.url())
  })
  page.on('console', (m) => {
    if (m.text().includes('Content Security Policy')) errors.push(m.text())
  })
  await page.goto(link.href)
  await expect(page.locator('.dock')).toBeVisible()
  expect(errors).toEqual([])
}
test('real binary, keyboard, camera and focus history', async ({ page }) => {
  await open(page, 1)
  await page.getByLabel('Zoom in').click()
  await expect(page.locator('.world')).toHaveAttribute('data-detail', 'close')
  await page.getByLabel('Reset camera').click()
  const name = full ? 'cellular organisms' : 'Homo'
  await page.getByLabel('Expand ' + name, { exact: true }).press('Enter')
  await expect(page.getByLabel('Collapse ' + name, { exact: true })).toBeVisible()
  await page.getByText('Focus', { exact: true }).click()
  await expect(page).not.toHaveURL(/taxid=1$/)
  await page.goBack()
  await expect(page.getByLabel('Collapse ' + name, { exact: true })).toBeVisible()
  await page.getByLabel('Collapse ' + name, { exact: true }).click()
  await expect(page.getByLabel('Expand ' + name, { exact: true })).toBeVisible()
})
test('atlas selection, recentering and provenance', async ({ page }) => {
  await open(page, 1)
  await page.getByText('Radial atlas').click()
  await page
    .locator('.atlas')
    .getByLabel('Inspect ' + (full ? 'cellular organisms' : 'Homo'), { exact: true })
    .press('Enter')
  await page.getByText('Center here').click()
  await expect(page.locator('.center')).not.toHaveText('root')
  await page.getByText('NCBI Taxonomy').click()
  await expect(page.locator('code')).toHaveText(new URL(url).searchParams.get('snapshot')!)
})
test('mobile search, inspect names and follow ID history', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await open(page)
  const input = page.getByLabel('Find a taxon')
  await input.fill('Homo sapiens')
  await page.getByLabel('Exact only').check()
  await input.press('Enter')
  await page.locator('.match').filter({ hasText: '9606' }).first().click()
  await expect(page.getByLabel('Inspect Homo sapiens', { exact: true })).toBeInViewport()
  await page.getByText('Inspect', { exact: true }).click()
  await expect(page.getByRole('dialog')).toContainText('scientific name')
  await page.keyboard.press('Escape')
  if (!full) {
    await input.click()
    await page.getByText('TaxID', { exact: true }).click()
    await input.fill('102')
    await input.press('Enter')
    await expect(page.getByRole('alert')).toContainText('DELETED_TAXID')
    await input.fill('101')
    await input.press('Enter')
    await expect(page.getByText('101 merged into 9606')).toBeVisible()
  }
})
test('JSON and Newick downloads equal CLI bytes at the depth cutoff', async ({ page }) => {
  await open(page)
  await page.getByText('Export', { exact: true }).click()
  await page.getByLabel('Edge depth').fill('0')
  await expect(page.getByRole('dialog')).toContainText('Truncated')
  for (const [label, flag] of [
    ['Save JSON', '--json'],
    ['Save Newick', '--newick'],
  ]) {
    const downloaded = page.waitForEvent('download')
    await page.getByText(label, { exact: true }).click()
    const file = await downloaded
    expect(readFileSync(await file.path())).toEqual(
      execFileSync(bin, [
        'tree',
        '9605',
        '--db',
        db,
        '--depth',
        '0',
        flag,
        '--snapshot',
        new URL(url).searchParams.get('snapshot')!,
      ]),
    )
  }
})
test('comparison follows selected IDs and swaps direction', async ({ page }) => {
  await open(page)
  await page.getByText('Compare', { exact: true }).click()
  const input = page.getByLabel('Find second taxon')
  await input.click()
  await page.getByText('TaxID', { exact: true }).click()
  await input.fill('9606')
  await input.press('Enter')
  await expect(page.getByText('1 down')).toBeVisible()
  await page.getByLabel('Swap taxa').click()
  await expect(page.getByText('1 up')).toBeVisible()
  await page.getByText('Add pair to selection').click()
  await expect(page.locator('.vertex.marked')).toHaveCount(2)
  await page.getByText('Focus', { exact: true }).click()
  await expect(page.locator('.dock')).toBeVisible()
  await page.getByRole('radio', { name: /Selection/ }).click()
  await expect(page.locator('.vertex.marked')).toHaveCount(2)
})
test('wide branches retain bounded pages', async ({ page }) => {
  test.skip(!full, 'Requires the benchmark snapshot')
  await open(page, 500585)
  await expect(page.locator('.node')).toHaveCount(51)
  await page.getByLabel('Next children').click()
  await expect(page.locator('.paging')).toContainText('51–100')
  await expect(page.locator('.node')).toHaveCount(51)
  await page.getByLabel('Previous children').click()
  await expect(page.locator('.paging')).toContainText('1–50')
})
test('UI SDK agent can switch views', async ({ page }) => {
  await page.goto('/tests/agent.html')
  await expect(page.getByText('Living tree')).toBeVisible()
  const result = await page.evaluate(async () => {
    const script = '/tests/agent.ts'
    return (await import(script)).inspect()
  })
  expect(result.labels).toContain('Explorer view')
  await expect(page.getByRole('radio', { name: 'Compare' })).toBeChecked()
})

test('benchmark branch matches the archived CLI result', async ({ page }) => {
  test.skip(!full, 'Requires the benchmark snapshot')
  const fixture = JSON.parse(readFileSync('tests/hominidae.json', 'utf8'))
  const result = await page.request.get(
    new URL('/api/tree?id=9604&depth=12&limit=1000', url).href,
    {
      headers: { 'X-Taxogo-Snapshot': fixture.snapshot },
    },
  )
  expect(await result.json()).toEqual(fixture)
})
test('late child responses cannot override a newer selection', async ({ page }) => {
  await open(page, 1)
  let release!: () => void
  const delay = new Promise<void>((resolve) => {
    release = resolve
  })
  await page.route('**/api/children?*', async (route) => {
    const response = await route.fetch()
    await delay
    await route.fulfill({ response })
  })
  const name = full ? 'cellular organisms' : 'Homo'
  const pending = page.waitForRequest('**/api/children?*')
  await page.getByLabel('Expand ' + name, { exact: true }).click()
  await pending
  await page.getByLabel('Inspect root', { exact: true }).click()
  release()
  await expect(page.getByLabel('Expand ' + name, { exact: true })).toBeVisible()
  await expect(page.locator('.dock h2')).toHaveText('root')
})

test('selection connects inputs and exports the pinned CLI bundle', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  await open(page, full ? 9606 : 1)
  await page.getByRole('button', { name: /Add to selection:/ }).press('Space')
  await page.getByRole('radio', { name: /Selection/ }).click()
  await expect(page.locator('.vertex')).toHaveCount(1)
  const input = page.getByLabel('Add a taxon')
  await input.click()
  await page.getByText('TaxID', { exact: true }).click()
  const ids = full ? [9606, 9598, 10090, 7955, 7227] : [1, 101]
  for (const [i, id] of ids.slice(1).entries()) {
    await input.fill(String(id))
    await input.press('Enter')
    await expect(page.locator('.vertex.marked')).toHaveCount(i + 2)
  }
  await expect(page.locator('.vertex')).toHaveCount(full ? 9 : 2)
  await expect(page.locator('.workspace')).toContainText(full ? '77 hidden' : '1 hidden')
  await expect(page.locator('.collection').getByText('Copy query')).toHaveAttribute(
    'title',
    'taxogo subtree ' +
      ids.join(' ') +
      ' --simplify --snapshot ' +
      new URL(url).searchParams.get('snapshot') +
      ' --json',
  )
  if (process.env.TAXOGO_SCREEN)
    await page.screenshot({ path: process.env.TAXOGO_SCREEN + '/selection.png' })
  const pending = page.waitForEvent('download')
  await page.getByText('Export ZIP').click()
  const file = await pending
  expect(readFileSync(await file.path())).toEqual(
    execFileSync(bin, ['subtree', ...ids.map(String), '--db', db, '--simplify', '--bundle'], {
      stdio: ['ignore', 'pipe', 'pipe'],
    }),
  )
  await page.getByLabel('Locate Homo sapiens').click()
  await expect(page.locator('.picked.vertex')).toContainText('Homo sapiens')
  await page
    .getByRole('button', { name: /Reveal .* hidden ancestors before Homo sapiens/ })
    .press('Enter')
  await expect(page.getByRole('radio', { name: 'Full' })).toBeChecked()
  await expect(page.locator('.picked.vertex')).toContainText('Homo')
  await expect(page.locator('.vertex')).toHaveCount(full ? 86 : 3)
  await input.fill('9606')
  await input.press('Enter')
  await expect(page.getByRole('status')).toContainText('already selected')
  await page.getByRole('radio', { name: 'Compact' }).press('Space')
  await expect(page.locator('.vertex')).toHaveCount(full ? 9 : 2)
  await page.setViewportSize({ width: 390, height: 844 })
  if (process.env.TAXOGO_SCREEN)
    await page.screenshot({ path: process.env.TAXOGO_SCREEN + '/small.png' })
  expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390)
  await page.getByRole('button', { name: 'Remove Homo sapiens' }).click()
  await expect(page.locator('.vertex.marked')).toHaveCount(ids.length - 1)
  await page.getByText('Clear', { exact: true }).click()
  await expect(page.getByText('Trace shared ancestry')).toBeVisible()
  expect(errors).toEqual([])
})

test('pasted TaxIDs resolve atomically and atlas additions survive navigation', async ({
  page,
}) => {
  await open(page, 9605)
  await page.getByText('Radial atlas').click()
  await page
    .locator('.atlas')
    .getByRole('button', { name: 'Add to selection: Homo', exact: true })
    .click()
  await page.getByRole('radio', { name: /Selection/ }).click()
  await page.getByText('Edit IDs').click()
  const input = page.getByLabel('Selection TaxIDs')
  await expect(input).toHaveValue('9605')
  await input.fill('9605, nope')
  await page.getByText('Apply selection').click()
  await expect(page.getByRole('alert')).toContainText('input 2')
  await input.fill('9605, 9007199254740991')
  await page.getByText('Apply selection').click()
  await expect(page.getByRole('alert')).toContainText('input 2')
  await page.keyboard.press('Escape')
  await expect(page.locator('.vertex.marked')).toHaveCount(1)
  await page.getByText('Edit IDs').click()
  await input.fill(full ? '9606,9598\n10090 7955 7227,9606' : '1,101\n9606')
  await page.getByText('Apply selection').click()
  await expect(page.locator('.vertex.marked')).toHaveCount(full ? 5 : 2)
  await expect(page.getByRole('status')).toContainText('Duplicate')
  if (!full) await expect(page.locator('.items')).toContainText('101 → 9606')
  await page.getByText('Clear', { exact: true }).click()
  const search = page.getByLabel('Add a taxon')
  await search.fill('Homo sapiens')
  await search.press('Enter')
  await page.locator('.match').filter({ hasText: '9606' }).first().click()
  await expect(page.locator('.vertex.marked')).toContainText('Homo sapiens')
})

test('agent readiness launches the pinned selection and browser edits replay', async ({ page }) => {
  const pin = new URL(url).searchParams.get('snapshot')!
  const ids = full ? ['9606', '9598', '10090', '7955', '7227'] : ['1', '101', '9606']
  const kept = full ? ids : ids.slice(0, 2)
  const child = spawn(bin, ['serve', ...ids, '--snapshot', pin, '--json', '--db', db], { cwd: dir })
  const lines = createInterface({ input: child.stdout! })
  try {
    const [line] = await Promise.race([
      once(lines, 'line'),
      once(child, 'exit').then(() => {
        throw Error('No selection readiness')
      }),
    ])
    const ready = JSON.parse(line)
    expect(ready.snapshot).toBe(pin)
    expect(ready.data.inputs).toEqual(ids.map(Number))
    expect(ready.data.view).toBe('selection')
    expect(ready.data.root).toBe(full ? 33213 : 1)
    expect(ready.data.simplified).toBe(true)
    const calls: string[] = []
    page.on('request', (req) => calls.push(new URL(req.url()).pathname))
    await page.goto(ready.data.url)
    await expect(page.getByRole('radio', { name: /Selection/ })).toBeChecked()
    await expect(page.locator('.vertex')).toHaveCount(full ? 9 : 2)
    expect(calls.filter((p) => p === '/api/subtree')).toHaveLength(1)
    expect(calls).not.toContain('/api/children')
    if (!full) await expect(page.locator('.items')).toContainText('101 → 9606')
    await page.getByRole('radio', { name: 'Full' }).click()
    await expect(page.locator('.vertex')).toHaveCount(full ? 86 : 3)
    const command = 'taxogo serve --selection ' + kept.join(' ') + ' --full --snapshot ' + pin
    await expect(page.getByText('Copy launch', { exact: true })).toHaveAttribute('title', command)
    const link = await page.getByText('Copy link').getAttribute('title')
    expect(link).toBe(page.url())
    await page.reload()
    await expect(page.getByRole('radio', { name: 'Full' })).toBeChecked()
    await expect(page.locator('.vertex')).toHaveCount(full ? 86 : 3)
    await page.getByText('NCBI Taxonomy').click()
    await expect(page.getByText('Copy launch command')).toHaveAttribute('title', command)
    await page.keyboard.press('Escape')
    await page.getByRole('button', { name: 'Remove Homo sapiens' }).click()
    await expect(page.locator('.vertex.marked')).toHaveCount(kept.length - 1)
    await page.reload()
    await expect(page.locator('.vertex.marked')).toHaveCount(kept.length - 1)
    await page.getByText('Focus', { exact: true }).click()
    await expect(page.locator('.dock')).toBeVisible()
    await expect(page).not.toHaveURL(/#selection/)
    await page.goBack()
    await expect(page.getByRole('radio', { name: 'Full' })).toBeChecked()
    await page.getByText('Living tree', { exact: true }).click()
    await expect(page.locator('.node').nth(1)).toBeVisible()
    await page.goto(link!.split('#')[0] + '#selection=1,01')
    await expect(page.getByRole('alert')).toContainText('input 2')
  } finally {
    lines.close()
    if (child.exitCode === null) {
      const done = once(child, 'exit')
      child.kill('SIGINT')
      await done
    }
  }
})

function selectionAtLimit() {
  const rows = JSON.parse(
    execFileSync(
      bin,
      ['descendants', '1', '--db', db, '--limit', '999', '--fields', 'taxid', '--json'],
      { encoding: 'utf8' },
    ),
  ).data
  const ids = rows.map((n: { taxid: number }) => n.taxid).join(',')
  return { ids, rows }
}

test('over-budget edits preserve the last valid link and older invalid links can be repaired', async ({
  page,
}) => {
  test.skip(!full, 'Requires the benchmark snapshot')
  const { ids } = selectionAtLimit()
  await page.goto(url + '#selection=' + ids)
  await expect(page.getByText('Export ZIP')).toBeVisible()
  const valid = page.url()
  const input = page.getByLabel('Add a taxon')
  await input.click()
  await page.getByText('TaxID', { exact: true }).click()
  await input.fill('9606')
  await input.press('Enter')
  await expect(page.getByRole('alert')).toContainText('TREE_LIMIT')
  expect(page.url()).toBe(valid)
  await page.reload()
  await expect(page.getByText('Export ZIP')).toBeVisible()
  await expect(page.locator('.item')).toHaveCount(999)
  await page.goto(valid + ',9606')
  await page.reload()
  await expect(page.getByRole('alert')).toContainText('TREE_LIMIT')
  await page.getByText('Edit IDs').click()
  await expect(page.getByLabel('Selection TaxIDs')).toHaveValue(
    ids.replaceAll(',', '\n') + '\n9606',
  )
  await page.getByLabel('Selection TaxIDs').fill('9606 9598')
  await page.getByText('Apply selection').click()
  await expect(page.locator('.vertex.marked')).toHaveCount(2)
  await expect(page).toHaveURL(/#selection=9606,9598$/)
})

test('Compare adds both new endpoints or neither at the selection limit', async ({ page }) => {
  test.skip(!full, 'Requires the benchmark snapshot')
  const { ids, rows } = selectionAtLimit()
  await page.goto(url + '#selection=' + ids)
  await expect(page.getByText('Export ZIP')).toBeVisible()
  await page.getByText('Compare', { exact: true }).click()
  const input = page.getByLabel('Find second taxon')
  await input.click()
  await page.getByText('TaxID', { exact: true }).click()
  await input.fill('9606')
  await input.press('Enter')
  await page.getByText('Add pair to selection').click()
  await expect(page.getByText(/Pair not added/)).toBeVisible()
  await expect(page.locator('.item')).toHaveCount(999)
  expect(new URL(page.url()).hash).toBe('#selection=' + ids)
  await page.getByText('Compare', { exact: true }).click()
  await input.click()
  await page.getByText('TaxID', { exact: true }).click()
  await input.fill(String(rows[0].taxid))
  await input.press('Enter')
  await expect(page.getByText('1 down')).toBeVisible()
  await page.getByText('Add pair to selection').click()
  await expect(page.locator('.item')).toHaveCount(1000)
  await expect(page.getByText('Export ZIP')).toBeVisible()
  expect(new URL(page.url()).hash).toBe('#selection=' + ids + ',1')
})
