#!/usr/bin/env node
// shots.mjs : builds the board of this checkout with build.sh, and takes the pictures of it that
// the page has, site/images/{projects,sessions,card-*,limits}.png, or those whose names start with a word:
//
//   site/play/shots.mjs [WORD...]
//
// It draws them with the page's own script and styles, so they look like the playable board. The
// highlights over the card pictures, .shut in styles.css, go by where the project is in them. It
// needs Node 22, Google Chrome, or another one that CHROME names, and the network for the fonts.
import { execFileSync, spawn } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';

const repo = path.resolve(import.meta.dirname, '../..');
const project = 'Postgres as a queue'; // the one that the card pictures have selected
const wait = (ms) => new Promise((done) => setTimeout(done, ms));

// Each picture: its name, the scene, the view, its size in pixels of the page, and that of the board.
// One with a clip is that part of the board alone.
const shots = ['', '-light'].flatMap((light) => [
  ...['projects', 'sessions'].flatMap((view) => [
    { name: `${view}${light}`, scene: 'open', view, width: 1302, height: 786.5, cols: 150, rows: 40, light },
    { name: `${view}-narrow${light}`, scene: 'open', view, width: 414, height: 628, cols: 42, rows: 30, light },
  ]),
  ...['open', 'closed', 'none'].flatMap((scene) => [
    { name: `card-${scene}${light}`, scene, view: 'projects', width: 716, height: 538.5, cols: 82, rows: 27, light },
    { name: `card-${scene}-narrow${light}`, scene, view: 'projects', width: 414, height: 507.5, cols: 42, rows: 24, light },
  ]),
  ...Object.entries({ limits: { x: 678, width: 624, height: 316 }, 'limits-narrow': { x: 842, width: 430, height: 84 } }).map(([name, clip]) => (
    { name: `${name}${light}`, scene: 'limits', view: 'projects', width: 1302, height: 786.5, cols: 150, rows: 40, light, clip }
  )),
]).filter(({ name }) => process.argv.length < 3 || process.argv.slice(2).some((word) => name.startsWith(word)));
if (!shots.length) throw new Error('no picture has such a name');
const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'shots-'));

// siteOf builds the board for a scene and returns the folder of its page. The project has its session
// open in the made-up world; for the other scenes a copy of the checkout has it closed, or without one,
// or has a week that runs out before its reset.
function siteOf(scene) {
  let root = repo;
  if (scene !== 'open') {
    root = path.join(tmp, scene);
    const files = execFileSync('git', ['ls-files', '-z', '--cached', '--others', '--exclude-standard'], { cwd: repo, encoding: 'utf8' });
    for (const file of files.split('\0').filter((name) => name && fs.existsSync(path.join(repo, name)))) {
      fs.cpSync(path.join(repo, file), path.join(root, file));
    }
    if (scene === 'limits') {
      const world = path.join(root, 'site/play/world.go'), text = fs.readFileSync(world, 'utf8');
      const week = '"seven_day": map[string]any{"utilization": 41,';
      if (!text.includes(week)) throw new Error('world.go does not have the week as expected');
      fs.writeFileSync(world, text.replace(week, week.replace('41', '70')));
      return built(root);
    }
    const world = path.join(root, 'site/play/projects.go'), text = fs.readFileSync(world, 'utf8');
    const from = text.indexOf(`"${project}"`), to = text.indexOf('you:', from);
    // Two days ago puts it at the end of its column, where the highlight is.
    let talk = text.slice(from, to).replace(/label: "[^"]*"/, 'label: ""').replace(/ago: [^,]*,/, 'ago: 48 * hour,');
    if (scene === 'none') talk = talk.replace(/dir: "[^"]*"/, 'dir: ""');
    if (from < 0 || to < 0 || !talk.includes('label: ""') || !talk.includes('48 * hour')) throw new Error(`projects.go does not have ${project} as expected`);
    fs.writeFileSync(world, text.slice(0, from) + talk + text.slice(to));
  }
  return built(root);
}
function built(root) {
  execFileSync('sh', ['site/play/build.sh'], { cwd: root, stdio: ['ignore', 'ignore', 'inherit'] });
  return path.join(root, 'site');
}

