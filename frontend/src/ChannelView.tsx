import { FormEvent, useEffect, useRef, useState } from 'react'
import { api, Channel, merge, Message } from './api'

type Props = {
  channel: Channel
  user: string
  isMember: boolean
  onMembersChanged: () => void
}

export default function ChannelView({ channel, user, isMember, onMembersChanged }: Props) {
  const [messages, setMessages] = useState<Message[]>([])
  const [text, setText] = useState('')
  const [error, setError] = useState('')
  const [sending, setSending] = useState(false)
  const [connected, setConnected] = useState(false)
  const [cut, setCut] = useState(false)
  const cutting = useRef(false)
  const bottom = useRef<HTMLDivElement>(null)

  useEffect(() => {
    if (cut) return
    let closed = false
    let retry: number | undefined
    let socket: WebSocket
    const connect = () => {
      const scheme = location.protocol === 'https:' ? 'wss' : 'ws'
      const query = new URLSearchParams({ channel_id: channel.id, user })
      socket = new WebSocket(`${scheme}://${location.host}/ws?${query}`)
      socket.onmessage = (ev) => {
        const event = JSON.parse(ev.data)
        if (event.type === 'ready') {
          // Ya estamos suscriptos: pedimos el historial para tapar lo que haya
          // pasado mientras no había conexión.
          setConnected(true)
          api.messages(channel.id).then(
            (history) => setMessages((m) => merge(m, history)),
            (e) => setError(e.message),
          )
        } else if (event.type === 'message') {
          setMessages((m) => merge(m, [event.message]))
        } else if (event.type === 'presence') {
          onMembersChanged()
        }
      }
      socket.onclose = () => {
        setConnected(false)
        if (!closed && !cutting.current) retry = window.setTimeout(connect, 1000)
      }
    }
    connect()
    return () => {
      closed = true
      clearTimeout(retry)
      socket.close()
    }
  }, [channel.id, user, cut])

  // Con llaves a propósito: en Chrome nuevo scrollIntoView devuelve una promesa,
  // y React tomaría lo que devuelva el efecto como función de limpieza.
  useEffect(() => {
    bottom.current?.scrollIntoView({ block: 'end' })
  }, [messages.length])

  async function simulateCut() {
    // Primero corta el servidor: si cerráramos nosotros, sería una salida prolija
    // y se borraría la presencia.
    cutting.current = true
    try {
      await api.cut(user)
      setCut(true)
    } catch (e) {
      cutting.current = false
      setError((e as Error).message)
    }
  }

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!text.trim() || sending) return
    setSending(true)
    setError('')
    try {
      const message = await api.send(channel.id, user, text)
      setMessages((m) => merge(m, [message]))
      setText('')
    } catch (err) {
      setError((err as Error).message)
    } finally {
      setSending(false)
    }
  }

  async function join() {
    try {
      await api.join(channel.id, user)
      setError('')
      onMembersChanged()
    } catch (e) {
      setError((e as Error).message)
    }
  }

  return (
    <section className="flex min-h-0 flex-1 flex-col" aria-label={`Canal ${channel.name}`}>
      <div className="flex items-center justify-between gap-2 border-b border-slate-200 px-4 py-2">
        <h2 className="font-semibold"># {channel.name}</h2>
        <div className="flex items-center gap-3 text-sm">
          <span role="status" className={connected ? 'text-emerald-700' : 'text-amber-700'}>
            {connected ? 'En vivo' : cut ? 'Sin conexión (corte simulado)' : 'Conectando…'}
          </span>
          {cut ? (
            <button
              className="rounded border border-slate-300 px-2 py-1 hover:bg-slate-100"
              onClick={() => {
                cutting.current = false
                setCut(false)
              }}
            >
              Reconectar
            </button>
          ) : (
            <button
              className="rounded border border-slate-300 px-2 py-1 hover:bg-slate-100 disabled:opacity-50"
              onClick={simulateCut}
              disabled={!connected}
              title="Corta la conexión sin avisar: seguís online hasta que vence el TTL"
            >
              Simular corte
            </button>
          )}
        </div>
      </div>

      <ol className="flex-1 space-y-3 overflow-y-auto p-4" aria-live="polite">
        {messages.length === 0 && <li className="text-sm text-slate-500">Todavía no hay mensajes.</li>}
        {messages.map((m) => (
          <li key={m.id}>
            <span className="font-semibold">{m.user}</span>{' '}
            <time className="text-xs text-slate-500" dateTime={m.created_at}>
              {new Date(m.created_at).toLocaleString('es-AR', { dateStyle: 'short', timeStyle: 'short' })}
            </time>
            <p className="whitespace-pre-wrap break-words">{m.text}</p>
          </li>
        ))}
        <div ref={bottom} />
      </ol>

      <div className="border-t border-slate-200 p-4">
        {!isMember && (
          <p className="mb-2 flex items-center gap-2 text-sm text-slate-600">
            Podés leer, pero para escribir tenés que unirte.
            <button className="rounded bg-emerald-700 px-3 py-1 text-white hover:bg-emerald-800" onClick={join}>
              Unirme
            </button>
          </p>
        )}
        {error && (
          <p role="alert" className="mb-2 text-sm text-red-700">
            {error}
          </p>
        )}
        <form className="flex gap-2" onSubmit={submit}>
          <input
            className="min-w-0 flex-1 rounded border border-slate-300 px-3 py-2"
            aria-label="Mensaje"
            placeholder={`Mensaje para #${channel.name}`}
            maxLength={4000}
            value={text}
            onChange={(e) => setText(e.target.value)}
          />
          <button className="rounded bg-slate-900 px-4 py-2 text-white disabled:opacity-50" disabled={sending || !text.trim()}>
            Enviar
          </button>
        </form>
      </div>
    </section>
  )
}
