import { useEffect, useState } from 'react'

// Para listas que pueden esperar unos segundos (canales, miembros, presencia,
// stats) alcanza con volver a preguntar. Los mensajes no: van por WebSocket.
// La presencia además necesita esto, porque cuando un TTL vence nadie avisa.
export function usePoll<T>(load: () => Promise<T>, initial: T, deps: unknown[], ms = 5000) {
  const [data, setData] = useState(initial)
  const [version, setVersion] = useState(0)
  useEffect(() => {
    let alive = true
    const run = () =>
      load().then(
        (d) => alive && setData(d),
        (e) => console.warn(e), // se reintenta en la próxima vuelta
      )
    run()
    const timer = setInterval(run, ms)
    return () => {
      alive = false
      clearInterval(timer)
    }
  }, [...deps, version])
  return [data, () => setVersion((v) => v + 1)] as const
}
