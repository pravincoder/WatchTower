const vs = require('vscode'),
  fs = require('fs'),
  http = require('http'),
  path = require('path');
exports.run = async () => {
  const rows = [],
    requests = [];
  const record = (title, ok, detail = '') => {
    rows.push([title, ok ? 'PASS' : 'FAIL', String(detail)]);
    fs.writeFileSync(__dirname + '/results/vscode.json', JSON.stringify(rows, null, 2));
  };
  const wait = (ms) => new Promise((r) => setTimeout(r, ms));
  async function until(fn, ms = 4000) {
    for (let i = 0; i < ms; i += 100) {
      if (fn()) return true;
      await wait(100);
    }
    return false;
  }
  const srv = http.createServer((req, res) => {
    let body = '';
    req.on('data', (t) => (body += t));
    req.on('end', () => {
      requests.push(JSON.parse(body));
      res.setHeader('Content-Type', 'application/json');
      res.end(
        JSON.stringify({
          choices: [
            {
              message: {
                content:
                  '[{"line":1,"severity":"WARN","rule_id":"TEST-01","message":"mock comment"}]',
              },
            },
          ],
        }),
      );
    });
  });
  await new Promise((resolve) => srv.listen(0, '127.0.0.1', resolve));
  try {
    const ext = vs.extensions.getExtension('pravincoder.code-watch-tower');
    await ext.activate();
    record(
      'Installed VSIX activates',
      ext.isActive &&
        ext.packageJSON.version === require('./package/extension/package.json').version,
      ext.packageJSON.version,
    );
    const command = (key, ...args) => vs.commands.executeCommand('sentinel.' + key, ...args);
    const cfg = vs.workspace.getConfiguration('sentinel');
    const setting = (k, v) => cfg.update('ai.' + k, v, vs.ConfigurationTarget.Workspace);
    await setting('baseUrl', 'http://127.0.0.1:' + srv.address().port + '/v1');
    const doc = await vs.workspace.openTextDocument(
      path.join(__dirname, 'vscode-project', 'sample.py'),
    );
    const editor = await vs.window.showTextDocument(doc);
    const diags = () => vs.languages.getDiagnostics(doc.uri).filter((d) => d.source === 'sentinel');
    record('Python detection', await until(() => diags().length > 0));
    await wait(800);
    const hover = await vs.commands.executeCommand(
      'vscode.executeHoverProvider',
      doc.uri,
      new vs.Position(0, 3),
    );
    record(
      'Hover explains finding',
      hover.some((h) => h.contents.some((c) => {
        // appendText escapes Markdown characters in the raw hover value.
        const text = (c.value || String(c)).replace(/\\([_()])/g, '$1');
        return ['torch.load() may run code', 'Why it matters', 'How to fix it', 'weights_only=True']
          .every((part) => text.includes(part));
      })),
      hover.flatMap(h => h.contents.map(c => c.value || String(c))).join(' ').slice(0, 650),
    );
    const actions = await vs.commands.executeCommand(
      'vscode.executeCodeActionProvider',
      doc.uri,
      doc.lineAt(0).range,
    );
    record(
      'Quick Fix menu',
      actions.some((a) => a.title.includes('weights_only')),
    );
    await command('openFlagsPanel');
    await wait(500);
    record('Sidebar focus command completes', ext.isActive, 'Command completed without exception');
    await command('showProblems');
    record('Problems command completes', true);
    await vs.window.showTextDocument(doc);
    await command('toggleAnalysis');
    record('Pause clears diagnostics', await until(() => !diags().length));
    await command('toggleAnalysis');
    record('Resume restores diagnostics', await until(() => diags().length > 0));
    await Promise.all([command('restartServer'), command('restartServer')]);
    await wait(1200);
    record('Concurrent restart recovers', await until(() => diags().length === 1));
    async function replace(txt) {
      await editor.edit((b) =>
        b.replace(new vs.Range(doc.positionAt(0), doc.positionAt(doc.getText().length)), txt),
      );
      await doc.save();
      await wait(1300);
    }
    await replace('print(42)\n');
    record('Saving correction removes finding', !diags().length);
    record('Manual mode keeps saves local', !requests.length);
    await command('runAIDeepScan');
    record(
      'Manual AI command reaches mock and displays comment',
      await until(() => diags().some((d) => d.message.includes('mock comment'))),
      requests.length,
    );
    await setting('deepScan', 'onSave');
    await wait(600);
    const before = requests.length;
    await replace('print(43)\n');
    record(
      'On-save scan from real VS Code',
      await until(() => requests.length > before, 3000),
      requests.length,
    );
    await setting('deepScan', 'off');
    await wait(500);
    const start = requests.length;
    await replace('def example(): return 44\n');
    record('Off skips automatic scan', requests.length === start);
    await command('runAIDeepScan');
    await wait(900);
    record(
      'Off blocks manual scan in VS Code',
      requests.length === start,
      requests.length - start + ' requests',
    );
    await setting('deepScan', 'manual');
    for (const key of ['reviewChanges', 'changeImpact']) {
      const r = await command(key);
      record(key, r?.files === 1 && r?.symbols === 1, JSON.stringify(r));
    }
    const modePath = path.join(__dirname, 'vscode-project', 'client.ts');
    fs.writeFileSync(modePath, "fetch('http://localhost:3000/api'); const n = x === NaN;");
    const modeDoc = await vs.workspace.openTextDocument(modePath);
    await vs.window.showTextDocument(modeDoc);
    const has = id => vs.languages.getDiagnostics(modeDoc.uri).some(d => d.code === id);
    const dev = () => has('JS-003') && !has('DEP-001');
    const prod = () => has('JS-003') && has('DEP-001');
    record('Development default', await until(dev));
    await command('environment', 'preview');
    record('Temporary production preview', await until(prod) && vs.workspace.getConfiguration('sentinel').get('environment') === 'development');
    await command('environment', 'preview');
    record('End preview restores development', await until(dev));
    await command('environment', 'production');
    record('Saved production mode', await until(prod) && vs.workspace.getConfiguration('sentinel').inspect('environment').workspaceValue === 'production');
    for (const suffix of ['js', 'tsx']) {
      const file = path.join(__dirname, 'vscode-project', 'check.' + suffix);
      fs.writeFileSync(file, 'debugger;');
      const script = await vs.workspace.openTextDocument(file);
      const view = await vs.window.showTextDocument(script);
      const flagged = () => vs.languages.getDiagnostics(script.uri).some(d => d.code === 'JS-001');
      const detected = await until(flagged);
      await view.edit(edit => edit.replace(script.lineAt(0).range, 'const ok = true;'));
      record(suffix + ' live diagnostics', detected && await until(() => !flagged()));
    }
    const project = path.join(__dirname, 'vscode-project');
    const envFile = path.join(project, '.env');
    const ignore = path.join(project, '.gitignore');
    fs.appendFileSync(ignore, '!.env\n');
    fs.writeFileSync(envFile, 'TOKEN=dummy\n');
    const envDoc = await vs.workspace.openTextDocument(envFile);
    await vs.window.showTextDocument(envDoc);
    const envFlags = () => vs.languages.getDiagnostics(envDoc.uri).filter(d => d.code === 'SEC-001');
    const warned = await until(() => envFlags().some(d => d.severity === vs.DiagnosticSeverity.Warning));
    fs.appendFileSync(ignore, '.env\n');
    record('Ignoring an open environment file clears the warning', warned && await until(() => envFlags().length === 0));
  } finally {
    srv.close();
    fs.writeFileSync(__dirname + '/results/vscode-complete.txt', rows.length + ' executed');
  }
};
