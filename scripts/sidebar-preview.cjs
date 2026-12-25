const { chromium } = require('../qa/node_modules/playwright');
const fs = require('fs');
(async () => {
  const b = await chromium.launch({
    channel: process.env.WATCHTOWER_BROWSER || undefined,
    headless: true,
  });
  const errors = [];
  const path = require('path');
  const folder = fs.mkdtempSync(path.join(require('os').tmpdir(), 'watchtower-preview-'));
  const file = path.join(folder, 'client.ts');
  try {
    fs.writeFileSync(file, "const apiUrl = 'http://localhost:3000/api';\ntry { save(); } catch (err) {}\n");
    async function page(name, width) {
      const p = await b.newPage({ viewport: { width, height: 560 },deviceScaleFactor: 2 });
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
        await p[type]({ path: 'extension/resources/' + name + '.' + ext });
      return p;
    }

    for (const environment of ['development','production']) {
      const p = await page('flags',360);
      const output = require('child_process').execFileSync('go',['run','./cmd/sentinel','scan','--path',folder,'--environment',environment],{cwd:'engine',encoding:'utf8'});
      const rows = JSON.parse(output).map(d=>{
        const [message,explanation,fix]=d.message.split('\n');
        return {fileName:d.file_path.split('/').pop(),uri:d.file_path,line:d.range.start.line,column:d.range.start.column,
          tier:d.severity==='WARN'?'yellow':'red',code:d.rule_id,message,explanation,fix,isActive:true};
      });
      const data={rows,environment,running:true,enabled:true,mode:'manual',provider:'auto',python:false,file:'client.ts'};
      await p.evaluate(data=>window.dispatchEvent(new MessageEvent('message',{data})),data);
      if (environment==='production') await p.getByText('This API address points to localhost').click();
      await p.screenshot({fullPage:true, path:'extension/resources/'+environment+'.png'});
    }
      if (errors.length) throw new Error(errors.join(' '));
  } finally {
    fs.unlinkSync(file);
    fs.rmdirSync(folder);
    await b.close();
  }
})();
