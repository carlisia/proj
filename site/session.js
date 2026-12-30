// A Claude Code session as its tab shows it, drawn from what play/tab.go has of it.
const make = (tag, props = {}, ...children) => {
  const el = Object.assign(document.createElement(tag), props);
  el.append(...children);
  return el;
};

// The words of a message, with what is bold or code in them.
const words = (text) => text.split(/(\*\*.+?\*\*|`.+?`)/).filter(Boolean).map((part) => {
  if (part.startsWith('**')) return make('b', { textContent: part.slice(2, -2) });
  return part.startsWith('`') ? make('code', { textContent: part.slice(1, -1) }) : part;
});

// The parts of a message, which empty lines set apart. It is no more of Markdown than the
// made-up sessions use: each item of a list and each row of a table is on one line.
const parts = (text) => text.split('\n\n').map((part) => {
  const lines = part.split('\n');
  if (part.startsWith('```')) return make('pre', {}, make('code', { textContent: lines.slice(1, -1).join('\n') }));
  if (part.startsWith('|')) {
    const [head, , ...rows] = lines.map((line) => line.slice(1, -1).split('|').map((cell) => words(cell.trim())));
    return make('table', {},
      make('thead', {}, make('tr', {}, ...head.map((cell) => make('th', { scope: 'col' }, ...cell)))),
      make('tbody', {}, ...rows.map((row) => make('tr', {}, ...row.map((cell) => make('td', {}, ...cell))))));
  }
  const mark = [[/^> /, 'blockquote', 'p'], [/^- /, 'ul', 'li'], [/^\d+\. /, 'ol', 'li']].find(([start]) => start.test(part));
  if (mark) return make(mark[1], {}, ...lines.map((line) => make(mark[2], {}, ...words(line.replace(mark[0], '')))));
  return make('p', {}, ...words(lines.join(' ')));
});

export function drawSession({ dir, you, steps = [], error }, name) {
  const logo = document.querySelector('.claude svg').cloneNode(true);
  logo.querySelectorAll('[id]').forEach((el) => el.removeAttribute('id'));
  const talk = make('div', { className: 'talk', tabIndex: 0, role: 'group', ariaLabel: `The session ${name} in Claude Code, all made up. Escape leads back to the board.` },
    make('div', { className: 'claude' }, logo, make('p', {}, make('b', { textContent: 'Claude Code' }), make('br'), make('span', { className: 'dim', textContent: dir }))));
  if (you) talk.append(make('p', { className: 'you', textContent: you }));
  for (const { says, tool, on, result } of steps) {
    if (says) { talk.append(make('div', { className: 'says-so' }, ...parts(says))); continue; }
    const ran = make('div', { className: 'tool' }, make('p', { className: 'says-so' }, make('b', { textContent: tool }), `(${on})`));
    if (result) ran.append(make('p', { className: 'result', textContent: result }));
    talk.append(ran);
  }
  if (error) talk.append(make('p', { className: 'result failed', textContent: error }));
  return make('div', { className: 'inside' }, talk,
    make('div', { className: 'input', ariaHidden: 'true' }, make('span')), make('p', { className: 'hint', ariaHidden: 'true', textContent: '? for shortcuts' }));
}
