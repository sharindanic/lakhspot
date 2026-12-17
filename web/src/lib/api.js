// Same-origin API client. Every request goes to the Go server on the Mac.
async function call(method, path, body) {
  const opts = { method, credentials: 'same-origin', headers: {} };
  if (body instanceof FormData) {
    opts.body = body;
  } else if (body !== undefined) {
    opts.headers['Content-Type'] = 'application/json';
    opts.body = JSON.stringify(body);
  }
  let res;
  try {
    res = await fetch(path, opts);
  } catch {
    throw new Error('Cannot reach the Mac. Check you are on the same Wi-Fi.');
  }
  let data = null;
  try {
    data = await res.json();
  } catch {
    /* non-JSON error body */
  }
  if (!res.ok) {
    const err = new Error((data && data.error) || `Request failed (${res.status}).`);
    err.status = res.status;
    throw err;
  }
  return data;
}

export const api = {
  me: () => call('GET', '/api/me'),
  health: () => call('GET', '/api/health'),
  catalogue: () => call('GET', '/api/catalogue'),
  setNickname: (nickname) => call('POST', '/api/me/nickname', { nickname }),
  signup: (email, password, nickname) => call('POST', '/api/auth/signup', { email, password, nickname }),
  login: (email, password) => call('POST', '/api/auth/login', { email, password }),
  logout: () => call('POST', '/api/auth/logout', {}),
  price: (q) => {
    const p = new URLSearchParams();
    for (const [k, v] of Object.entries(q)) if (v !== null && v !== undefined && v !== '') p.set(k, v);
    return call('GET', '/api/price?' + p.toString());
  },
  scan: (blob, maskMode) => {
    const f = new FormData();
    f.set('reviewed', 'true');
    f.set('maskMode', maskMode);
    f.set('image', blob, 'scan.jpg');
    return call('POST', '/api/scan', f);
  },
  save: (payload) => call('POST', '/api/garage', payload),
  garage: () => call('GET', '/api/garage'),
  leaderboard: () => call('GET', '/api/leaderboard'),
  join: () => call('GET', '/api/join'),
};
