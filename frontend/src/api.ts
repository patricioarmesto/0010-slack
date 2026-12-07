export type Channel = { id: string; name: string }
export type Message = { id: string; channel_id: string; user: string; text: string; created_at: string }
export type SearchHit = { date: string; message_id: string; channel_id: string; user: string; text: string }
export type Count = { channel_id: string; count: number }

async function request<T>(path: string, body?: object): Promise<T> {
  const res = await fetch(path, body && { method: 'POST', body: JSON.stringify(body) })
  const text = await res.text()
  if (!res.ok) {
    // La API manda {error}; los demás endpoints, texto plano.
    let message = text
    try {
      message = JSON.parse(text).error ?? text
    } catch {
      /* no era JSON */
    }
    throw new Error(message || `error ${res.status}`)
  }
  return JSON.parse(text) as T
}

export const api = {
  channels: () => request<Channel[]>('/channels'),
  createChannel: (name: string, created_by: string) => request<Channel>('/channels', { name, created_by }),
  members: (id: string) => request<string[]>(`/channels/${id}/members`),
  join: (id: string, user: string) => request(`/channels/${id}/members`, { user }),
  messages: (id: string) => request<Message[]>(`/channels/${id}/messages`),
  send: (id: string, user: string, text: string) => request<Message>(`/channels/${id}/messages`, { user, text }),
  presence: () => request<{ online: string[] }>('/api/presence'),
  search: (q: string) => request<SearchHit[]>(`/api/search?q=${encodeURIComponent(q)}`),
  stats: () => request<Count[]>('/api/stats?by-channel'),
  cut: (user: string) => request('/simulate/cut', { user }),
}

// Junta sin repetir: el mismo mensaje puede llegar por el POST, por el WebSocket
// y por el historial (y Kafka puede reentregarlo).
export function merge(current: Message[], incoming: Message[]) {
  const byId = new Map(current.map((m) => [m.id, m]))
  for (const m of incoming) byId.set(m.id, m)
  return [...byId.values()].sort((a, b) => Date.parse(a.created_at) - Date.parse(b.created_at))
}
