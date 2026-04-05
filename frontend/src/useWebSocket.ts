import { useState, useEffect, useCallback, useRef } from 'react'

export interface WSMessage {
  type: 'stats' | 'connect' | 'disconnect' | 'heartbeat'
  timestamp: string
  data?: unknown
  username?: string
  reason?: string
  session?: unknown
}

export function useWebSocket(onMessage: (msg: WSMessage) => void) {
  const [connected, setConnected] = useState(false)
  const wsRef = useRef<WebSocket | null>(null)
  const onMsgRef = useRef(onMessage)
  onMsgRef.current = onMessage

  const connect = useCallback(() => {
    const proto = location.protocol === 'https:' ? 'wss' : 'ws'
    let url = `${proto}://${location.host}/api/v1/stream`

    try {
      const authStr = localStorage.getItem('auth')
      if (authStr) {
        const auth = JSON.parse(authStr)
        if (auth && auth.token) {
          url += `?token=${auth.token}`
        }
      }
    } catch (e) {}

    const ws = new WebSocket(url)
    wsRef.current = ws

    ws.onopen = () => {
      setConnected(true)
      console.log('[ws] connected')
    }
    ws.onmessage = (evt) => {
      try {
        const msg: WSMessage = JSON.parse(evt.data)
        onMsgRef.current(msg)
      } catch { /* ignore */ }
    }
    ws.onclose = () => {
      setConnected(false)
      console.log('[ws] disconnected — reconnecting in 3s')
      setTimeout(connect, 3000)
    }
    ws.onerror = () => ws.close()
  }, [])

  useEffect(() => {
    connect()
    return () => {
      wsRef.current?.close()
    }
  }, [connect])

  return connected
}
