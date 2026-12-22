// A small driver for headless Chrome over its DevTools protocol, without dependencies.
import { spawn } from 'node:child_process';
import { mkdtempSync, rmSync, existsSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join } from 'node:path';

const BIN = process.env.CHROME_BIN || ['/usr/bin/google-chrome-stable', '/usr/bin/google-chrome', '/usr/bin/chromium'].find(existsSync);

export async function openChrome() {
  if (!BIN) throw new Error('Chrome is not installed; set CHROME_BIN');
  const dir = mkdtempSync(join(tmpdir(), 'lumen-e2e-chrome-'));
  const proc = spawn(BIN, ['--headless=new', '--no-sandbox', '--disable-gpu', '--mute-audio', '--window-size=1280,800',
    '--autoplay-policy=no-user-gesture-required', '--remote-debugging-port=0', `--user-data-dir=${dir}`, 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] });
  const browserUrl = await new Promise((resolve, reject) => {
    const timer = setTimeout(() => reject(new Error('Chrome did not start')), 20_000);
    let text = '';
    proc.stderr.on('data', (d) => {
      text += d;
      const m = /ws:\/\/([^/]+)\//.exec(text);
      if (m) (clearTimeout(timer), resolve(`http://${m[1]}`));
    });
  });
  const targets = await (await fetch(`${browserUrl}/json/list`)).json();
  const ws = new WebSocket(targets.find((t) => t.type === 'page').webSocketDebuggerUrl);
  await new Promise((resolve, reject) => ((ws.onopen = resolve), (ws.onerror = reject)));
  let seq = 0;
  const waiting = new Map();
  const errors = [];
  ws.onmessage = ({ data }) => {
    const m = JSON.parse(data);
    if (m.id) {
      const w = waiting.get(m.id);
      waiting.delete(m.id);
      m.error ? w.reject(new Error(m.error.message)) : w.resolve(m.result);
    } else if (m.method === 'Runtime.exceptionThrown') {
      errors.push(m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text);
    }
  };
  const call = (method, params = {}) => new Promise((resolve, reject) => {
    waiting.set(++seq, { resolve, reject });
    ws.send(JSON.stringify({ id: seq, method, params }));
  });
  await call('Runtime.enable');
  await call('Page.enable');
  // Lets a test move the page's clock forward instead of waiting for minutes.
  await call('Page.addScriptToEvaluateOnNewDocument', { source: 'window.__skew=0;{const now=Date.now;Date.now=()=>now()+window.__skew}' });

  const evaluate = async (expression) => {
    const r = await call('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true, userGesture: true });
    if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text);
    return r.result.value;
  };
  const until = async (what, expression, ms = 15_000) => {
    const end = Date.now() + ms;
    for (;;) {
      const v = await evaluate(expression).catch(() => null); // the page may be loading
      if (v) return v;
      if (Date.now() > end) throw new Error(`waited ${ms} ms for ${what}; the page says: ${(await evaluate('document.body.innerText')).slice(0, 400)}`);
      await new Promise((r) => setTimeout(r, 100));
    }
  };
  // A design system button is a ui-button; the native button that takes the click is in its shadow root.
  const button = (name) => `[...document.querySelectorAll('button,ui-button')].find(b=>(b.getAttribute('aria-label')||b.textContent).trim()===${JSON.stringify(name)}&&!b.disabled)`;
  return {
    errors, evaluate, until,
    goto: (url) => call('Page.navigate', { url }),
    has: (name) => evaluate(`Boolean(${button(name)})`),
    click: async (name) => {
      await until(`the button "${name}"`, `Boolean(${button(name)})`);
      await evaluate(`{const b=${button(name)};(b.shadowRoot?.querySelector('button')??b).click()}`);
    },
    close: async () => {
      const gone = new Promise((resolve) => proc.once('exit', resolve));
      call('Browser.close').catch(() => {});
      await gone;
      ws.close();
      await new Promise((r) => setTimeout(r, 300)); // its helpers write their last files
      rmSync(dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 });
    },
  };
}
