// The options of options.html, each on the real board, which gets real keys. Only for comparing them:
// it borrows the program and its drawing from board.js, which exports neither.
const at = location.origin;
const source = (await (await fetch('board.js')).text())
  .replace("'./session.js'", `'${at}/session.js'`)
  .replace("'./board/wasm_exec.js'", `'${at}/board/wasm_exec.js'`);
const { program, painted } = await import(URL.createObjectURL(new Blob([`${source}\nexport { program, painted };`], { type: 'text/javascript' })));
const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
const small = matchMedia('(max-width: 40rem)').matches;
const [cols, rows] = small ? [42, 30] : [104, 30];
const wait = (ms) => new Promise((done) => setTimeout(done, ms));

// A part starts a board on a view and presses the keys of before unseen. Then each step lights what
// it names, presses its key next to that, if it has one, and the board does the rest.
const project = { view: 'projects', before: ['l'], steps: [['Passkey recovery', 'p'], ['Passkey recovery', 'p'], ['Passkey recovery']] };
const naming = { view: 'sessions', before: [], steps: [['Refund API', 'P'], ['new project in']] };
const next = { view: 'sessions', before: [], steps: [['Refund API', 'n'], ['Money type', 'n'], ['Permissions']] };
const options = {
  A: [
    { ...project, steps: project.steps.slice(1) },
    { view: 'projects', before: ['p', 'n', 'n'], steps: [['Orders service', 'p'], ['Orders service']] },
  ],
  B: [
    naming,
    { view: 'sessions', before: ['P'], steps: [['new project in', 'Enter'], ['linked.']] },
    { view: 'sessions', before: ['P', 'Enter'], steps: [['Refund API', 'p'], ['Refund API']] },
  ],
  C: [
    next,
    { view: 'sessions', before: ['n'], steps: [['Money type', 'c'], ['Money type']] },
    { view: 'sessions', before: ['n', 'c'], steps: [['Money type', 'c'], ['Money type']] },
  ],
  D: [
    project,
    { view: 'sessions', before: [], steps: [['Refund API', 'P'], ['new project in', 'Enter'], ['linked.', 'p'], ['Refund API']] },
    next,
  ],
};

// boxOf returns where a thing is on the screen, in cells: a card, the lines of a session, or a line at the end.
function boxOf(lines, name, view) {
  const text = lines.map((line) => [...line.replace(/\x1b\[[\d;]*m/g, '')]);
  const has = (row) => text[row].join('').indexOf(name);
  const all = text.keys().filter((row) => row > 3 && has(row) >= 0).toArray();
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

const make = (tag, className = '') => Object.assign(document.createElement(tag), { className });

async function option(section) {
  const parts = options[section.dataset.option], picks = [...section.querySelectorAll('.picks button')];
  const button = section.querySelector('.onward');
  const face = make('div'), over = make('div', 'over'), dim = make('i'), ring = make('b'), key = make('kbd');
  const screen = make('div', 'screen');
  screen.ariaHidden = 'true';
  over.append(dim, ring, key);
  screen.append(face, over);
  section.querySelector('.stage').append(screen);
  section.querySelector('.rex').style.setProperty('--cols', cols);
  let play, lines = [], view, part = -1, run = 0;

  const start = async ({ view: first, before }) => {
    play?.stop();
    let drawn;
    const ready = new Promise((done) => { drawn = done; });
    let mine = true, shown = !before.length;
    const on = {
      view: first, cols, rows, ground: getComputedStyle(section).getPropertyValue('--color-paper').trim(),
      draw(text, _, up) {
        if (!mine) return;
        lines = text.split('\n');
        view = up;
        if (shown) face.replaceChildren(...lines.map(painted));
        drawn();
      },
      open() {}, asks() {}, wheeled() {}, copy() {}, quit() {},
    };
    const board = playBoard(on);
    play = { key: (name) => board.key(name, false), stop() { mine = false; board.stop(); } };
    document.addEventListener('themechange', () => { if (mine) { on.ground = getComputedStyle(section).getPropertyValue('--color-paper').trim(); board.look(); } });
    await ready;
    await wait(200);
    board.hold(true);
    for (const name of before) { play.key(name); await wait(200); }
    shown = true;
    face.replaceChildren(...lines.map(painted));
  };
  const light = (name, press) => {
    const box = boxOf(lines, name, view);
    over.classList.toggle('on', Boolean(box));
    if (!box) return;
    const [l, t, r, b] = [box.x / cols, box.y / lines.length, (box.x + box.w) / cols, (box.y + box.h) / lines.length].map((n) => `${n * 100}%`);
    dim.style.clipPath = `polygon(evenodd, 0 0, 100% 0, 100% 100%, 0 100%, 0 0, ${l} ${t}, ${r} ${t}, ${r} ${b}, ${l} ${b}, ${l} ${t}, 0 0)`;
    ring.style.cssText = `left:${l};top:${t};width:${box.w / cols * 100}%;height:${box.h / lines.length * 100}%`;
    key.textContent = press === 'Enter' ? 'enter' : press ?? '';
    // Beside a card, and under the end of a line, where it hides no text of it. The last lines have it above.
    const wide = box.w > cols / 2, low = box.y > lines.length - 5;
    key.style.cssText = wide ? `right:4%;${low ? `bottom:${(1 - box.y / lines.length) * 100 + 1}%` : `top:calc(${b} + 0.2em)`}` : `left:calc(${r} + 0.6em);bottom:${(1 - (box.y + box.h) / lines.length) * 100}%`;
  };
  const tell = async (i) => {
    const now = ++run, over_ = () => now !== run;
    part = i;
    picks.forEach((pick, n) => pick.setAttribute('aria-pressed', n === i));
    button.classList.remove('ready');
    button.setAttribute('aria-disabled', 'true');
    button.textContent = `Playing: ${picks[i].dataset.title}`;
    over.classList.remove('on', 'key');
    await start(parts[i]);
    for (const [name, press] of parts[i].steps) {
      if (over_()) return;
      if (!calm) await wait(700);
      if (over_()) return;
      light(name, press);
      if (!press) break;
      if (!calm) await wait(1500);
      if (over_()) return;
      over.classList.add('key');
      if (!calm) await wait(1100);
      if (over_()) return;
      play.key(press);
      over.classList.remove('on', 'key');
      await wait(250);
    }
    if (!calm) await wait(1500);
    if (over_()) return;
    button.classList.add('ready');
    button.setAttribute('aria-disabled', 'false');
    button.textContent = `Play: ${picks[(i + 1) % picks.length].dataset.title}`;
  };
  picks.forEach((pick, i) => pick.addEventListener('click', () => tell(i)));
  button.addEventListener('click', () => { if (button.classList.contains('ready')) tell((part + 1) % parts.length); });
  button.textContent = `Play: ${picks[0].dataset.title}`;
  await start(parts[0]);
}

await program();
for (const section of document.querySelectorAll('.option')) await option(section);
