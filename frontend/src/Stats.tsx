import { Bar, BarChart, ResponsiveContainer, Tooltip, XAxis, YAxis } from 'recharts'
import { api, Channel, Count } from './api'
import { usePoll } from './usePoll'

// Estos números salen de ClickHouse: llegan unos segundos después que el chat.
export default function Stats({ channels }: { channels: Channel[] }) {
  const [counts] = usePoll<Count[]>(api.stats, [], [])
  const data = counts.map((c) => ({ name: channels.find((ch) => ch.id === c.channel_id)?.name ?? '?', count: c.count }))

  return (
    <figure className="p-4">
      <figcaption className="mb-2 text-sm font-semibold">Mensajes por canal</figcaption>
      {data.length === 0 ? (
        <p className="text-sm text-slate-500">Todavía no hay datos.</p>
      ) : (
        <ResponsiveContainer width="100%" height={Math.max(80, data.length * 32 + 16)}>
          <BarChart data={data} layout="vertical" accessibilityLayer>
            <XAxis type="number" hide allowDecimals={false} />
            <YAxis type="category" dataKey="name" width={90} axisLine={false} tickLine={false} fontSize={12} />
            <Tooltip cursor={{ fill: '#f1f5f9' }} />
            <Bar dataKey="count" name="mensajes" fill="#2a78d6" radius={[0, 4, 4, 0]} maxBarSize={20} isAnimationActive={false} />
          </BarChart>
        </ResponsiveContainer>
      )}
    </figure>
  )
}
