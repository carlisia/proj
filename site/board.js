// The boards on the page are the real program: internal/board, built for the browser by
// play/build.sh, on made-up projects and sessions that it reads from the files below. The picture
// in the HTML stays when it cannot be loaded.
import { drawSession } from './session.js';

const calm = matchMedia('(prefers-reduced-motion: reduce)');
const narrow = matchMedia('(max-width: 40rem)');
const medium = matchMedia('(max-width: 62.5rem)'); // where the letters of the full board would be too small to read
const touch = matchMedia('(pointer: coarse)');
// On a phone, or where data is to be saved, the program loads when it is asked for.
const sparing = () => (touch.matches && narrow.matches) || navigator.connection?.saveData;
const lost = 'The board did not load. The picture shows what it looks like.';

// The buttons beside a board: the key, its text, its label, and what it does in each view. One
// that does nothing in the view that is up is not shown, but for left and right, which are then
// gray: n takes the place of f, and so no key moves when the view changes.
const buttons = [
  ['h', '\u2190', 'left', { projects: 'Each column is a status.' }],
  ['j', '\u2193', 'down', { projects: 'Down selects the project below.', sessions: 'Down selects the session below.' }],
  ['k', '\u2191', 'up', { projects: 'Up selects the project above.', sessions: 'Up selects the session above.' }],
  ['l', '\u2192', 'right', { projects: 'Each column is a status.' }],
  ['Enter', 'enter', 'enter, open the session', { projects: '', sessions: '' }],
  ['n', 'n', 'n, next session that needs you', { sessions: 'n goes to the next session that needs you.' }],
  ['f', 'f', 'f, next category', { projects: 'f goes to the next category of projects.' }],
  ['Tab', 'tab', 'tab, next filter or group', { projects: 'tab shows only what needs you, is at work, unread or idle.', sessions: 'tab goes to the next group.' }],
  ['p', 'p', 'p, the other view', { projects: 'p goes to your open sessions, and back.', sessions: 'p goes to your projects, and back.' }],
  ['u', 'u', 'u, limits of the next provider', { projects: 'u shows the limits of the next provider.', sessions: 'u shows the limits of the next provider.' }],
  ['d', 'd', 'd, close the session', { projects: 'd closes the selected session, once you say yes.', sessions: 'd closes the selected session, once you say yes.' }],
];

// What each board shows once by itself, and its label.
const boards = {
  projects: {
    label: 'The board, with projects and sessions that are all made up. It starts on the projects. The arrow keys and the other keys of the board work here.',
    event: 'A session just asked for you, so its card moved up.',
    tour: ['j', 'l', 'f', 'f', 'f', 'f', 'event'], // f goes all the way round, back to the full category
  },
  sessions: {
    label: 'The board, with sessions and projects that are all made up. It starts on the sessions. The arrow keys and the other keys of the board work here.',
    event: 'A session just asked for you, so it moved up. Press n for the next one that needs you.',
    tour: ['event', 'n', 'j'],
  },
};

const make = (tag, props = {}, ...children) => {
  const el = Object.assign(document.createElement(tag), props);
  el.append(...children);
  return el;
};

