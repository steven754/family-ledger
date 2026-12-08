import { test, expect } from '@playwright/test'

test.use({ isMobile: true, hasTouch: true })

test('category payer scope, member expense pagination, preserved range and stale responses on mobile', async ({ page, request }, testInfo) => {
  const errors = []
  page.on('pageerror', error => errors.push(error.message))
  const suffix = `${Date.now()}-${testInfo.project.name}`
  const password = 'testpassword123'
  const ownerName = '付款人昵称较长的家人'
  async function call(client, method, path, token, data) {
    const response = await client.fetch(`/api${path}`, { method, headers: token ? { Authorization: `Bearer ${token}` } : {}, data })
    expect(response.ok(), await response.text()).toBeTruthy()
    return (await response.json()).data
  }
  const owner = await call(page.request, 'POST', '/auth/register', '', {email:`scope-owner-${suffix}@example.test`,display_name:ownerName,password})
  const partner = await call(request, 'POST', '/auth/register', '', {email:`scope-partner-${suffix}@example.test`,display_name:'另一位家人',password})
  const empty = await call(request, 'POST', '/auth/register', '', {email:`scope-empty-${suffix}@example.test`,display_name:'暂无支出的家人',password})
  const [ledger] = await call(request, 'GET', '/ledgers', owner.access_token)
  for (const member of [partner, empty]) await call(request, 'POST', '/ledgers/join', member.access_token, {invite_code:ledger.invite_code})
  const prefix = `/ledgers/${ledger.id}`
  const categories = await call(request, 'GET', `${prefix}/categories`, owner.access_token)
  const accounts = await call(request, 'GET', `${prefix}/accounts`, owner.access_token)
  const expenses = categories.filter(c => c.kind === 'EXPENSE')
  const income = categories.find(c => c.kind === 'INCOME')
  await page.goto('/')
  await expect(page.locator('.summary-grid')).toBeVisible()
  const dates = await page.evaluate(() => {
    const today = new Date()
    const format = d => `${d.getFullYear()}-${String(d.getMonth()+1).padStart(2,'0')}-${String(d.getDate()).padStart(2,'0')}`
    return {from:format(new Date(today.getFullYear(),today.getMonth()-1,1)),to:format(new Date(today.getFullYear(),today.getMonth(),0)),current:format(today)}
  })
  async function create(overrides = {}) {
    return call(request, 'POST', `${prefix}/entries`, partner.access_token, {type:'EXPENSE',currency:'CNY',amount_minor:100,fx_rate_micros:1000000,day:dates.from,occurred_at:'2020-01-01T08:00:00Z',paid_by_user_id:owner.user.id,category_id:expenses[0].id,account_id:accounts[0].id,note:'个人支出',meta:{},...overrides})
  }
  for (let i = 0; i < 42; i++) {
    await create({category_id:expenses[i < 31 ? 0 : 1].id,day:i%2?dates.from:dates.to,note:`个人支出-${i}`, ...(i===30?{currency:'USD',fx_rate_micros:3000000}:{})})
  }
  await create({paid_by_user_id:partner.user.id,amount_minor:600,note:'另一人的支出'})
  await create({day:dates.current,amount_minor:777,note:'本月支出'})
  await create({type:'INCOME',category_id:income.id,amount_minor:20000,note:'不应混入的收入'})
  await create({type:'TRANSFER',category_id:null,meta:{to_account_id:accounts[1].id},amount_minor:200,note:'不应混入的转账'})
  const deleted = await create({amount_minor:900,note:'已删除支出'})
  await call(request, 'DELETE', `${prefix}/entries/${deleted.id}?version=1`, owner.access_token)
  await page.locator('.bottom-nav').getByRole('button', {name:'统计',exact:true}).click()
  await page.locator('.stats-range button').click()
  await page.getByRole('button',{name:'上月',exact:true}).click()
  await expect(page.locator('.stats-totals .expense')).toHaveText('¥50.00')
  const totals = await page.locator('.stats-totals').innerText()
  const trend = await page.locator('.trend').innerHTML()
  async function choosePerson(name) {
    await page.getByRole('button',{name:'筛选分类统计成员'}).click()
    await page.locator('.van-action-sheet').getByRole('button',{name,exact:true}).click()
  }
  await choosePerson(ownerName)
  await expect(page.locator('.category-scope')).toHaveText(`${ownerName} · 支出合计 ¥44.00`)
  await expect(page.locator('.category-chart .member-line').nth(0)).toContainText('75.0%')
  await expect(page.locator('.category-chart .member-line').nth(1)).toContainText('25.0%')
  expect(await page.locator('.stats-totals').innerText()).toBe(totals)
  expect(await page.locator('.trend').innerHTML()).toBe(trend)
  for (const width of [320,390,430,768,1440]) {
    await page.setViewportSize({width,height:844})
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  }
  await page.setViewportSize({width:390,height:844})
  await page.evaluate(() => window.scrollTo(0,0))
  await page.screenshot({path:testInfo.outputPath('member-category-mobile.png'),fullPage:true,animations:'disabled'})
  // The full row, including the bar, must open the payer's expenses.
  await page.getByRole('button',{name:`查看${ownerName}的支出明细`}).locator('.bar-track').click()
  await expect(page.getByLabel('成员明细范围')).toContainText(`${ownerName}的支出明细`)
  await expect(page.getByLabel('成员明细范围')).toContainText(`${dates.from} 至 ${dates.to}`)
  await expect(page.getByLabel('筛选成员',{exact:true})).toHaveValue(String(owner.user.id))
  await expect(page.getByLabel('筛选账单类型')).toHaveValue('EXPENSE')
  await expect(page.locator('.entry-row')).toHaveCount(40)
  await page.evaluate(() => window.scrollTo(0, document.body.scrollHeight))
  await expect(page.locator('.entry-row')).toHaveCount(42)
  for (const row of await page.locator('.entry-row').allTextContents()) expect(row).toContain('个人支出-')
  await page.setViewportSize({width:320,height:568})
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true)
  expect((await page.getByLabel('筛选成员',{exact:true}).boundingBox()).width).toBeGreaterThan(130)
  expect((await page.getByLabel('筛选账单类型').boundingBox()).width).toBeGreaterThan(130)
  await page.evaluate(() => window.scrollTo(0,0))
  await page.screenshot({path:testInfo.outputPath('member-entries-mobile.png'),animations:'disabled'})
  await page.getByRole('button',{name:'返回统计'}).click()
  await expect(page.locator('.stats-range button')).toContainText('上月')
  await expect(page.locator('.category-scope')).toHaveText(`${ownerName} · 支出合计 ¥44.00`)
  await choosePerson('暂无支出的家人')
  await expect(page.locator('.category-chart')).toContainText('暂无支出的家人在此期间暂无支出')
  await page.getByRole('button',{name:'查看暂无支出的家人的支出明细'}).click()
  await expect(page.getByText('当前筛选下暂无账单')).toBeVisible()
  await page.getByRole('button',{name:'返回统计'}).click()
  await expect(page.locator('.category-chart')).toContainText('暂无支出的家人在此期间暂无支出')
  // A slower response for a previous selection must not overwrite the latest one.
  let release, started
  const startedPromise = new Promise(resolve => { started=resolve })
  const gate = new Promise(resolve => { release=resolve })
  const pattern = `**/api/ledgers/${ledger.id}/statistics?**`
  await page.route(pattern, async route => {
    if (new URL(route.request().url()).searchParams.get('category_paid_by_user_id') === String(owner.user.id)) {
      const response = await route.fetch()
      started()
      await gate
      await route.fulfill({response})
    } else await route.continue()
  })
  await choosePerson(ownerName)
  await startedPromise
  await choosePerson('另一位家人')
  await expect(page.locator('.category-scope')).toHaveText('另一位家人 · 支出合计 ¥6.00')
  release()
  await page.unrouteAll({behavior:'wait'})
  await expect(page.locator('.category-scope')).toHaveText('另一位家人 · 支出合计 ¥6.00')
  await page.locator('.stats-range button').click()
  await page.getByRole('button',{name:'自定义',exact:true}).click()
  await page.locator('.van-calendar__confirm').click()
  await expect(page.locator('.stats-range button')).toContainText('自定义')
  const customRange = (await page.locator('.totals-hint').textContent()).split(' · ')[0]
  await page.getByRole('button',{name:`查看${ownerName}的支出明细`}).click()
  await expect(page.getByLabel('成员明细范围')).toContainText(customRange)
  await page.getByRole('button',{name:'返回统计'}).click()
  await expect(page.locator('.stats-range button')).toContainText('自定义')
  await expect(page.getByRole('button',{name:'筛选分类统计成员'})).toContainText('另一位家人')
  expect(errors).toEqual([])
})
