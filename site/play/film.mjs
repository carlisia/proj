#!/usr/bin/env node
// film.mjs : builds the board of this checkout, and films the one on the page for the README, as
// site/images/board.gif. It needs Node 22, ffmpeg, and Google Chrome or another one that CHROME names.
import { execFileSync, spawn } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';

const repo = process.env.REPO ?? path.resolve(import.meta.dirname, '../..'), site = path.join(repo, 'site');
const out = process.env.OUT ?? path.join(site, 'images/board.gif');
const wait = (ms) => new Promise((done) => setTimeout(done, ms));

// The story: the key that is pressed, what the line beside the keys says, and for how many seconds it stays.
const story = [
  ['', 'Postgres as a queue needs an answer.', 2.6],
  ['Enter', 'enter goes to its session.', 3.4],
  ['Escape', 'Back on the board.', 1.4],
  ['l', 'Each column is a status.', 1.8],
  ['p', 'p switches to the sessions.', 2.4],
  ['n', 'n goes to the next session that needs you.', 1.8],
  ['n', 'n goes to the next session that needs you.', 2.4],
];

execFileSync('sh', ['site/play/build.sh'], { cwd: repo, stdio: ['ignore', 'ignore', 'inherit'] });
const types = { html: 'text/html', css: 'text/css', js: 'text/javascript', woff2: 'font/woff2', png: 'image/png' };
const server = http.createServer((req, res) => {
  const name = new URL(req.url, 'http://x').pathname, file = path.join(site, name === '/' ? 'index.html' : name);
  if (!fs.existsSync(file) || fs.statSync(file).isDirectory()) return res.writeHead(404).end();
  res.setHeader('content-type', types[path.extname(file).slice(1)] ?? 'application/octet-stream').end(fs.readFileSync(file));
}).listen(0, '127.0.0.1');
await new Promise((done) => server.on('listening', done));