const types = { css: 'text/css', js: 'text/javascript', woff2: 'font/woff2' };
const serve = async (site) => {
  const fonts = fs.readFileSync(path.join(site, 'index.html'), 'utf8').match(/<link rel="stylesheet" href="https:[^>]*>/)[0];
  const server = http.createServer((req, res) => {
    const file = path.join(site, new URL(req.url, 'http://x').pathname);
    if (req.url === '/') return res.setHeader('content-type', 'text/html').end(`<!doctype html>${fonts}<link rel="stylesheet" href="styles.css"><body style="margin:0">`);
    if (!fs.existsSync(file)) return res.writeHead(404).end();
    res.setHeader('content-type', types[path.extname(file).slice(1)] ?? 'application/octet-stream').end(fs.readFileSync(file));
  }).listen(0, '127.0.0.1');
  await new Promise((done) => server.on('listening', done));
  return `http://127.0.0.1:${server.address().port}/`;
};

// draw runs in the page: it starts a board, selects the project, and leaves the screen as it then is.
async function draw({ view, width, cols, rows, light }, pick) {
  const wait = (ms) => new Promise((done) => setTimeout(done, ms));
  window.boardjs ??= (async () => {
    const at = location.origin, text = (await (await fetch('board.js')).text()).replace("'./session.js'", `'${at}/session.js'`).replace("'./board/wasm_exec.js'", `'${at}/board/wasm_exec.js'`);
    return import(URL.createObjectURL(new Blob([`${text}\nexport { program, painted };`], { type: 'text/javascript' })));
  })();
  const { program, painted } = await window.boardjs;
  await program();
  document.documentElement.setAttribute('saved-theme', light ? 'light' : 'dark');
  document.body.innerHTML = `<figure class="board" data-board="${view}" style="width:${width}px;--cols:${cols}"><div class="stage"><div class="screen"><div></div></div></div></figure>`;
  const ground = getComputedStyle(document.body).getPropertyValue('--color-paper').trim();
  document.body.style.background = ground;
  let last, selected;
  const play = playBoard({ view, cols, rows, ground, draw(screen, name) { last = screen; selected = name; }, open() {}, asks() {}, wheeled() {}, copy() {}, quit() {} });
  for (let i = 0; !last && i < 200; i++) await wait(50);
  await wait(250);
  play.hold(true);
  const press = async (key) => { play.key(key, false); await wait(90); };
  for (let i = 0; view === 'projects' && !selected.includes(pick) && i < 20; i++) await press('j');
  if (view === 'projects' && !selected.includes(pick)) throw new Error(`${pick} is not in the column that is up`);
  play.stop();
  document.querySelector('.screen > div').append(...last.split('\n').map(painted));
  await Promise.all([400, 600, 700].map((weight) => document.fonts.load(`${weight} 14px "IBM Plex Mono"`)));
  await document.fonts.ready;
  if (![...document.fonts].some((font) => font.family.includes('IBM Plex Mono') && font.status === 'loaded')) throw new Error('IBM Plex Mono did not load');
  await new Promise((done) => requestAnimationFrame(() => requestAnimationFrame(done)));
  return document.querySelector('.screen').getBoundingClientRect().height;
}

let chrome;
try {
  chrome = spawn(process.env.CHROME ?? '/Applications/Google Chrome.app/Contents/MacOS/Google Chrome', ['--headless=new', '--remote-debugging-port=0', `--user-data-dir=${tmp}/chrome`, '--no-first-run', '--hide-scrollbars', 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] });
  const address = await new Promise((done, failed) => {
    let said = '';
    chrome.on('error', failed).on('exit', () => failed(new Error(`Chrome ended: ${said}`)));
    chrome.stderr.on('data', (text) => { said += text; const found = said.match(/ws:\/\/\S+/); if (found) done(found[0]); });
  });
  const socket = new WebSocket(address), answers = new Map();
  await new Promise((done) => socket.addEventListener('open', done));
  socket.addEventListener('message', ({ data }) => { const { id, result, error } = JSON.parse(data); answers.get(id)?.(error ? Promise.reject(new Error(error.message)) : result); });
  let count = 0;
  const call = (method, params = {}, sessionId) => new Promise((done) => { answers.set(++count, done); socket.send(JSON.stringify({ id: count, method, params, sessionId })); });

  for (const scene of new Set(shots.map((shot) => shot.scene))) {
    const url = await serve(siteOf(scene));
    const { targetId } = await call('Target.createTarget', { url: 'about:blank' });
    const { sessionId } = await call('Target.attachToTarget', { targetId, flatten: true });
    const page = (method, params) => call(method, params, sessionId);
    // The clock of the pictures is at 1:20 PM on a Tuesday, whenever they are taken: the page says
    // in words what hours and days the limits have.
    await page('Emulation.setTimezoneOverride', { timezoneId: 'UTC' });
    await page('Page.enable');
    await page('Page.addScriptToEvaluateOnNewDocument', { source: `{
      const Real = Date, ahead = ${Date.UTC(2026, 5, 2, 13, 20)} - Real.now();
      Date = class extends Real {
        constructor(...at) { super(...(at.length ? at : [Real.now() + ahead])); }
        static now() { return Real.now() + ahead; }
      };
    }` });
    await page('Emulation.setDeviceMetricsOverride', { width: 1440, height: 1000, deviceScaleFactor: 2, mobile: false });
    await page('Page.navigate', { url });
    for (let i = 0; i < 100; i++) {
      const { result } = await page('Runtime.evaluate', { expression: `location.href === '${url}' && document.readyState === 'complete'` });
      if (result.value) break;
      await wait(100);
    }
    for (const shot of shots.filter((it) => it.scene === scene)) {
      const { result, exceptionDetails: wrong } = await page('Runtime.evaluate', { expression: `(${draw})(${JSON.stringify(shot)}, ${JSON.stringify(project)})`, awaitPromise: true, returnByValue: true });
      if (wrong) throw new Error(`${shot.name}: ${wrong.exception?.description ?? wrong.text}`);
      // The page gives each picture this size, so a board of another height needs new ones there.
      if (Math.abs(result.value - shot.height) > 1) throw new Error(`${shot.name} is ${result.value} high, and the page has ${shot.height}`);
      const clip = { x: 0, y: 0, width: shot.width, height: shot.height, ...shot.clip };
      const { data } = await page('Page.captureScreenshot', { format: 'png', clip: { ...clip, scale: 1 } });
      const png = Buffer.from(data, 'base64'), size = [png.readUInt32BE(16), png.readUInt32BE(20)];
      if (size[0] !== clip.width * 2 || size[1] !== clip.height * 2) throw new Error(`${shot.name} came out as ${size.join(' by ')}`);
      fs.writeFileSync(path.join(repo, 'site/images', `${shot.name}.png`), png);
      console.log(`site/images/${shot.name}.png`);
    }
  }
} finally {
  if (chrome?.exitCode === null) await new Promise((done) => { chrome.removeAllListeners('exit').on('exit', done); chrome.kill(); });
  try { execFileSync('trash', [tmp]); } catch { console.error(`left behind: ${tmp}`); }
}
process.exit();
