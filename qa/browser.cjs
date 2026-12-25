const { chromium } = require('playwright');
const fs = require('fs');
(async () => {
  const b = await chromium.launch({
    channel: process.env.WATCHTOWER_BROWSER || undefined,
    headless: true,
  });
  const rows = [],
    errors = [];
  const check = (label, ok, detail = '') => {
    rows.push([label, ok ? 'PASS' : 'FAIL', detail]);
    fs.writeFileSync('results/browser.json', JSON.stringify(rows, null, 2));
  };
  try {
    async function page(name, width) {
      const p = await b.newPage({ viewport: { width, height: 740 } });
      p.setDefaultTimeout(3200);
      p.on('pageerror', (e) => errors.push(e.message));
      await p.setContent(
        '<style>body{margin:0;background:#191e27;--vscode-editor-background:#191e27;--vscode-sideBar-background:#191e27;--vscode-foreground:#e5edf6;--vscode-font-family:Arial;--vscode-editor-font-family:monospace;--vscode-font-size:13px;--vscode-descriptionForeground:#acb9ca;--vscode-editorWarning-foreground:#ffca88;--vscode-textLink-foreground:#7ebeff;--vscode-button-background:#246ac1;--vscode-button-foreground:white;--vscode-errorForeground:#ff8185}</style>' +
          (name === 'flags' ? '<div id="app"></div>' : '<main></main>'),
      );
      await p.evaluate(
        () =>
          (window.acquireVsCodeApi = () => ({
            getState: () => null,
            setState: (x) => (window.saved = x),
            postMessage: (x) => (window.last = x),
          })),
      );
      for (const [type, ext] of [
        ['addStyleTag', 'css'],
        ['addScriptTag', 'js'],
      ])
        await p[type]({ path: 'package/extension/resources/' + name + '.' + ext });
      return p;
    }
    const p = await page('flags', 310);
    const data = {
      revision: 1,
      enabled: true,
      running: true,
      mode: 'manual',
      provider: 'auto',
      python: true,
      file: 'train.py',
      rows: Array.from({ length: 83 }, (_, i) => ({
        tier: i === 82 ? 'gray' : i % 2 ? 'yellow' : 'red',
        isActive: i < 2 || i === 82,
        fileName: i < 2 ? 'train.py' : 'utils.py',
        line: i,
        code: 'QA-' + i,
        message: i ? 'Example ' + i : '<b id="invalid">text</b>',
        explanation: 'Example explanation',
        fix: 'Use the safer option.',
      })),
    };
    const send = async (p, data) =>
      p.evaluate((data) => window.dispatchEvent(new MessageEvent('message', { data })), data);
    const count = () => p.locator('article').count();
    await send(p, data);
    check('Severity total excludes ignored', (await p.textContent('#total')) === '82');
    check('Page bounded to 40', (await count()) === 40);
    await p.click('#more');
    check('Show more', (await count()) === 80);
    check('Markup rendered as plain text', (await p.locator('#invalid').count()) === 0);
    await p.click('#scope');
    check('Current file filter', (await count()) === 2);
    await p.click('#yellow');
    check('Severity filter', (await count()) === 1);
    await p.click('.head');
    for (const [text, type] of [
      ['Go to line', 'jump'],
      ['Quick fix', 'fix'],
      ['Ignore', 'ignore'],
    ]) {
      await p.getByText(text, { exact: true }).click();
      check(
        'Filtered ' + type + ' routes to correct row',
        await p.evaluate((type) => last.type === type && last.index === 1, type),
      );
    }
    await p.fill('#query', 'QA-1');
    await send(p, { ...data, revision: 2 });
    check(
      'Keep query and expansion on refresh',
      (await p.inputValue('#query')) === 'QA-1' &&
        (await p.locator('.head[aria-expanded=true]').count()) === 1 &&
        (await p.getByText('Why it matters').count()) === 1 &&
        (await p.getByText('How to fix it').count()) === 1 &&
        (await p.getByText('Use the safer option.').count()) === 1,
    );
    await p.fill('#query', 'no match');
    await p.getByText('Clear filters').click();
    check('Clear text and severity', (await count()) === 2);
    await p.click('#gray');
    check('Ignored list', (await count()) === 1);
    await p.click('#all');
    await p.keyboard.press('/');
    check('Search shortcut', await p.evaluate(() => document.activeElement.id === 'query'));
    for (const id of ['setup', 'toggle', 'scan', 'impact', 'review']) {
      await p.click('#' + id);
      check(id + ' message', await p.evaluate((id) => last.type === id, id));
    }
    await send(p, { ...data, scan: { status: 'scanning' } });
    check('Running scan disables submit', await p.isDisabled('#scan'));
    await send(p, { ...data, scan: { status: 'error', message: 'Test failed' } });
    check('Provider error visible', (await p.textContent('#notice')) === 'Test failed');
    await send(p, { ...data, enabled: false, rows: [] });
    check('Paused analysis disables scan', await p.isDisabled('#scan'));
    await send(p, { ...data, python: false });
    check('Non Python document disables scan', await p.isDisabled('#scan'));
    await send(p, { ...data, mode: 'off' });
    check('Off disables sidebar scan', await p.isDisabled('#scan'));
    await send(p, { ...data, running: false, rows: data.rows });
    check(
      'Offline engine can be restarted with cached findings',
      (await p.getByText('Restart engine').count()) === 1,
    );
    await send(p, data);
    await p.setViewportSize({ width: 220, height: 680 });
    check(
      'Narrow sidebar fits',
      await p.evaluate(() => document.documentElement.scrollWidth <= 220),
    );
    await p.screenshot({ path: 'results/sidebar.png' });
    await send(p, {...data, environment:'development', deploymentHint:true});
    await p.click('#preview');
    check('Preview action', await p.evaluate(() => last.type === 'preview'));
    await send(p, {...data, environment:'production',preview:true});
    check('Production selector', await p.getAttribute('#production','aria-pressed') === 'true' && await p.textContent('#preview') === 'End preview');
    const r = await page('review', 770);
    const report = JSON.parse(fs.readFileSync('results/git-snapshot.txt'));
    const state = { revision: 1, tab: 'changes', report, root: 'Online Store' };
    await send(r, state);
    check('One card per change', (await r.locator('article').count()) === report.Changes.length);
    const card = r.locator('article').filter({ hasText: 'pricing.py' }).first();
    await card.locator('summary').click();
    check('Patch preview', await card.locator('pre').isVisible());
    await card.locator('.primary').click();
    check(
      'AI targets selected patch',
      (await r.evaluate(() => last.index)) ===
        report.Changes.findIndex((c) => c.File === 'pricing.py'),
    );
    await send(r, { ...state, stale: true });
    check('Stale review blocks AI', await card.locator('.primary').isDisabled());
    await r.click('#impact');
    check(
      'Breaking changes sorted first',
      (await r.locator('article').first().textContent()).includes('price'),
    );
    await r.getByText('cart.py · 2', { exact: true }).click();
    check('Caller navigation', await r.evaluate(() => last.file === 'cart.py' && last.line === 2));
    await r.setViewportSize({ width: 350, height: 620 });
    check(
      'Narrow impact panel fits',
      await r.evaluate(() => document.documentElement.scrollWidth <= 350),
    );
    await r.setViewportSize({ width: 780, height: 740 });
    await r.evaluate(() => window.scrollTo(0, 0));
    await r.screenshot({ path: 'results/impact.png' });
    check('No page exceptions', errors.length === 0, errors.join('; '));
    console.log(
      rows.length,
      rows.filter((x) => x[1] === 'FAIL'),
    );
  } finally {
    await b.close();
  }
})();
