// Sri Lankan car prices are quoted in lakh (1 lakh = 100,000 rupees).
export function lakh(lkr) {
  if (lkr === null || lkr === undefined) return '';
  const v = lkr / 100000;
  const [whole, frac] = v.toFixed(1).split('.');
  return whole.replace(/\B(?=(\d{3})+(?!\d))/g, ',') + (frac === '0' ? '' : '.' + frac);
}

const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];

export function day(iso) {
  const m = /^(\d{4})-(\d{2})-(\d{2})/.exec(iso || '');
  if (!m) return 'unknown date';
  return `${Number(m[3])} ${MONTHS[Number(m[2]) - 1]} ${m[1]}`;
}

export const CONDITIONS = [
  { id: '', label: 'Largest group in the data' },
  { id: 'used', label: 'Registered, used' },
  { id: 'reconditioned', label: 'Reconditioned' },
  { id: 'unregistered_new', label: 'Unregistered / new' },
  { id: 'brand_new', label: 'Brand new' },
  { id: 'unknown', label: 'Condition not stated in ad' },
];

export function conditionLabel(id) {
  if (id === 'unknown') return 'condition not stated in the ads';
  const c = CONDITIONS.find((x) => x.id === id && x.id !== '');
  return c ? c.label.toLowerCase() : 'condition not stated in the ads';
}

export function yearSpan(e) {
  if (e.yearFrom == null) return '';
  return e.yearFrom === e.yearTo ? String(e.yearFrom) : `${e.yearFrom}–${e.yearTo}`;
}

export function requestId() {
  const b = new Uint8Array(12);
  crypto.getRandomValues(b);
  return 'r-' + Array.from(b, (x) => x.toString(16).padStart(2, '0')).join('');
}

const RARITY = { common: ['Common', 1], uncommon: ['Uncommon', 2], rare: ['Rare', 3], exotic: ['Exotic', 5] };
export const rarityLabel = (r) => (RARITY[r] ?? RARITY.common)[0];
export const rarityPoints = (r) => (RARITY[r] ?? RARITY.common)[1];
