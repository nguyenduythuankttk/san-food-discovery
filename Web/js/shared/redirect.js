/** Resolve untrusted navigation only within the current origin. */
export function safeNext(value, origin) {
  if (typeof value !== 'string' || !value.startsWith('/')) return '/'
  try {
    const url = new URL(value, origin)
    return url.origin === new URL(origin).origin ? url.pathname + url.search + url.hash : '/'
  } catch {
    return '/'
  }
}