// The file system in memory that the program finds, as Node's fs, which is how Go asks for one.
function memory() {
  const files = new Map(), open = new Map();
  let count = 3;
  const error = (code) => Object.assign(new Error(code), { code });
  const node = (dir) => ({ dir, data: new Uint8Array(0), ino: count++, at: Date.now() });
  const get = (path) => { const it = files.get(path); if (!it) throw error('ENOENT'); return it; };
  const above = (path) => { if (!get(path.replace(/\/[^/]*$/, '') || '/').dir) throw error('ENOTDIR'); };
  const under = (path) => [...files.keys()].filter((name) => name.startsWith(`${path}/`));
  const cut = (it, size) => { const data = new Uint8Array(size); data.set(it.data.subarray(0, size)); it.data = data; it.at = Date.now(); };
  const stat = (it) => ({
    dev: 1, ino: it.ino, mode: it.dir ? 0o040755 : 0o100644, nlink: 1, uid: 0, gid: 0, rdev: 0, size: it.data.length,
    blksize: 4096, blocks: 1, atimeMs: it.at, mtimeMs: it.at, ctimeMs: it.at, isDirectory: () => it.dir,
  });
  files.set('/', node(true));
  const calls = {
    open(path, flags) {
      let it = files.get(path);
      if (it && flags & 64 && flags & 128) throw error('EEXIST');
      if (!it) {
        if (!(flags & 64)) throw error('ENOENT');
        above(path);
        files.set(path, it = node(false));
      }
      if (flags & 512) cut(it, 0);
      open.set(++count, { it, at: 0, append: flags & 1024 });
      return count;
    },
    close(fd) { open.delete(fd); },
    read(fd, into, offset, length, position) {
      const f = open.get(fd), from = position ?? f.at, part = f.it.data.subarray(from, from + length);
      into.set(part, offset);
      if (position === null) f.at += part.length;
      return part.length;
    },
    write(fd, from, offset, length, position) {
      if (fd < 3) return fs.writeSync(fd, from);
      const f = open.get(fd), at = f.append ? f.it.data.length : position ?? f.at;
      cut(f.it, Math.max(f.it.data.length, at + length));
      f.it.data.set(from.subarray(offset, offset + length), at);
      if (position === null) f.at = at + length;
      return length;
    },
    mkdir(path) { if (files.has(path)) throw error('EEXIST'); above(path); files.set(path, node(true)); },
    readdir(path) { get(path); const top = path === '/' ? '' : path; return under(top).map((name) => name.slice(top.length + 1)).filter((name) => name && !name.includes('/')); },
    rename(from, to) {
      const it = get(from);
      above(to);
      for (const name of under(from)) { files.set(to + name.slice(from.length), files.get(name)); files.delete(name); }
      files.delete(from);
      files.set(to, it);
    },
    link(from, to) { if (files.has(to)) throw error('EEXIST'); above(to); files.set(to, get(from)); },
    unlink(path) { if (get(path).dir) throw error('EISDIR'); files.delete(path); },
    rmdir(path) { if (!get(path).dir) throw error('ENOTDIR'); if (under(path).length) throw error('ENOTEMPTY'); files.delete(path); },
    stat: (path) => stat(get(path)),
    lstat: (path) => stat(get(path)),
    fstat: (fd) => stat(open.get(fd).it),
    truncate: (path, size) => cut(get(path), size),
    ftruncate: (fd, size) => cut(open.get(fd).it, size),
    utimes(path, _, at) { get(path).at = at * 1000; },
    readlink() { throw error('EINVAL'); },
    chmod() {}, fchmod() {}, chown() {}, fchown() {}, lchown() {}, fsync() {},
  };
  const fs = {
    constants: { O_WRONLY: 1, O_RDWR: 2, O_CREAT: 64, O_EXCL: 128, O_TRUNC: 512, O_APPEND: 1024, O_DIRECTORY: 65536 },
    writeSync(_, text) { console.log(new TextDecoder().decode(text)); return text.length; },
  };
  for (const [name, call] of Object.entries(calls)) {
    fs[name] = (...args) => {
      const done = args.pop();
      let result, failed = null;
      try { result = call(...args); } catch (err) { failed = err.code ? err : error('EBADF'); }
      queueMicrotask(() => done(failed, result));
    };
  }
  return fs;
}

// stopped comes when the program ends, which only a panic does: no board on the page works after that.
let started, over;
const stopped = new Promise((done) => { over = done; });
const told = new Set(); // each is called with how much of the program has come, in percent
// loading has a button say how far the program is.
const loading = (button) => {
  button.textContent = 'Loading...';
  told.add((part) => { button.textContent = `Loading... ${part}%`; });
};
const program = () => started ??= (async () => {
  globalThis.fs = memory();
  // After 15 seconds without a byte, counted from the last one that came, the program is not loaded.
  const wait = new AbortController();
  let late;
  const came = () => { clearTimeout(late); late = setTimeout(() => wait.abort(new Error('board.wasm.gz: no byte for 15 seconds')), 15000); };
  came();
  await Promise.race([import('./board/wasm_exec.js'), new Promise((_, fail) => { wait.signal.onabort = () => fail(wait.signal.reason); })]);
  // The program has to match this script. A host that packs it with brotli on the way sends the least.
  const ask = (name) => fetch(`board/${name}`, { cache: 'no-cache', signal: wait.signal });
  let got = await ask('board.wasm').catch(() => null);
  const packed = got?.ok && got.headers.get('content-encoding') === 'br';
  if (!packed) {
    wait.signal.throwIfAborted();
    got?.body?.cancel();
    got = await ask('board.wasm.gz');
  }
  if (!got.ok) throw new Error(`board.wasm.gz: ${got.status}`);
  // What comes is counted unpacked, and then no header has its size: it is about this much.
  const size = packed ? 10.3e6 : Number(got.headers.get('content-length')), parts = [], from = got.body.getReader();
  for (let have = 0; ;) {
    const { done, value } = await from.read();
    if (done) break;
    came();
    parts.push(value);
    have += value.length;
    // A server that unpacks the file on the way sends more than the size it gave.
    if (size) told.forEach((tell) => tell(Math.min(99, Math.floor(have / size * 100))));
  }
  clearTimeout(late);
  let code = await new Blob(parts).arrayBuffer();
  // Some servers have a .gz file unpacked on the way.
  if (new Uint8Array(code, 0, 1)[0] === 0x1f) code = await new Response(new Blob([code]).stream().pipeThrough(new DecompressionStream('gzip'))).arrayBuffer();
  const go = new Go();
  const { instance } = await WebAssembly.instantiate(code, go.importObject);
  go.run(instance).then(over);
})();

