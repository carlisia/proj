// The two stories on the page: where enter leads, and what a checkpoint hands to a new session.
// Without this script the HTML shows how each one ends.
const calm = matchMedia('(prefers-reduced-motion: reduce)').matches;
// tells plays a story. It has parts, each from a first step to a last one, and picks holds the
// button of each. The button next to the window says which part plays, and then offers the
// following one by its title. Where nothing may move a part shows its still.
const tells = ({ button, picks, parts, titles, stills, waits, show }) => {
  let timer, part = -1; // part: the one that was played last
  const at = (step) => {
    show(step);
    picks.forEach((pick, i) => pick.setAttribute('aria-pressed', step >= parts[i][0] && step <= parts[i][1]));
  };
  const play = (step, end) => {
    clearTimeout(timer);
    at(step);
    const ready = step === end;
    button.classList.toggle('ready', ready);
    button.setAttribute('aria-disabled', !ready);
    button.textContent = ready ? `Play: ${titles[(part + 1) % parts.length]}` : `Playing: ${titles[part]}`;
    if (!ready) timer = setTimeout(play, waits[step], step + 1, end);
  };
  const tell = (i) => {
    part = i;
    calm ? play(stills[i], stills[i]) : play(...parts[i]);
  };
  picks.forEach((pick, i) => pick.addEventListener('click', () => tell(i)));
  button.addEventListener('click', () => { if (button.classList.contains('ready')) tell((part + 1) % parts.length); });
  at(0);
};

const trip = document.querySelector('.trip'), cases = [...document.querySelectorAll('[data-case]')];
// Each case has five steps: the board, the project picked on it, enter pressed, and the session, at
// first with what the board also shows of it lit.
tells({
  button: trip.querySelector('.onward'), picks: cases,
  parts: [[0, 4], [5, 9], [10, 14]], titles: ['session open', 'session closed', 'no session yet'], stills: [3, 8, 13],
  waits: cases.flatMap(() => [900, 1900, 1700, 3400, 0]),
  show: (step) => {
    const scene = cases[Math.floor(step / 5)].dataset.case, at = step % 5, board = at < 3;
    trip.querySelectorAll('[data-scene]').forEach((el) => { el.hidden = !el.dataset.scene.split(' ').includes(scene); });
    trip.dataset.now = scene;
    trip.classList.toggle('picked', at === 1 || at === 2);
    trip.classList.toggle('pressed', at === 2);
    trip.querySelector('.session').classList.toggle('from-board', board);
    // An open session has its tab all along, with a dot while it waits for an answer.
    const tab = trip.querySelector('.strip [data-scene="open"]');
    tab.classList.toggle('here', !board);
    tab.classList.toggle('dot', board);
    trip.querySelectorAll('mark').forEach((el) => el.classList.toggle('lit', at === 3));
  },
});

const relay = document.querySelector('.relay');
// The steps: a file is written at each one from 2 to 6, and the session is closed. Then the board is
// there twice, with the project picked: enter brings back the old session, and R starts a new one,
// which reads the files from 15 to 17 and answers after that.
const written = 7, closed = 8, picked = 9, entered = 10, resumed = 11, again = 12, pressed = 13, fresh = 14, last = 21;
const waits = [2600, 1300, 1700, 1700, 1700, 1700, 1700, 2200, 1800, 2200, 2200, 2600, 1800, 2200, 2400, 1300, 1300, 1300, 2600, 2600, 3000];
const parts = [[0, closed], [picked, resumed], [again, last]]; // the first and last step of each part of the story
const titles = ['/proj to save', 'enter to resume', 'R to start fresh']; // what the button calls each part
const stills = [written, resumed, last]; // what each part shows where nothing may move
const session = relay.querySelector('.session');
const show = (step) => {
  relay.classList.toggle('first', step < fresh);
  relay.classList.toggle('waiting', step === 0);
  relay.classList.toggle('typing', step === 1);
  relay.classList.toggle('sent', step > 1);
  relay.classList.toggle('picked', [picked, entered, again, pressed].includes(step));
  relay.classList.toggle('pressed', step === pressed || step === entered);
  relay.classList.toggle('by-enter', step >= picked && step <= resumed);
  relay.classList.toggle('resumed', step === resumed);
  relay.querySelector('.shut kbd').textContent = step < again ? 'enter' : 'R';
  session.classList.toggle('from-board', step >= closed && step < fresh && step !== resumed);
  // A file is lit together with what the chat says that goes into it, or comes from it.
  relay.querySelectorAll('[data-lit]').forEach((el) => el.classList.toggle('lit', el.dataset.lit.split(' ').includes(`${step}`)));
  const file = step > 1 && step < written && relay.querySelector(`.files [data-at="${step}"] dt`);
  relay.querySelector('.busy').textContent = file ? `Writing ${file.textContent}` : '';
  relay.querySelectorAll('[data-at]').forEach((el) => el.classList.toggle('off', el.dataset.at > step));
};
tells({ button: relay.querySelector('.onward'), picks: document.querySelectorAll('[data-story]'), parts, titles, stills, waits, show });