const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'film-'));
let chrome;
try {
  chrome = spawn(process.env.CHROME ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome', ['--headless=new', '--remote-debugging-port=0', `--user-data-dir=${tmp}/chrome`, '--no-first-run', '--hide-scrollbars', '--use-mock-keychain', 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] });
  const address = await new Promise((done, failed) => {
    let said = '';
    chrome.on('error', failed).on('exit', () => failed(new Error(`Chrome ended: ${said}`)));
    chrome.stderr.on('data', (text) => { said += text; const found = said.match(/ws:\/\/\S+/); if (found) done(found[0]); });
  });
  const socket = new WebSocket(address), answers = new Map();
  await new Promise((done) => socket.addEventListener('open', done));
  socket.addEventListener('message', ({ data }) => { const { id, result, error } = JSON.parse(data); answers.get(id)?.(error ? Promise.reject(new Error(error.message)) : result); });
  let count = 0, session;
  const call = (method, params = {}) => new Promise((done) => { answers.set(++count, done); socket.send(JSON.stringify({ id: count, method, params, sessionId: session })); });
  const { targetId } = await call('Target.createTarget', { url: 'about:blank' });
  session = (await call('Target.attachToTarget', { targetId, flatten: true })).sessionId;
  const run = async (what, ...args) => {
    const { result, exceptionDetails: wrong } = await call('Runtime.evaluate', { expression: `(${what})(${args.map((it) => JSON.stringify(it)).join()})`, awaitPromise: true, returnByValue: true });
    if (wrong) throw new Error(wrong.exception?.description ?? wrong.text);
    return result.value;
  };
  await call('Emulation.setTimezoneOverride', { timezoneId: 'UTC' });
  await call('Page.enable');
  // The same clock as in the pictures of shots.mjs.
  await call('Page.addScriptToEvaluateOnNewDocument', { source: `{
    const Real = Date, ahead = ${Date.UTC(2026, 5, 2, 13, 20)} - Real.now();
    Date = class extends Real { constructor(...at) { super(...(at.length ? at : [Real.now() + ahead])); } static now() { return Real.now() + ahead; } };
    localStorage.setItem('theme', 'dark');
  }` });
  await call('Emulation.setDeviceMetricsOverride', { width: 980, height: 1400, deviceScaleFactor: 2, mobile: false });
  await call('Page.navigate', { url: `http://127.0.0.1:${server.address().port}/` });
  await wait(500);
  const box = await run(async () => {
    const wait = (ms) => new Promise((done) => setTimeout(done, ms));
    for (let i = 0; !document.querySelector('.play .demo button:not([disabled])'); i++) { if (i > 200) throw new Error('the board did not load'); await wait(50); }
    const style = document.createElement('style');
    style.textContent = '.hero .demo { display: none !important; } * { animation: none !important; transition: none !important; } :focus { outline: none !important; }';
    document.head.append(style);
    const pause = document.querySelector('.hero .demo .run');
    if (pause.textContent === 'Pause') pause.click();
    document.querySelector('.hero .board').scrollIntoView({ block: 'center' });
    await document.fonts.ready;
    await wait(400);
    const bar = document.querySelector('.hero .play').getBoundingClientRect(), board = document.querySelector('.hero .board').getBoundingClientRect();
    const top = Math.min(bar.top, board.top) + scrollY, end = Math.max(bar.bottom, board.bottom) + scrollY;
    return { x: board.left - 12, y: top - 12, width: board.width + 24, height: end - top + 24 };
  });
  const frames = [];
  const shoot = async (seconds) => {
    const { data } = await call('Page.captureScreenshot', { format: 'png', captureBeyondViewport: true, clip: { ...box, scale: 1 } });
    const file = path.join(tmp, `${String(frames.length).padStart(2, '0')}.png`);
    fs.writeFileSync(file, Buffer.from(data, 'base64'));
    frames.push([file, seconds]);
  };
  // Each key lights up first, and then does what it does.
  const say = (key, says) => run((key, says) => {
    document.querySelector(`.hero .keys [data-key="${key}"]`)?.classList.add('lit');
    document.querySelector('.hero .says').textContent = says;
    return new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(() => done())));
  }, key, says);
  for (const [key, says, seconds] of story) {
    if (key && key !== 'Escape') {
      await say(key, says);
      await shoot(0.7);
    }
    await run(async (key) => {
      if (key) document.querySelector(key === 'Escape' ? '.hero .tabs .home' : `.hero .keys [data-key="${key}"]`).click();
      await new Promise((done) => setTimeout(done, 350));
      document.activeElement?.blur();
      document.querySelectorAll('.lit').forEach((it) => it.classList.remove('lit'));
    }, key);
    await say('', says);
    await shoot(seconds);
  }
  const list = path.join(tmp, 'list.txt');
  fs.writeFileSync(list, [...frames, [frames.at(-1)[0], 0]].map(([file, seconds]) => `file '${file}'\n${seconds ? `duration ${seconds}\n` : ''}`).join(''));
  execFileSync('ffmpeg', ['-loglevel', 'error', '-y', '-f', 'concat', '-safe', '0', '-i', list, '-vf', 'split[a][b];[a]palettegen=max_colors=128:stats_mode=full[p];[b][p]paletteuse=dither=none:diff_mode=rectangle', '-fps_mode', 'passthrough', '-loop', '0', `${tmp}/board.gif`]);
  fs.copyFileSync(`${tmp}/board.gif`, out);
  if (process.env.FRAMES) for (const [file] of frames) fs.copyFileSync(file, path.join(process.env.FRAMES, path.basename(file)));
  console.log(out, `${Math.round(fs.statSync(out).size / 1024)} KB`, `${frames.length} frames`, JSON.stringify(box));
} finally {
  server.close();
  if (chrome?.exitCode === null) await new Promise((done) => { chrome.removeAllListeners('exit').on('exit', done); chrome.kill(); });
  execFileSync('trash', [tmp]);
}
process.exit();
