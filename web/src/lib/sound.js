// Original interface sounds and a looping synth track, all generated in the
// browser with Web Audio. No audio files, nothing downloaded, nothing copied
// from any game or console. Audio starts only after the player's first tap.

const KEY = 'lakhspot-prefs';
const defaults = { theme: 'sunset', sfx: true, music: true };

export const prefs = (() => {
  try {
    return { ...defaults, ...JSON.parse(localStorage.getItem(KEY) || '{}') };
  } catch {
    return { ...defaults };
  }
})();

export function setPref(k, v) {
  prefs[k] = v;
  try {
    localStorage.setItem(KEY, JSON.stringify(prefs));
  } catch {
    /* private mode: keep for this visit only */
  }
  if (k === 'theme') applyTheme();
  if (k === 'music') (v ? startMusic() : stopMusic());
}

export function applyTheme() {
  document.documentElement.dataset.theme = prefs.theme;
  document.querySelector('meta[name="theme-color"]')?.setAttribute('content', prefs.theme === 'sunset' ? '#12062b' : '#000000');
}

let ctx = null;
let master = null;
let musicBus = null;

function audio() {
  const AC = window.AudioContext || window.webkitAudioContext;
  if (!AC) return null;
  if (!ctx) {
    ctx = new AC();
    master = ctx.createDynamicsCompressor();
    master.connect(ctx.destination);
    musicBus = ctx.createGain();
    musicBus.gain.value = 0;
    musicBus.connect(master);
  }
  if (ctx.state === 'suspended') ctx.resume().catch(() => {});
  return ctx;
}

// One enveloped oscillator note.
function note(dest, { f, f2, t = 0, len = 0.12, type = 'sine', vol = 0.2, attack = 0.004 }) {
  const at = ctx.currentTime + t;
  const o = ctx.createOscillator();
  const g = ctx.createGain();
  o.type = type;
  o.frequency.setValueAtTime(f, at);
  if (f2) o.frequency.exponentialRampToValueAtTime(f2, at + len);
  g.gain.setValueAtTime(0.0001, at);
  g.gain.exponentialRampToValueAtTime(vol, at + attack);
  g.gain.exponentialRampToValueAtTime(0.0001, at + len);
  o.connect(g).connect(dest);
  o.start(at);
  o.stop(at + len + 0.02);
}

const SFX = {
  // soft glassy tick for any button
  tap: () => [{ f: 1320, f2: 1760, len: 0.07, type: 'sine', vol: 0.16 }, { f: 660, len: 0.05, type: 'triangle', vol: 0.06 }],
  // lower slide for the tab bar
  nav: () => [{ f: 520, f2: 780, len: 0.1, type: 'triangle', vol: 0.16 }],
  // rising two-note "accept"
  confirm: () => [{ f: 660, len: 0.1, type: 'triangle', vol: 0.18 }, { f: 990, t: 0.08, len: 0.18, type: 'sine', vol: 0.2 }],
  // falling "back / cancel"
  back: () => [{ f: 700, f2: 420, len: 0.14, type: 'triangle', vol: 0.15 }],
  // camera shutter-ish click
  shutter: () => [{ f: 2400, f2: 300, len: 0.06, type: 'square', vol: 0.1 }, { f: 180, t: 0.05, len: 0.08, type: 'sine', vol: 0.18 }],
  // price reveal sweep
  reveal: () => [{ f: 330, f2: 1320, len: 0.35, type: 'sawtooth', vol: 0.06 }, { f: 1320, t: 0.3, len: 0.4, type: 'sine', vol: 0.18 }, { f: 1980, t: 0.34, len: 0.4, type: 'sine', vol: 0.08 }],
  // saved: major arpeggio
  success: () => [523, 659, 784, 1047].map((f, i) => ({ f, t: i * 0.08, len: 0.3, type: 'triangle', vol: 0.18 })),
  // badge: sparkle on top of the arpeggio
  badge: () => [784, 988, 1175, 1568, 1976, 2349].map((f, i) => ({ f, t: i * 0.07, len: 0.45, type: 'sine', vol: 0.15 })),
  error: () => [{ f: 200, f2: 120, len: 0.25, type: 'sawtooth', vol: 0.12 }],
};

export function play(name) {
  if (!prefs.sfx || !SFX[name] || !audio()) return;
  for (const n of SFX[name]()) note(master, n);
}

// ---- music: a slow four-chord synth loop (Am, F, C, G), written for this app ----

