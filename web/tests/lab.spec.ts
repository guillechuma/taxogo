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
