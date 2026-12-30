// The boards on the page are the real program: internal/board, built for the browser by
// play/build.sh, on made-up projects and sessions that it reads from the files below. The picture
// in the HTML stays when it cannot be loaded.
import { drawSession } from './session.js';

const calm = matchMedia('(prefers-reduced-motion: reduce)');
const narrow = matchMedia('(max-width: 40rem)');
const touch = matchMedia('(pointer: coarse)');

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

let started;
const program = () => started ??= (async () => {
  globalThis.fs = memory();
  await import('./board/wasm_exec.js');
  const got = await fetch('board/board.wasm.gz', { cache: 'no-cache' }); // the program has to match this script
  if (!got.ok) throw new Error(`board.wasm.gz: ${got.status}`);
  let code = await got.arrayBuffer();
  // Some servers have a .gz file unpacked on the way.
  if (new Uint8Array(code, 0, 1)[0] === 0x1f) code = await new Response(new Blob([code]).stream().pipeThrough(new DecompressionStream('gzip'))).arrayBuffer();
  const go = new Go();
  const { instance } = await WebAssembly.instantiate(code, go.importObject);
  go.run(instance);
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
  let play, timer, paused = calm.matches, touched = false, shows = true, lines = [], selected = '', view = figure.dataset.board, turning = 0, stuck = 0, naming = false;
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
    // The way that the wheel no longer moves anything is the page's.
    wheeled(moved) { stuck = moved ? 0 : turning; },
    copy(text, done) { navigator.clipboard.writeText(text).then(() => done(true), () => done(false)); },
    quit() { say('On your machine, q closes the board.'); },
  };
  const fit = () => {
    [on.cols, on.rows] = narrow.matches ? [42, 30] : [150, 40];
    on.ground = getComputedStyle(figure).getPropertyValue('--color-paper').trim();
    figure.style.setProperty('--cols', on.cols);
    lines = [];
  };
  const hold = () => play.hold(paused || !shows || document.hidden);
  const press = (key, shift = false) => {
    if (key === 'event') { play.ask(); said.textContent = own.event; return; }
    said.textContent = naming ? '' : buttons.find(([name]) => name === key)?.[3][view] ?? '';
    play.key(key, shift);
  };
  const byHand = (key, shift) => {
    touched = true;
    stuck = 0;
    clearTimeout(timer);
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
    tab.addEventListener('click', () => { touched = true; clearTimeout(timer); play.tab(tab.dataset.place); });
    return tab;
  }));
  let inside, from;
  const fitKeys = () => keys.querySelectorAll('[data-key]').forEach((btn) => {
    const works = view in buttons.find(([key]) => key === btn.dataset.key)[3];
    btn.hidden = !works && !'hl'.includes(btn.dataset.key);
    btn.disabled = Boolean(inside) || !works;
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
    (from?.isConnected && from !== document.body ? from : screen).focus({ preventScroll: true });
    say(hint);
  };
  home.addEventListener('click', leave);
  figure.addEventListener('keydown', (e) => { if (inside && e.key === 'Escape') { e.preventDefault(); leave(); } });

  // On a phone, or where data is to be saved, the program loads when it is asked for.
  let asked;
  if ((touch.matches && narrow.matches) || navigator.connection?.saveData) {
    asked = make('button', { type: 'button', className: 'btn btn--quiet', textContent: 'Play with the board' });
    bar.append(asked);
    await new Promise((go) => asked.addEventListener('click', go, { once: true }));
    asked.textContent = 'Loading...';
  }
  try {
    await program();
    fit();
    const drawn = new Promise((done) => { on.drawn = done; });
    play = playBoard(on);
    await drawn;
  } catch (err) {
    console.warn(err);
    if (asked) asked.replaceWith(make('p', { textContent: 'The board did not load. The picture shows what it looks like.' })); else bar.remove();
    return;
  }
  asked?.remove();
  hold();
  for (const [key, textContent, ariaLabel] of buttons) {
    const btn = make('button', { type: 'button', textContent, ariaLabel });
    btn.dataset.key = key;
    btn.addEventListener('click', () => byHand(key));
    keys.append(btn);
  }
  const pause = make('button', { type: 'button', className: 'pause', textContent: paused ? 'Play' : 'Pause' });
  pause.addEventListener('click', () => {
    paused = !paused;
    pause.textContent = paused ? 'Play' : 'Pause';
    clearTimeout(timer);
    hold();
    tour();
  });
  const reset = make('button', { type: 'button', className: 'pause', textContent: 'Reset' });
  reset.addEventListener('click', () => {
    clearTimeout(timer);
    leave();
    layTabs();
    steps.length = 0;
    play.stop();
    lines = [];
    selected = '';
    play = playBoard(on);
    hold();
    say(hint);
  });
  demo.append(pause, reset);
  fitKeys();
  tabs.removeAttribute('aria-hidden');
  layTabs();
  figure.querySelectorAll('picture').forEach((picture) => picture.remove());
  figure.append(stage);
  bar.append(keys, said, demo, news);

  screen.addEventListener('keydown', (e) => {
    // Tab and space stay with the page, but for the name of a new project, which esc ends.
    if (e.ctrlKey || e.metaKey || e.altKey || (e.key === ' ' && !naming)) return;
    if (e.key.length > 1 && !/^(Arrow.*|Enter|Escape|Backspace)$/.test(e.key) && !(e.key === 'Tab' && naming)) return;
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
    touched = true;
    clearTimeout(timer);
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

  // Until the visitor takes over, the board shows once what it can do.
  const steps = [...own.tour];
  let seen = false;
  function tour() {
    if (!seen || touched || paused || !steps.length) return;
    timer = setTimeout(() => {
      const key = steps.shift(), btn = keys.querySelector(`[data-key="${key}"]`);
      press(key);
      btn?.classList.add('lit');
      setTimeout(() => btn?.classList.remove('lit'), 600);
      tour();
    }, 2800);
  }
  new IntersectionObserver(([it], self) => { if (it.isIntersecting) { self.disconnect(); seen = true; tour(); } }, { threshold: 0.3 }).observe(figure);
  new IntersectionObserver(([it]) => { shows = it.isIntersecting; hold(); }).observe(figure);
  document.addEventListener('visibilitychange', hold);
  const again = () => { fit(); play.look(); };
  document.addEventListener('themechange', again);
  narrow.addEventListener('change', again);
}

document.querySelectorAll('[data-board]').forEach((figure) => {
  figure.before(make('div', { className: 'play' })); // holds the place of the keys, so that nothing moves when they come
  new IntersectionObserver(([it], self) => { if (it.isIntersecting) { self.disconnect(); board(figure); } }, { rootMargin: '400px' }).observe(figure);
});
