/** Resolve untrusted navigation only within the current origin. */
export function safeNext(value, origin) {
  if (typeof value !== 'string' || !value.startsWith('/')) return '/'
  try {
    const url = new URL(value, origin)
    const path = url.pathname + url.search + url.hash
    // '/.//site' rút gọn thành '//site': cùng origin lúc kiểm, nhưng gán vào location thì sang trang khác
    return url.origin === new URL(origin).origin && !path.startsWith('//') ? path : '/'
  } catch {
    return '/'
  }
}
