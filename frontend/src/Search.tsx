import { FormEvent, useState } from 'react'
import { api, Channel, SearchHit } from './api'

export default function Search({ channels, onOpen }: { channels: Channel[]; onOpen: (id: string) => void }) {
  const [q, setQ] = useState('')
  const [hits, setHits] = useState<SearchHit[] | null>(null)
  const [error, setError] = useState('')

  async function submit(e: FormEvent) {
    e.preventDefault()
    if (!q.trim()) return
    setError('')
    try {
      setHits(await api.search(q))
    } catch (err) {
      setError((err as Error).message)
    }
  }

  return (
    <div className="border-b border-slate-200 px-4 py-2">
      <form className="flex gap-2" role="search" onSubmit={submit}>
        <input
          type="search"
          className="min-w-0 flex-1 rounded border border-slate-300 px-3 py-1.5 text-sm"
          aria-label="Buscar en todos los canales"
          placeholder="Buscar en todos los canales"
          maxLength={100}
          value={q}
          onChange={(e) => {
            setQ(e.target.value)
            setHits(null)
          }}
        />
        <button className="rounded border border-slate-300 px-3 py-1.5 text-sm hover:bg-slate-100">Buscar</button>
      </form>
      {error && (
        <p role="alert" className="mt-2 text-sm text-red-700">
          {error}
        </p>
      )}
      {hits && (
        <ul className="mt-2 max-h-56 overflow-y-auto text-sm">
          {hits.length === 0 && <li className="text-slate-500">Sin resultados. La copia para búsqueda tarda un par de segundos.</li>}
          {hits.map((h) => (
            <li key={h.message_id}>
              <button
                className="w-full rounded px-2 py-1 text-left hover:bg-slate-100"
                onClick={() => {
                  onOpen(h.channel_id)
                  setHits(null)
                }}
              >
                <span className="text-slate-500">#{channels.find((c) => c.id === h.channel_id)?.name ?? '?'}</span>{' '}
                <span className="font-semibold">{h.user}</span>: {h.text}
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