const BPM = 96;
const STEP = 60 / BPM / 4; // sixteenth note
const CHORDS = [
  { bass: 55.0, tones: [220.0, 261.63, 329.63] }, // Am
  { bass: 43.65, tones: [174.61, 220.0, 261.63] }, // F
  { bass: 65.41, tones: [196.0, 261.63, 329.63] }, // C
  { bass: 49.0, tones: [196.0, 246.94, 293.66] }, // G
];
const ARP = [0, 1, 2, 1, 0, 2, 1, 2];
let timer = null;
let step = 0;
let nextAt = 0;
let filter = null;

function drum(at, kind) {
  if (kind === 'kick') {
    const o = ctx.createOscillator();
    const g = ctx.createGain();
    o.frequency.setValueAtTime(140, at);
    o.frequency.exponentialRampToValueAtTime(42, at + 0.14);
    g.gain.setValueAtTime(0.5, at);
    g.gain.exponentialRampToValueAtTime(0.0001, at + 0.2);
    o.connect(g).connect(musicBus);
    o.start(at);
    o.stop(at + 0.22);
    return;
  }
  const len = kind === 'snare' ? 0.16 : 0.04;
  const buf = ctx.createBuffer(1, Math.ceil(ctx.sampleRate * len), ctx.sampleRate);
  const d = buf.getChannelData(0);
  for (let i = 0; i < d.length; i++) d[i] = (Math.random() * 2 - 1) * (1 - i / d.length);
  const s = ctx.createBufferSource();
  const hp = ctx.createBiquadFilter();
  const g = ctx.createGain();
  s.buffer = buf;
  hp.type = 'highpass';
  hp.frequency.value = kind === 'snare' ? 1500 : 7000;
  g.gain.value = kind === 'snare' ? 0.22 : 0.07;
  s.connect(hp).connect(g).connect(musicBus);
  s.start(at);
}

function schedule() {
  while (nextAt < ctx.currentTime + 0.25) {
    const bar = Math.floor(step / 16) % CHORDS.length;
    const s = step % 16;
    const c = CHORDS[bar];
    const t = nextAt - ctx.currentTime;
    if (s === 0) for (const f of c.tones) note(filter, { f, t, len: STEP * 16, type: 'sawtooth', vol: 0.035, attack: 0.4 });
    if (s % 2 === 0) note(filter, { f: c.bass * (s % 8 === 6 ? 2 : 1), t, len: STEP * 1.8, type: 'sawtooth', vol: 0.16, attack: 0.01 });
    if (s % 2 === 0) note(musicBus, { f: c.tones[ARP[(s / 2) % 8]] * 2, t, len: STEP * 1.6, type: 'triangle', vol: 0.05 });
    if (s % 4 === 0) drum(nextAt, 'kick');
    if (s === 4 || s === 12) drum(nextAt, 'snare');
    if (s % 2 === 1) drum(nextAt, 'hat');
    nextAt += STEP;
    step++;
  }
}

export function startMusic() {
  if (!prefs.music || timer || !audio()) return;
  if (!filter) {
    filter = ctx.createBiquadFilter();
    filter.type = 'lowpass';
    filter.frequency.value = 900;
    filter.connect(musicBus);
  }
  step = 0;
  nextAt = ctx.currentTime + 0.1;
  musicBus.gain.cancelScheduledValues(ctx.currentTime);
  musicBus.gain.setTargetAtTime(0.5, ctx.currentTime, 0.6);
  timer = setInterval(schedule, 80);
}

export function stopMusic() {
  if (timer) clearInterval(timer);
  timer = null;
  if (ctx) musicBus.gain.setTargetAtTime(0, ctx.currentTime, 0.15);
}

// Wire everything to the page: a sound for every tap, music after the first
// one, silence while the page is in the background.
export function initSound() {
  applyTheme();
  const kindOf = (el) => {
    const b = el.closest('button, .btn, summary, label.confirm');
    if (!b || b.disabled) return '';
    if (b.dataset.sound) return b.dataset.sound;
    if (b.closest('.nav')) return 'nav';
    if (b.classList.contains('primary')) return 'confirm';
    if (b.classList.contains('quiet')) return 'back';
    return 'tap';
  };
  document.addEventListener('pointerdown', (e) => {
    const k = kindOf(e.target);
    if (!audio()) return;
    if (prefs.music && !timer) startMusic();
    if (k && k !== 'none') play(k);
  }, true);
  document.addEventListener('change', (e) => e.target.matches?.('select') && play('tap'), true);
  document.addEventListener('visibilitychange', () => {
    if (document.visibilityState === 'hidden') stopMusic();
    else if (prefs.music && ctx) startMusic();
  });
}
