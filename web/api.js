// Sunucuya giden fetch çağrıları için ince sarmalayıcılar.

export class HttpError extends Error {
  constructor(status) {
    super(`HTTP ${status}`);
    this.status = status;
  }
}

export async function getJSON(url) {
  const res = await fetch(url);
  if (!res.ok) throw new HttpError(res.status);
  return res.json();
}

export async function sendJSON(method, url, body) {
  const res = await fetch(url, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  });
  if (!res.ok) throw new HttpError(res.status);
  const text = await res.text();
  return text ? JSON.parse(text) : null;
}
