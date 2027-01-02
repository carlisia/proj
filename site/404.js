// The theme that the visitor picked on the main page, or else the system's.
let theme;
try { theme = localStorage.getItem('theme'); } catch {}
theme ??= matchMedia('(prefers-color-scheme: light)').matches ? 'light' : 'dark';
document.documentElement.setAttribute('saved-theme', theme);
document.querySelector('meta[name="theme-color"]').content = theme === 'dark' ? '#1a1a1d' : '#ffffff';

// The address that the visitor tried takes the place of "this-page".
addEventListener('DOMContentLoaded', () => {
  let path = location.pathname.replace(/^\/+|\/+$/g, '');
  try { path = decodeURIComponent(path); } catch {}
  if (path === '' || /^404(\.html)?$/.test(path)) return;
  for (const name of document.querySelectorAll('.missing-page')) name.textContent = path;
});
