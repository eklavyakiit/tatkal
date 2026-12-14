const base = (import.meta.env.VITE_API_BASE_URL ?? '').replace(/\/$/, '');

export class ApiError extends Error {
  constructor(message, status, requestId) {
    super(message);
    this.status = status;
    this.requestId = requestId;
  }
}

export async function api(path, { method = 'GET', token, body, key, signal } = {}) {
  const headers = { Accept: 'application/json' };
  if (token) headers.Authorization = 'Bearer ' + token;
  if (key) headers['Idempotency-Key'] = key;
  if (body !== undefined) headers['Content-Type'] = 'application/json';
  let response;
  try {
    response = await fetch(base + '/api/v1' + path, {
      method, headers, body: body === undefined ? undefined : JSON.stringify(body), signal,
      cache: 'no-store',
    });
  } catch (error) {
    if (error.name === 'AbortError') throw error;
    throw new ApiError('Could not reach the booking server. Check that the Go API is running.');
  }
  const requestId = response.headers.get('X-Request-ID');
  const data = await response.json().catch(() => null);
  if (!response.ok) throw new ApiError(data?.error || 'The booking server returned an error.', response.status, requestId);
  if (data === null) throw new ApiError('The booking server returned an invalid response.', response.status, requestId);
  return data;
}

export function readSession(key) {
  try { return JSON.parse(sessionStorage.getItem(key)); } catch { return null; }
}

export function writeSession(key, value) {
  try {
    if (value === null) sessionStorage.removeItem(key);
    else sessionStorage.setItem(key, JSON.stringify(value));
  } catch { /* the app can still run without browser storage */ }
}

export function kolkataToday() {
  const parts = new Intl.DateTimeFormat('en', {
    timeZone: 'Asia/Kolkata', year: 'numeric', month: '2-digit', day: '2-digit',
  }).formatToParts();
  const get = (type) => parts.find((part) => part.type === type).value;
  return [get('year'), get('month'), get('day')].join('-');
}

export function displayDate(date) {
  return new Intl.DateTimeFormat('en-IN', {
    dateStyle: 'medium', timeZone: 'Asia/Kolkata',
  }).format(new Date(date + 'T00:00:00+05:30'));
}

export function displayTime(value) {
  return new Intl.DateTimeFormat('en-IN', {
    dateStyle: 'medium', timeStyle: 'short', timeZone: 'Asia/Kolkata',
  }).format(new Date(value)) + ' IST';
}

export const stations = { DELHI: 'Delhi', PATNA: 'Patna' };
export const classes = { SL: 'Sleeper', '3A': 'AC 3 Tier', '2A': 'AC 2 Tier', '1A': 'First AC' };
