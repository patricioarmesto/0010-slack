import { FormEvent, useState } from 'react'
import { api, Channel } from './api'
import ChannelView from './ChannelView'
import Search from './Search'
import Stats from './Stats'
import { usePoll } from './usePoll'

// El nombre se guarda por pestaña (sessionStorage): así dos pestañas pueden ser
// dos personas. No hay login, queda fuera de alcance a propósito.
export default function App() {
  const [user, setUser] = useState(() => sessionStorage.getItem('user') ?? '')
  if (user) return <Workspace user={user} />
  return (
    <main className="flex min-h-screen items-center justify-center p-4">
      <form
        className="w-full max-w-sm rounded-lg border border-slate-200 bg-white p-6"
        onSubmit={(e) => {
          e.preventDefault()
          const name = String(new FormData(e.currentTarget).get('name')).trim()
          if (!name) return
          sessionStorage.setItem('user', name)
          setUser(name)
        }}
      >
        <h1 className="mb-4 text-lg font-semibold">¿Cómo funciona Slack?</h1>
        <label className="mb-1 block text-sm" htmlFor="name">
          Tu nombre
        </label>
        <input id="name" name="name" maxLength={40} required autoFocus className="mb-4 w-full rounded border border-slate-300 px-3 py-2" />
        <button className="w-full rounded bg-slate-900 py-2 text-white">Entrar</button>
      </form>
    </main>
  )
}

function Workspace({ user }: { user: string }) {
  const [channels, reloadChannels] = usePoll<Channel[]>(api.channels, [], [])
  const [selected, setSelected] = useState('')
  const [name, setName] = useState('')
  const [error, setError] = useState('')
  const channel = channels.find((c) => c.id === selected) ?? channels[0]

  // Se guarda de qué canal son los miembros: al cambiar de canal no queremos
  // mostrar por un instante los del anterior.
  const [people, reloadPeople] = usePoll(
    async () => {
      const [members, presence] = await Promise.all([channel ? api.members(channel.id) : [], api.presence()])
      return { channelId: channel?.id, members, online: presence.online }
    },
    { channelId: undefined as string | undefined, members: [] as string[], online: [] as string[] },
    [channel?.id],
  )
  const loaded = people.channelId === channel?.id
  const members = loaded ? people.members : []

  async function create(e: FormEvent) {
    e.preventDefault()
    // La API exige minúsculas y sin espacios; acá lo acomodamos para no retar.
    const clean = name.trim().toLowerCase().replace(/\s+/g, '-')
    if (!clean) return
    try {
      const created = await api.createChannel(clean, user)
      setName('')
      setError('')
      setSelected(created.id)
      reloadChannels()
    } catch (err) {
      setError((err as Error).message)
    }
  }

  return (
    <div className="flex h-screen flex-col md:flex-row">
      <aside className="flex max-h-[40vh] shrink-0 flex-col gap-4 overflow-y-auto bg-slate-900 p-4 text-slate-100 md:max-h-none md:w-60">
        <p className="text-sm">
          Sos <strong>{user}</strong>
        </p>
        <nav aria-label="Canales">
          <h2 className="mb-1 text-xs font-semibold uppercase text-slate-400">Canales</h2>
          <ul>
            {channels.map((c) => (
              <li key={c.id}>
                <button
                  className={`w-full rounded px-2 py-1 text-left ${c.id === channel?.id ? 'bg-slate-700' : 'hover:bg-slate-800'}`}
                  aria-current={c.id === channel?.id ? 'page' : undefined}
                  onClick={() => setSelected(c.id)}
                >
                  # {c.name}
                </button>
              </li>
            ))}
          </ul>
          <form className="mt-2 flex gap-1" onSubmit={create}>
            <input
              className="min-w-0 flex-1 rounded bg-slate-800 px-2 py-1 text-sm"
              aria-label="Nombre del canal nuevo"
              placeholder="canal-nuevo"
              maxLength={80}
              value={name}
              onChange={(e) => setName(e.target.value)}
            />
            <button className="rounded bg-slate-700 px-2 py-1 text-sm hover:bg-slate-600">Crear canal</button>
          </form>
          {error && (
            <p role="alert" className="mt-1 text-sm text-red-300">
              {error}
            </p>
          )}
        </nav>
        {channel && (
          <div>
            <h2 className="mb-1 text-xs font-semibold uppercase text-slate-400">Miembros</h2>
            <ul className="text-sm">
              {members.map((m) => {
                const online = people.online.includes(m)
                return (
                  <li key={m} className="flex items-center gap-2 py-0.5">
                    <span aria-hidden className={`h-2 w-2 rounded-full ${online ? 'bg-emerald-400' : 'bg-slate-600'}`} />
                    <span className="flex-1 truncate">{m}</span>
                    <span className="text-xs text-slate-400">{online ? 'online' : 'offline'}</span>
                  </li>
                )
              })}
            </ul>
          </div>
        )}
      </aside>

      <main className="flex min-h-0 min-w-0 flex-1 flex-col bg-white">
        <Search channels={channels} onOpen={setSelected} />
        {channel ? (
          <ChannelView
            key={channel.id}
            channel={channel}
            user={user}
            isMember={!loaded || members.includes(user)}
            onMembersChanged={reloadPeople}
          />
        ) : (
          <p className="p-4 text-slate-500">Creá el primer canal para empezar.</p>
        )}
      </main>

      <aside className="hidden w-64 shrink-0 border-l border-slate-200 lg:block" aria-label="Actividad">
        <Stats channels={channels} />
      </aside>
    </div>
  )
}
