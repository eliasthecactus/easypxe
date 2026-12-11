// Live events from /api/events/stream (server-sent events).
export function openStream(onEvent) {
  let es
  let closed = false
  let retry
  const connect = () => {
    es = new EventSource('/api/events/stream')
    es.onmessage = (m) => {
      try {
        onEvent(JSON.parse(m.data))
      } catch {
        /* ignore malformed */
      }
    }
    es.onerror = () => {
      es.close()
      if (!closed) retry = setTimeout(connect, 3000)
    }
  }
  connect()
  return () => {
    closed = true
    clearTimeout(retry)
    es?.close()
  }
}
