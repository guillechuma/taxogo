import { test, expect } from '@playwright/test'

test.beforeEach(async ({ page }) => {
  await page.goto('/')
  await expect(page.getByText('Living tree')).toBeVisible()
})

test('camera, expansion, collapse and focus', async ({ page }) => {
  const world = page.locator('.world')
  const transform = () => world.evaluate((el) => getComputedStyle(el).transform)
  const before = await transform()
  await page.getByLabel('Zoom in').click()
  await expect.poll(transform).not.toEqual(before)
  await expect(world).toHaveAttribute('data-detail', 'close')
  await page.getByLabel('Reset camera').click()
  await page.getByLabel('Expand Homo sapiens', { exact: true }).click()
  await expect(page.getByLabel('Inspect Homo sapiens neanderthalensis')).toBeVisible()
  await page.getByLabel('Collapse Homo sapiens', { exact: true }).click()
  await expect(page.getByLabel('Inspect Homo sapiens neanderthalensis')).toHaveCount(0)
  await page.getByText('Focus', { exact: true }).click()
  await expect(page.getByLabel('Inspect Pan', { exact: true })).toHaveCount(0)
  await page.getByText('Parent', { exact: true }).click()
  await expect(page.getByLabel('Inspect Homo heidelbergensis')).toBeVisible()
})

test('atlas selection, recentering and provenance', async ({ page }) => {
  await page.getByText('Radial atlas').click()
  await page.getByLabel('Inspect Gorilla', { exact: true }).press('Enter')
  await page.getByText('Center here').click()
  await expect(page.locator('.center')).toHaveText('Gorilla')
  await page.getByText('Reset', { exact: true }).click()
  await expect(page.locator('.center')).toHaveText('Hominidae')
  await page.getByText('NCBI Taxonomy').click()
  await expect(page.locator('code')).toHaveText(/tree 9604 .*sha256:[a-f0-9]{64} --json/)
})

test('asymmetric paths, swap and same taxon', async ({ page }) => {
  await page.getByText('Compare', { exact: true }).first().click()
  await expect(page.getByText('4 edges')).toBeVisible()
  await page.getByLabel('Taxon B', { exact: true }).selectOption('9605')
  await expect(page.getByText('1 up')).toBeVisible()
  await page.getByLabel('Swap taxa').click()
  await expect(page.getByText('1 down')).toBeVisible()
  await page.getByLabel('Taxon A', { exact: true }).selectOption('9606')
  await expect(page.getByText('0 edges')).toBeVisible()
})

test('mobile search reveals selected taxon', async ({ page }) => {
  await page.setViewportSize({ width: 390, height: 844 })
  await expect(page.getByLabel('Inspect Homo sapiens', { exact: true })).toBeInViewport()
  await page.getByLabel('Search Hominidae').fill('9601')
  await page.getByText('Pongo abelii 9601').click()
  await expect(page.getByLabel('Inspect Pongo abelii', { exact: true })).toBeInViewport()
})

test('UI SDK agent can switch views', async ({ page }) => {
  await page.goto('/tests/agent.html')
  await expect(page.getByText('Living tree')).toBeVisible()
  const result = await page.evaluate(async () => {
    const script = '/tests/agent.ts'
    return (await import(script)).inspect()
  })
  expect(result.labels).toContain('Explorer view')
  await expect(page.getByText('4 edges'), JSON.stringify(result)).toBeVisible()
})
