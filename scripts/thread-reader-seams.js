async (page) => {
  const origin = new URL(page.url()).origin;
  const assert = (condition, message) => { if (!condition) throw new Error(message); };
  const pause = () => page.evaluate(() => new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve))));
  const pages = [];
  page.on('request', (request) => {
    const url = new URL(request.url());
    if (url.pathname.endsWith('/messages')) pages.push(url.searchParams.toString().split('&')[0]);
  });
  for (const mobile of [false, true]) {
    await page.setViewportSize(mobile ? {width: 390, height: 844} : {width: 1440, height: 900});
    await page.goto(origin + (mobile ? '/web/share/seams' : '/threads/T-seams'));
    const prompts = page.locator('.popup-item');
    await prompts.last().waitFor({state: 'attached'});
    assert(await prompts.count() === 5, 'partial prompt rail');
    if (mobile) {
      await page.locator('.mobile-nav').click();
      await prompts.last().click();
    } else await page.locator('.bar-item').last().click();
    await page.locator('#turn-500').waitFor();
    assert(await page.locator('#turn-500').evaluate((node) => node.getBoundingClientRect().top >= document.querySelector('.topbar').getBoundingClientRect().bottom - 1), 'selected question hidden by top bar');
    assert(!pages.some((cursor) => cursor.startsWith('after=')), 'seek drained intermediate pages');
    const client = await page.context().newCDPSession(page);
    if (mobile) await client.send('Emulation.setTouchEmulationEnabled', {enabled: true});
    for (const [edge, prior, landmark, firstVisible] of [[500, 400, 500, 401], [400, 300, 401, 300]]) {
      await page.evaluate(() => window.scrollTo({top: 0, behavior: 'instant'}));
      await pause();
      const mark = page.locator(`#turn-${landmark}`);
      let resume;
      const gate = new Promise((resolve) => { resume = resolve; });
      const pattern = `**/messages?before=${edge}&*`;
      await page.route(pattern, async (route) => { await gate; await route.continue(); }, {times: 1});
      const requested = page.waitForRequest(pattern, {timeout: 5000});
      if (mobile) {
        await client.send('Input.dispatchTouchEvent', {type: 'touchStart', touchPoints: [{x: 180, y: 400}]});
        await client.send('Input.dispatchTouchEvent', {type: 'touchMove', touchPoints: [{x: 180, y: 435}]});
        await page.waitForTimeout(180);
        await client.send('Input.dispatchTouchEvent', {type: 'touchEnd', touchPoints: []});
      } else {
        await page.mouse.move(600, 460);
        await page.mouse.wheel(0, -1);
      }
      await requested;
      await pause();
      const top = await mark.evaluate((node) => node.getBoundingClientRect().top);
      resume();
      await page.locator(`#turn-${firstVisible}`).waitFor({state: 'attached', timeout: 5000});
      await pause();
      const displacement = Math.abs(top - await mark.evaluate((node) => node.getBoundingClientRect().top));
      assert(displacement <= 3, `prepend ${edge} → ${prior} shifted ${displacement}px (mobile=${mobile})`);
    }
    assert(pages.join(',') === ',from=500,before=500,before=400', `unexpected requests: ${pages}`);
    pages.length = 0;
    const ids = await page.locator('.msg').evaluateAll((nodes) => nodes.map((node) => Number(node.id.slice(5))));
    assert(ids[0] === 300 && ids.includes(500) && ids.every((id, index) => index === 0 || id === ids[index - 1] + (id === 401 ? 3 : 1)), 'overlapping, missing or unordered messages');
    await page.locator('.outer-toggle').click();
    await page.locator('.item-toggle').click();
    await page.getByText('cross-page output', {exact: false}).last().waitFor();
    if (mobile) await client.send('Emulation.setTouchEmulationEnabled', {enabled: false});
    await client.detach();
  }
  await page.goto(origin + '/web/share/compact');
  await page.waitForFunction(() => performance.getEntriesByType('resource').some((entry) => entry.name.includes('after=199')));
  await pause();
  assert(pages.length === 3, 'collapsed reader drained without input');
  await page.locator('.outer-toggle').focus();
  await page.keyboard.press('Space');
  await page.locator('.items').waitFor();
  await page.keyboard.press('Space');
  await page.locator('.items').waitFor({state: 'detached'});
  assert(pages.length === 3, 'button activation also paged the transcript');
  await page.keyboard.press('PageDown');
  await page.locator('.reader-action').waitFor();
  assert(pages.join(',') === ',after=99,after=199,after=299', `failed forward seam: ${pages}`);

  await page.setViewportSize({width: 1440, height: 900});
  await page.goto(origin + '/threads/T-work-seam');
  await page.locator('.bar-item').last().click();
  await page.locator('#turn-300:focus').waitFor();
  await page.keyboard.press('PageUp');
  const group = page.locator('.outer-toggle');
  await group.click();
  const oldItem = page.locator('.item-toggle').first();
  await oldItem.click();
  const reading = page.getByText('Keep this item open', {exact: true});
  await reading.waitFor();
  await page.evaluate(() => window.scrollTo({top: 0, behavior: 'instant'}));
  await pause();
  const top = await reading.evaluate((node) => node.getBoundingClientRect().top);
  assert(top > 0 && top < 900, 'expected a visible item below the viewport edge');
  await page.mouse.move(600, 460);
  await page.mouse.wheel(0, -1);
  await page.waitForFunction(() => document.querySelectorAll('.item').length > 100);
  assert(await reading.count() === 1, 'lost the open tool item when merging work across pages');
  assert(Math.abs(top - await reading.evaluate((node) => node.getBoundingClientRect().top)) <= 3, 'open work item moved during prepend');
}