// painted makes the runs of a line of the terminal, each with its colors. Both sides of
// each have the place of their column, as widths do not add up to whole pixels: a ground of several
// lines would have a ragged side, or gaps.
function painted(line) {
  const row = make('div');
  let end = 0, fg = '', bg = '', bold, faint, slant, under, struck, turned;
  for (const part of line.split(/(\x1b\[[\d;]*m)/)) {
    if (part[0] === '\x1b') {
      const codes = part.slice(2, -1).split(';').map(Number);
      for (let i = 0; i < codes.length; i++) {
        const c = codes[i];
        if (c === 0) { fg = bg = ''; bold = faint = slant = under = struck = turned = false; }
        else if (c === 1) bold = true;
        else if (c === 2) faint = true;
        else if (c === 3) slant = true;
        else if (c === 4) under = true;
        else if (c === 7) turned = true;
        else if (c === 9) struck = true;
        else if (c === 22) bold = faint = false;
        else if (c === 23) slant = false;
        else if (c === 24) under = false;
        else if (c === 27) turned = false;
        else if (c === 29) struck = false;
        else if (c === 39) fg = '';
        else if (c === 49) bg = '';
        else if ((c === 38 || c === 48) && codes[i + 1] === 2) {
          const color = `rgb(${codes.slice(i + 2, i + 5)})`;
          if (c === 38) fg = color; else bg = color;
          i += 4;
        }
      }
    } else if (part) {
      let ink = fg || 'var(--color-screen-ink)', ground = bg;
      if (turned) [ink, ground] = [bg || 'var(--color-paper)', ink];
      if (faint && !turned) ink = `color-mix(in srgb, ${ink} 70%, ${ground || 'var(--color-paper)'})`;
      const run = make('span', { textContent: part });
      const start = end;
      end += [...part].length;
      run.style.cssText = `left:${start}ch;right:calc(100% - ${end}ch);color:${ink};${ground && `background:${ground};`}${bold ? 'font-weight:700;' : ''}${slant ? 'font-style:italic;' : ''}${under || struck ? `text-decoration:${under ? 'underline ' : ''}${struck ? 'line-through' : ''};` : ''}`;
      row.append(run);
    }
  }
  return row;
}

async function board(figure) {
  const own = boards[figure.dataset.board], bar = figure.previousElementSibling;
  const hint = touch.matches ? 'Tap the board, or use its keys.' : 'Click the board, then use its keys, or scroll.';
  let play, timer, state = calm.matches ? 'stopped' : 'playing', touched = false, shows = true, lines = [], selected = '', view = figure.dataset.board, turning = 0, stuck = 0, naming = false, seen = false, steps = [...own.tour];
  const face = make('div', { ariaHidden: 'true' });
  const screen = make('div', { className: 'screen', tabIndex: 0, role: 'group', ariaLabel: own.label }, face);
  const stage = make('div', { className: 'stage' }, screen);
  const said = make('p', { className: 'says', textContent: hint });
  const news = make('p', { className: 'visually-hidden', role: 'status' });
  const keys = make('div', { className: 'keys', role: 'group', ariaLabel: 'Keys of the board' });
  const demo = make('div', { className: 'keys demo', role: 'group', ariaLabel: 'The demo' });
  const say = (text) => { said.textContent = news.textContent = text; };

  const on = {
    view: figure.dataset.board,
    draw(text, name, up, asks) {
      naming = asks;
      const next = text.split('\n');
      next.forEach((line, i) => {
        if (line === lines[i]) return;
        if (face.children[i]) face.children[i].replaceWith(painted(line)); else face.append(painted(line));
      });
      while (face.children.length > next.length) face.lastChild.remove();
      lines = next;
      if (touched && name && name !== selected) news.textContent = `${name} is selected.`;
      selected = name;
      if (up !== view) { view = up; fitKeys(); }
      on.drawn?.();
    },
    open(session) { enter(session); },
    asks(place) { tabOf(place)?.classList.add('dot'); },
    // A tab goes with its last pane, and else is called after another one that it has.
    closed(place, next, name, needs) {
      const tab = tabOf(place);
      if (!tab || tab.dataset.place !== place) return;
      if (!next) { tab.remove(); return; }
      tab.dataset.place = next;
      tab.textContent = name;
      tab.classList.toggle('dot', needs);
    },
    // The way that the wheel no longer moves anything is the page's.
    wheeled(moved) { stuck = moved ? 0 : turning; },
    // A page that is not served over https has no clipboard at all.
    async copy(text, done) { try { await navigator.clipboard.writeText(text); done(true); } catch { done(false); } },
    quit() { say('On your machine, q closes the board.'); },
  };
  const fit = () => {
    [on.cols, on.rows] = narrow.matches ? [42, 30] : medium.matches ? [100, 32] : [150, 40];
    on.ground = getComputedStyle(figure).getPropertyValue('--color-paper').trim();
    figure.style.setProperty('--cols', on.cols);
    lines = [];
  };
  // What a board of before Reset still had under way, such as a tab that was to close, is not for this one.
  let latest, drawn; // drawn comes with the first picture of the latest board, which takes nothing before that
  const start = () => {
    drawn = new Promise((done) => { on.drawn = done; });
    const mine = latest = Object.create(on);
    for (const [name, call] of Object.entries(on)) if (typeof call === 'function') mine[name] = (...all) => { if (mine === latest) call(...all); };
    return playBoard(mine);
  };
  // The demo is stopped, playing, paused or finished. A visitor who uses the board pauses it, and the
  // board stays live for them. Otherwise nothing moves unless the demo plays. Nobody is at a board
  // that is out of sight, or whose demo does not play and that no visitor has used: it is held, and
  // told so, since it then has no reason to look at its sessions and projects either.
  const resting = () => !shows || document.hidden;
  const hold = () => {
    const away = resting() || (state !== 'playing' && !touched);
    play?.hold(away || (state !== 'playing' && calm.matches), away);
  };
  const button = make('button', { type: 'button', className: 'run' }), status = make('p', { className: 'state' });
  const now = { playing: 'Playing', paused: 'Paused', stopped: 'Stopped', finished: 'Finished' };
  const turn = (to) => {
    if (to === 'paused' && !steps.length) to = 'finished';
    state = to;
    clearTimeout(timer);
    const all = own.tour.length;
    demo.dataset.state = to;
    button.textContent = to === 'playing' ? 'Pause' : 'Play';
    status.replaceChildren(make('span', { textContent: now[to] }), `${all - steps.length} of ${all}`);
    hold();
    if (to === 'playing') tour();
  };
  const take = () => { touched = true; if (state === 'playing') turn('paused'); else hold(); };
  const press = (key, shift = false) => {
    if (key === 'event') { play.ask(); said.textContent = own.event; return; }
    said.textContent = naming ? '' : buttons.find(([name]) => name === key)?.[3][view] ?? '';
    play.key(key, shift);
  };
  const byHand = (key, shift) => {
    take();
    stuck = 0;
    press(key, shift);
  };

  // A session is shown in its tab, over the screen, so that the frame keeps its size. One that is not
  // open yet gets a new tab at the end. Until the visitor goes back, the keys of the board rest:
  // nothing is typed into a session.
  const tabs = figure.querySelector('.tabs'), strip = tabs.firstElementChild;
  const home = make('button', { type: 'button', className: 'home here', textContent: 'rex-proj board', disabled: true });
  const its = make('button', { type: 'button' });
  const first = [...strip.children].slice(1).map((tab) => tab.cloneNode(true));
  const tabOf = (place) => place && strip.querySelector(`[data-place^="${place[0]}"]`);
  const light = (tab) => [...strip.children].forEach((it) => { it.classList.toggle('here', it === tab); it.disabled = it === tab; });
  const layTabs = () => strip.replaceChildren(home, ...first.map(({ textContent, className, dataset }) => {
    const tab = make('button', { type: 'button', textContent, className });
    tab.dataset.place = dataset.place;
    tab.addEventListener('click', async () => { take(); await drawn; play.tab(tab.dataset.place); });
    return tab;
  }));
  let inside, from;
  const fitKeys = () => keys.querySelectorAll('[data-key]').forEach((btn) => {
    const works = view in buttons.find(([key]) => key === btn.dataset.key)[3];
    btn.hidden = !works && !'hl'.includes(btn.dataset.key);
    btn.disabled = !play || Boolean(inside) || !works;
  });
  const enter = (session) => {
    if (!inside) from = document.activeElement;
    inside?.remove();
    its.remove();
    const name = session.name || selected, tab = tabOf(session.place) || its;
    inside = drawSession(session, name);
    tab.textContent = name;
    if (session.place) tab.dataset.place = session.place;
    if (tab === its) strip.append(its);
    tab.classList.remove('dot');
    light(tab);
    fitKeys();
    stage.append(inside);
    screen.classList.add('behind');
    const talk = inside.firstChild;
    talk.scrollTop = talk.scrollHeight;
    talk.focus({ preventScroll: true });
    say(touch.matches ? 'This is the session. Tap rex-proj board to go back.' : 'This is the session. Press esc, or click rex-proj board, to go back.');
  };
  const leave = () => {
    if (!inside) return;
    inside.remove();
    inside = null;
    its.remove();
    light(home);
    screen.classList.remove('behind');
    fitKeys();
    play.back();
    // A control of the demo that ends the session keeps the focus that the visitor put on it.
    if (!demo.contains(document.activeElement)) (from?.isConnected && from !== document.body ? from : screen).focus({ preventScroll: true });
    say(hint);
  };
  home.addEventListener('click', leave);
  // esc leads back from the board and from its keys. It also does from nowhere, which is where a
  // click on what takes no focus, such as the line of the session for typing, leaves the focus.
  document.addEventListener('keydown', (e) => {
    if (inside && e.key === 'Escape' && (e.target === document.body || figure.contains(e.target) || bar.contains(e.target))) { e.preventDefault(); leave(); }
  });

  for (const [key, textContent, ariaLabel] of buttons) {
    const btn = make('button', { type: 'button', textContent, ariaLabel });
    btn.dataset.key = key;
    btn.addEventListener('click', () => byHand(key));
    keys.append(btn);
  }
  const step = make('button', { type: 'button', textContent: 'Step', title: 'Play one step' });
  const reset = make('button', { type: 'button', textContent: 'Reset' });
  const controls = [button, step, reset];
  button.textContent = 'Play';
  demo.append(status, ...controls);

  let asked;
  if (sparing()) {
    asked = make('button', { type: 'button', className: 'btn btn--quiet', textContent: 'Play with the board' });
    bar.append(asked);
    await new Promise((go) => asked.addEventListener('click', go, { once: true }));
    loading(asked);
  } else {
    // The keys are there from the start, and work once the board does.
    fitKeys();
    controls.forEach((it) => { it.disabled = true; });
    loading(status);
    bar.append(keys, said, demo);
  }
  try {
    await program();
    fit();
    play = start();
    await Promise.race([drawn, stopped.then(() => { throw new Error('the program stopped'); })]);
  } catch (err) {
    console.warn(err);
    if (asked) asked.replaceWith(make('p', { textContent: lost })); else bar.remove();
    return;
  }
  const byKey = asked && document.activeElement === asked; // the board takes the focus of the button that goes
  asked?.remove();
  const rewind = () => {
    leave();
    layTabs();
    steps = [...own.tour];
    touched = false;
    play.stop();
    lines = [];
    selected = '';
    play = start();
    say(hint);
  };
  button.addEventListener('click', () => {
    if (state === 'playing') return turn('paused');
    ready();
    turn('playing');
  });
  const ready = () => {
    if (!steps.length) rewind();
    // The demo goes on from its own view, with nothing open or asked that the visitor left there.
    if (touched) {
      leave();
      press('Escape');
      if (view !== figure.dataset.board) press('p');
      touched = false;
    }
    seen = true;
  };
  step.addEventListener('click', async () => { ready(); await advance(); turn('paused'); });
  reset.addEventListener('click', () => { rewind(); turn('stopped'); });
  controls.forEach((it) => { it.disabled = false; });
  turn(state);
  fitKeys();
  tabs.removeAttribute('aria-hidden');
  const pictures = figure.querySelectorAll('picture'), drawnTabs = [...strip.children];
  layTabs();
  pictures.forEach((picture) => picture.remove());
  figure.append(stage);
  bar.append(keys, said, demo, news);
  if (byKey) screen.focus({ preventScroll: true });
  stopped.then(() => {
    play = null;
    clearTimeout(timer);
    tabs.setAttribute('aria-hidden', 'true');
    strip.replaceChildren(...drawnTabs);
    stage.replaceWith(...pictures);
    bar.remove();
  });

  screen.addEventListener('keydown', (e) => {
    // Tab and space stay with the page, but for the name of a new project, which esc ends.
    if (e.ctrlKey || e.metaKey || e.altKey || (e.key === ' ' && !naming)) return;
    if (e.key.length !== 1 && !/^(Arrow.*|Enter|Escape|Backspace)$/.test(e.key) && !(e.key === 'Tab' && naming)) return;
    e.preventDefault();
    byHand(e.key, e.shiftKey);
  });

  // The pointer goes to the program by its cell. A finger only taps, so that it can scroll the page.
  const cell = (e) => {
    const box = face.getBoundingClientRect();
    return [Math.floor((e.clientX - box.left) / box.width * on.cols), Math.floor((e.clientY - box.top) / box.height * lines.length)];
  };
  let over = '';
  screen.addEventListener('pointerdown', (e) => {
    if (e.button) return;
    take();
    said.textContent = '';
    if (e.pointerType === 'touch') return;
    screen.setPointerCapture(e.pointerId);
    over = String(cell(e));
    play.mouse('down', ...cell(e));
  });
  screen.addEventListener('pointermove', (e) => {
    stuck = 0;
    if (!screen.hasPointerCapture(e.pointerId) || e.pointerType === 'touch' || String(cell(e)) === over) return;
    over = String(cell(e));
    screen.classList.add('drags');
    play.mouse('move', ...cell(e));
  });
  screen.addEventListener('pointerup', (e) => {
    if (e.button) return;
    screen.classList.remove('drags');
    if (e.pointerType === 'touch') play.mouse('down', ...cell(e));
    play.mouse('up', ...cell(e));
  });
  screen.addEventListener('pointercancel', () => screen.classList.remove('drags'));

  // The wheel scrolls the page, until the visitor has clicked the board. Then it scrolls what is
  // under the pointer, and the page again at the end of that.
  let turned = 0;
  screen.addEventListener('wheel', (e) => {
    const way = Math.sign(e.deltaY);
    if (document.activeElement !== screen || e.ctrlKey || Math.abs(e.deltaX) >= Math.abs(e.deltaY) || stuck === way) return;
    e.preventDefault();
    const row = face.clientHeight / lines.length;
    if (way !== turning) turned = 0;
    turning = way;
    turned += Math.abs(e.deltaY) * (e.deltaMode ? row : 1);
    const by = Math.min(3, Math.floor(turned / row));
    if (!by) return;
    turned = 0;
    for (let i = 0; i < by; i++) play.mouse(way < 0 ? 'wheelup' : 'wheeldown', ...cell(e));
  }, { passive: false });

  // Until the visitor takes over, the board shows once what it can do. Out of sight the demo waits.
  function tour() {
    if (!seen) return;
    timer = setTimeout(async () => {
      if (resting()) return tour();
      if (!steps.length) return turn('finished');
      await advance();
      if (state === 'playing') turn('playing');
    }, 2800);
  }
  async function advance() {
    await drawn;
    if (!steps.length) return;
    const key = steps.shift(), btn = keys.querySelector(`[data-key="${key}"]`);
    press(key);
    btn?.classList.add('lit');
    setTimeout(() => btn?.classList.remove('lit'), 600);
  }
  new IntersectionObserver(([it], self) => { if (it.isIntersecting) { self.disconnect(); seen = true; if (state === 'playing') turn('playing'); } }, { threshold: 0.3 }).observe(figure);
  new IntersectionObserver(([it]) => { shows = it.isIntersecting; hold(); }).observe(figure);
  document.addEventListener('visibilitychange', hold);
  const again = () => { fit(); play?.look(); };
  document.addEventListener('themechange', again);
  for (const size of [narrow, medium]) size.addEventListener('change', again);
}

// The story of the keys plays on a board of its own, which gets real keys. Each part starts a board
// on a view and presses the keys of before unseen. Then each step lights what it names and shows
// its key beside that, if it has one, and presses it: the board does the rest.
const keyStory = [
  { title: 'p to switch sides', view: 'projects', before: ['l'], steps: [['Passkey recovery', 'p'], ['Passkey recovery', 'p'], ['Passkey recovery']] },
  { title: 'P to make a project', view: 'sessions', before: [], steps: [['Double rollouts', 'P'], ['in research: ', 'Enter'], ['linked.', 'p'], ['Double rollouts']] },
  { title: 'n for what needs you', view: 'sessions', before: [], steps: [['Double rollouts', 'n'], ['Typed timeouts', 'n'], ['Trim IAM roles']] },
];
// The board of the story is as large as the picture that it takes the place of.
const small = matchMedia('(max-width: 40rem), (min-width: 60.01rem) and (max-width: 75rem)');
const sleep = (ms) => new Promise((done) => setTimeout(done, ms));

// boxOf returns where a thing is on the screen, in cells: a card, the lines of a session, or a line at the end.
function boxOf(lines, name, view, cols) {
  const text = lines.map((line) => [...line.replace(/\x1b\[[\d;]*m/g, '')]);
  const has = (row) => text[row].join('').indexOf(name);
  const all = [...text.keys()].filter((row) => row > 3 && has(row) >= 0);
  if (!all.length) return null;
  const foot = text.length - 4;
  if (all[0] >= foot) return { x: 0, y: all[0], w: cols, h: 1 };
  let y = all[0];
  if (view === 'sessions') return { x: 0, y, w: cols - 1, h: /^\s*[!$x]|^ . \S/.test(text[y + 1].join('').slice(3)) || text[y + 1].join('').trim().length > 3 && !/@/.test(text[y + 1].join('')) ? 2 : 1 };
  const x = has(y) - 2;
  while (y > 0 && !'╭┎┌┏'.includes(text[y][x])) y--;
  let end = y, right = x;
  while (end < text.length - 1 && !'╰┖└┗'.includes(text[end][x])) end++;
  while (right < cols && !'╮┒┐┓'.includes(text[y][right])) right++;
  return { x, y, w: right - x + 1, h: end - y + 1 };
}

async function story(section) {
  const figure = section.querySelector('.board'), button = section.querySelector('.onward'), back = section.querySelector('.oneback'), step = section.querySelector('.onestep'), picks = [...section.querySelectorAll('.cases button')];
  // Without the program the section is its text and its picture, with nothing to press.
  const still = (say) => { section.classList.add('no-stories'); if (say) figure.before(make('p', { textContent: lost })); };
  let asked = false, first = 0;
  // A part that is picked before the program is there plays once it is.
  const early = new AbortController();
  const picked = new Promise((go) => [button, ...picks].forEach((it, i) => it.addEventListener('click', () => {
    first = Math.max(0, i - 1);
    picks.forEach((pick, n) => pick.setAttribute('aria-pressed', n === first));
    if (!asked) loading(button);
    asked = true;
    go();
  }, { signal: early.signal })));
  if (sparing()) await picked;
  try { await program(); } catch (err) { console.warn(err); still(asked); return; }

  const face = make('div'), dim = make('i'), ring = make('b'), key = make('kbd');
  const spot = make('div', { className: 'spot' }, dim, ring, key);
  const stage = make('div', { className: 'stage' }, make('div', { className: 'screen', ariaHidden: 'true' }, face, spot));
  let play, lines = [], view, cols, draws = 0, part = 0, next = 0, run = 0, paused, goOn, shows = true;
  // Every step of every part, the one of them that is lit, and the step that the button goes on from.
  const all = keyStory.flatMap(({ steps }, i) => steps.map((_, n) => [i, n]));
  let lit = -1, onto = 0;

  // start brings a board to step n of a part.
  const start = async ({ view: from, before: first, steps }, n = 0) => {
    const before = [...first, ...steps.slice(0, n).map(([, press]) => press)];
    play?.stop();
    let drawn, mine = true, shown = !before.length;
    const came = new Promise((done) => { drawn = done; });
    const ground = () => getComputedStyle(figure).getPropertyValue('--color-paper').trim();
    const on = {
      view: from, cols: small.matches ? 42 : 82, rows: small.matches ? 24 : 27, ground: ground(),
      draw(text, _, up) {
        if (!mine) return;
        lines = text.split('\n');
        view = up;
        draws++;
        if (shown) face.replaceChildren(...lines.map(painted));
        drawn();
      },
      open() {}, asks() {}, closed() {}, wheeled() {}, copy(_, done) { done(false); }, quit() {},
    };
    figure.style.setProperty('--cols', cols = on.cols);
    const board = playBoard(on);
    play = {
      key: (name) => board.key(name, false),
      // Nobody is at a board that is out of sight: it then looks at nothing by itself.
      hold: () => board.hold(true, !shows || document.hidden),
      look() { on.ground = ground(); board.look(); },
      stop() { mine = false; board.stop(); },
    };
    await came;
    await sleep(200);
    if (mine) play.hold();
    // Another part can have been picked meanwhile, and play is the board of that one then.
    for (const name of before) { board.key(name, false); await sleep(200); }
    if (mine && n) await settled(-1, steps[n][0]);
    if (!mine) return;
    shown = true;
    face.replaceChildren(...lines.map(painted));
  };
  const light = (name, press) => {
    const box = boxOf(lines, name, view, cols);
    spot.classList.toggle('on', Boolean(box));
    if (!box) return;
    const [l, t, r, b] = [box.x / cols, box.y / lines.length, (box.x + box.w) / cols, (box.y + box.h) / lines.length].map((n) => `${n * 100}%`);
    dim.style.clipPath = `polygon(evenodd, 0 0, 100% 0, 100% 100%, 0 100%, 0 0, ${l} ${t}, ${r} ${t}, ${r} ${b}, ${l} ${b}, ${l} ${t}, 0 0)`;
    ring.style.cssText = `left:${l};top:${t};width:${box.w / cols * 100}%;height:${box.h / lines.length * 100}%`;
    key.textContent = press === 'Enter' ? 'enter' : press ?? '';
    // Beside a card, on the side that has room, and under the end of a line, where it hides no text of it. The last lines have it above.
    const wide = box.w > cols / 2, low = box.y > lines.length - 5, side = box.x + box.w > cols - 8 ? `right:calc(${100 - box.x / cols * 100}% + 0.6em)` : `left:calc(${r} + 0.6em)`;
    key.style.cssText = wide ? `right:4%;${low ? `bottom:${(1 - box.y / lines.length) * 100 + 1}%` : `top:calc(${b} + 0.2em)`}` : `${side};bottom:${(1 - (box.y + box.h) / lines.length) * 100}%`;
  };
  // The button pauses a part that plays, and else offers the next one by its title.
  const rest = (i, n = 0) => { next = i; onto = n; button.classList.add('ready'); button.textContent = `Play: ${keyStory[i].title}`; };
  const plays = () => { paused = null; goOn?.(); button.classList.remove('ready'); button.textContent = 'Pause'; };
  // wait goes on after ms, and after a pause, and says whether another part has taken over. Where
  // nothing may move it does not wait, and the part shows how it ends.
  const wait = async (ms, mine) => { if (!calm.matches) await sleep(ms); await paused; return mine !== run; };
  // settled waits for what a key brings: a picture after it, then a moment without another, then the name of the next step.
  const settled = async (was, name) => {
    for (let n = 0, last; n < 40 && (draws === was || draws !== last); n++) { last = draws; await sleep(75); }
    for (let n = 0; n < 40 && !boxOf(lines, name, view, cols); n++) await sleep(75);
  };
  const tell = async (i, from = 0) => {
    const mine = ++run;
    part = i;
    picks.forEach((pick, n) => pick.setAttribute('aria-pressed', n === i));
    plays();
    if (calm.matches) rest((i + 1) % keyStory.length);
    spot.className = 'spot';
    await start(keyStory[i], from);
    const { steps } = keyStory[i];
    for (const [n, [name, press]] of steps.entries()) {
      if (n < from) continue;
      if (await wait(700, mine)) return;
      light(name, press);
      lit = all.findIndex(([p, s]) => p === i && s === n);
      if (!press) break;
      if (await wait(1500, mine)) return;
      spot.classList.add('key');
      if (await wait(1100, mine)) return;
      const was = draws;
      play.key(press);
      spot.className = 'spot';
      await settled(was, steps[n + 1][0]);
    }
    if (await wait(1500, mine)) return;
    rest((i + 1) % keyStory.length);
  };
  // stepTo stops the story and shows one step of it, on a board that is brought there unseen: a key
  // has no opposite that would lead back.
  const stepTo = async (to) => {
    const mine = ++run, [i, n] = all[lit = (to + all.length) % all.length], [name, press] = keyStory[i].steps[n];
    paused = null;
    goOn?.();
    part = i;
    picks.forEach((pick, at) => pick.setAttribute('aria-pressed', at === i));
    if (press) rest(i, n); else rest((i + 1) % keyStory.length);
    spot.className = 'spot';
    await start(keyStory[i], n);
    if (mine !== run) return;
    light(name, press);
    if (press) spot.classList.add('key');
  };
  try {
    await Promise.race([start(keyStory[first]), stopped.then(() => { throw new Error('the program stopped'); })]);
  } catch (err) { console.warn(err); still(asked); return; }
  const pictures = figure.querySelectorAll('picture');
  pictures.forEach((picture) => picture.remove());
  figure.append(stage);
  early.abort();
  rest(first);
  picks.forEach((pick, i) => pick.addEventListener('click', () => tell(i)));
  button.addEventListener('click', () => {
    if (!button.classList.contains('ready')) { paused = new Promise((go) => { goOn = go; }); rest(part); } else if (paused) plays(); else tell(next, onto);
  });
  back.addEventListener('click', () => stepTo(lit < 0 ? -1 : lit - 1));
  step.addEventListener('click', () => stepTo(lit + 1));
  back.disabled = step.disabled = false;
  if (asked) tell(first);
  stopped.then(() => { run++; stage.replaceWith(...pictures); still(); });
  new IntersectionObserver(([it]) => { shows = it.isIntersecting; play.hold(); }).observe(figure);
  document.addEventListener('visibilitychange', () => play.hold());
  document.addEventListener('themechange', () => play.look());
  // A board of another size starts its part again.
  small.addEventListener('change', () => { run++; lit = -1; plays(); rest(part); spot.className = 'spot'; start(keyStory[part]); });
}

const starts = (figure, start) => new IntersectionObserver(([it], self) => { if (it.isIntersecting) { self.disconnect(); start(); } }, { rootMargin: '400px' }).observe(figure);
document.querySelectorAll('[data-board]').forEach((figure) => {
  figure.before(make('div', { className: 'play' })); // holds the place of the keys, so that nothing moves when they come
  starts(figure, () => board(figure));
});
document.querySelectorAll('.return').forEach((section) => starts(section.querySelector('.board'), () => story(section)));