// The two slides at the top take turns, until the visitor uses a board. They wait while the
// pointer or the focus of the keyboard is on them. After a tap a touch screen has the pointer stay
// where it was, so there it does not count.
const slides = document.querySelectorAll('.slide'), top = document.querySelector('.slides');
const resting = `${matchMedia('(hover: hover)').matches ? ':hover, ' : ''}:has(:focus-visible)`;
let turn, still = calm, shift = 0; // shift: how far the text moves in, which never brings it under the arrow
const slideOn = () => {
  const old = [...slides].findIndex((slide) => !slide.inert), to = (old + 1) % slides.length;
  slides[old].inert = true;
  slides[to].inert = false;
  if (calm) return;
  slides.forEach((slide) => slide.getAnimations().forEach((it) => it.cancel()));
  slides[old].animate({ translate: ['0', '-24px'], opacity: [1, 0], visibility: ['visible', 'visible'] }, { duration: 180, easing: 'ease-in' });
  slides[to].animate({ translate: [`${shift}px`, '0'], opacity: [0, 1] }, { duration: 320, delay: 140, easing: 'cubic-bezier(0.16, 1, 0.3, 1)', fill: 'backwards' });
};
const goOn = () => {
  clearTimeout(turn);
  // The second slide has more to read.
  if (!still && !top.matches(resting)) turn = setTimeout(() => { slideOn(); goOn(); }, slides[1].inert ? 6000 : 10000);
};
const next = document.querySelector('.next');
next.addEventListener('click', () => { slideOn(); goOn(); });
// The lines are balanced, so no box is as wide as the text. The text itself says where it ends.
const measure = () => {
  const halves = [...slides].flatMap((slide) => {
    const box = slide.getBoundingClientRect(), line = document.createRange();
    return [...slide.children].flatMap((part) => { line.selectNodeContents(part); return [...line.getClientRects()].map((it) => it.right - (box.left + box.right) / 2); });
  });
  const half = Math.max(...halves), box = top.getBoundingClientRect();
  next.style.setProperty('--half', `${half}px`);
  shift = Math.max(0, Math.min(24, Math.floor(next.getBoundingClientRect().left - (box.left + box.right) / 2 - half)));
};
new ResizeObserver(measure).observe(top);
document.fonts.ready.then(measure);
for (const type of ['pointerenter', 'pointerleave', 'focusin']) top.addEventListener(type, goOn);
top.addEventListener('focusout', () => setTimeout(goOn)); // once the focus has moved
for (const type of ['pointerdown', 'keydown']) {
  document.addEventListener(type, (e) => { if (!still && e.target.closest?.('[data-board], .play')) { still = true; goOn(); } });
}
goOn();

// The link of the section that is on the screen, told to screen readers alone.
document.querySelectorAll('.nav a[href="#install"], .nav a[href="#faq"]').forEach((link) => {
  new IntersectionObserver(([it]) => { if (it.isIntersecting) link.setAttribute('aria-current', 'true'); else link.removeAttribute('aria-current'); }, { rootMargin: '-50% 0px' })
    .observe(document.querySelector(link.getAttribute('href')));
});

// The key of the floating board shows it, and hides it again.
const floats = document.querySelector('[data-float]');
floats.parentElement.hidden = false;
floats.addEventListener('click', () => floats.setAttribute('aria-pressed', !document.querySelector('.float').classList.toggle('away')));

// hold makes a change to the page and keeps el where the visitor sees it.
const hold = (el, change) => {
  const at = el.getBoundingClientRect().top;
  change();
  scrollBy({ top: el.getBoundingClientRect().top - at, behavior: 'instant' });
};

// The choice of a shell stands again wherever it changes something. The first one, #shell, is what
// the stylesheet reads, so the others pass their choice on to it.
const shell = document.querySelector('#shell'), shells = [shell];
document.querySelectorAll('[data-shell-choice]').forEach((spot, i) => {
  const copy = shell.cloneNode(true);
  copy.removeAttribute('id');
  copy.querySelectorAll('input').forEach((it) => { it.name = `shell-${i}`; });
  spot.append(copy);
  shells.push(copy);
});
const pick = (from) => {
  const { value } = from.querySelector(':checked');
  hold(from, () => shells.forEach((it) => { it.querySelector(`[value="${value}"]`).checked = true; }));
};
shells.forEach((it) => it.addEventListener('change', () => pick(it)));
pick(shell); // the browser may have kept a choice from before a reload

// Opening a question closes the one that was open, which may be long and above it.
document.querySelectorAll('details[name] > summary').forEach((summary) => summary.addEventListener('click', (e) => {
  e.preventDefault();
  hold(summary, () => summary.parentElement.toggleAttribute('open'));
}));

// Nothing can be installed from a phone, so it can send the page on.
const share = document.querySelector('[data-share]');
if (navigator.share && matchMedia('(pointer: coarse)').matches) {
  share.hidden = false;
  share.addEventListener('click', () => navigator.share({ title: document.title, url: `${location.origin}${location.pathname}#install` }).catch(() => {}));
}

// The bar's way back up shows only when there is somewhere to go.
new IntersectionObserver(([hero]) => document.documentElement.classList.toggle("at-top", hero.isIntersecting))
  .observe(document.querySelector("h1"));
