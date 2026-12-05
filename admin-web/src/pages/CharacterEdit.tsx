import { useState, type ReactNode } from 'react'
import { Link, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, LogOut, RotateCcw, Save, Trash2 } from 'lucide-react'
import { api, type CharacterFull } from '../lib/api'
import { useAuth } from '../lib/auth'
import { fmtAgo, fmtNum } from '../lib/format'
import { useCatalog, type Catalog } from '../lib/catalog'
import { Badge, Button, Card, Dialog, Empty, ErrorBox, Field, Loading, ReasonField, Tabs, useToast } from '../components/ui'

// eslint-disable-next-line @typescript-eslint/no-explicit-any
type Data = Record<string, any>
type Update = (fn: (d: Data) => string | void) => void
type TabKey = 'overview' | 'points' | 'json'

const NO_SECT_NAME = 'Vô Môn Phái'
const NATIONS = ['Chưa chọn', 'Tống', 'Kim']

export default function CharacterEditPage() {
  const { cid } = useParams()
  const q = useQuery({ queryKey: ['character', cid], queryFn: () => api.get<CharacterFull>(`/characters/${cid}`) })
  const cat = useCatalog()
  if (q.isLoading || cat.isLoading) return <Loading />
  if (q.error) return <ErrorBox error={q.error} />
  if (cat.error) return <ErrorBox error={cat.error} />
  // key = version: lưu xong / tải lại thì dựng lại bản nháp từ dữ liệu mới.
  return <Editor key={`${q.data!.id}:${q.data!.version}`} ch={q.data!} cat={cat.data!} onReload={() => q.refetch()} />
}

function Editor({ ch, cat, onReload }: { ch: CharacterFull; cat: Catalog; onReload: () => void }) {
  const { can } = useAuth()
  const canEdit = can('characters.write')
  const [tab, setTab] = useState<TabKey>('overview')
  const [draft, setDraft] = useState<Data>(() => structuredClone(ch.data))
  const [name, setName] = useState(ch.name)
  const [saving, setSaving] = useState(false)
  const [kicking, setKicking] = useState(false)
  const dirty = name !== ch.name || JSON.stringify(draft) !== JSON.stringify(ch.data)
  const toast = useToast()
  // Sửa trên bản sao; hàm sửa trả về chuỗi = lỗi (hết chỗ...) -> bỏ thay đổi, báo lỗi.
  const update: Update = (fn) => {
    const n = structuredClone(draft)
    const err = fn(n)
    if (err) return toast(err, 'danger')
    setDraft(n)
  }

  return (
    <>
      <Link to={`/accounts/${ch.account_id}`} className="mb-4 inline-flex items-center gap-1.5 text-sm text-muted hover:text-fg">
        <ArrowLeft className="h-4 w-4" /> Tài khoản {ch.username}
      </Link>

      <div className="mb-4 flex flex-wrap items-start justify-between gap-4">
        <div>
          <div className="flex flex-wrap items-center gap-3">
            <h1 className="text-xl font-semibold tracking-tight">{ch.name}</h1>
            {ch.online ? <Badge tone="ok" dot>Đang online</Badge> : <Badge>Offline</Badge>}
            {ch.deleted_at && <Badge tone="danger">Đã xóa</Badge>}
            {ch.reload_pending && <Badge tone="warn">Chờ đá khỏi game</Badge>}
          </div>
          <p className="mt-1 text-sm text-muted">
            #{ch.id} · {ch.server} · Ô {ch.slot + 1} · Cấp {ch.level} · lưu {fmtAgo(ch.updated_at)} (bản {ch.version})
          </p>
        </div>
        <div className="flex flex-wrap gap-2">
          <Button size="sm" icon={<RotateCcw className="h-3.5 w-3.5" />} onClick={onReload} disabled={saving}>
            {dirty ? 'Bỏ thay đổi & tải lại' : 'Tải lại'}
          </Button>
          {canEdit && ch.online && (
            <Button size="sm" icon={<LogOut className="h-3.5 w-3.5" />} onClick={() => setKicking(true)}>Đá khỏi game</Button>
          )}
          {canEdit && (
            <Button size="sm" variant="primary" icon={<Save className="h-3.5 w-3.5" />} disabled={!dirty} onClick={() => setSaving(true)}>
              Lưu thay đổi
            </Button>
          )}
        </div>
      </div>

      {!canEdit && (
        <div className="mb-4 rounded-xl border border-line bg-subtle px-4 py-3 text-sm text-muted">
          Chỉ xem — sửa nhân vật cần quyền Super Admin.
        </div>
      )}
      {canEdit && ch.online && (
        <div className="mb-4 rounded-xl border border-warn/30 bg-warn/5 px-4 py-3 text-sm">
          <span className="font-medium text-warn">Người chơi đang online.</span>{' '}
          <span className="text-muted">
            Lưu xong, người chơi bị đá khỏi game trong vòng ~30 giây (phần chơi chưa lưu bị mất) và vào lại sẽ thấy bản mới.
            Game tự lưu mỗi phút — nếu báo "vừa được game lưu", bấm Tải lại rồi sửa lại. Muốn chắc chắn: bấm "Đá khỏi game" trước khi sửa.
          </span>
        </div>
      )}
      {dirty && (
        <div className="mb-4 rounded-xl border border-accent/30 bg-accent/5 px-4 py-2.5 text-sm text-accent">
          Có thay đổi chưa lưu — bấm "Lưu thay đổi" để ghi vào nhân vật.
        </div>
      )}

      <div className="card overflow-hidden">
        <div className="px-4 pt-1">
          <Tabs
            value={tab}
            onChange={setTab}
            items={[
              { value: 'overview', label: 'Tổng quan' },
              { value: 'points', label: 'Điểm & Kỹ năng' },
              { value: 'json', label: 'JSON' },
            ]}
          />
        </div>
        <fieldset disabled={!canEdit} className="min-w-0">
          {tab === 'overview' && <Overview d={draft} update={update} name={name} setName={setName} cat={cat} />}
          {tab === 'points' && <Points d={draft} update={update} cat={cat} />}
          {tab === 'json' && <JsonTab d={draft} setDraft={setDraft} />}
        </fieldset>
      </div>

      {saving && <SaveDialog ch={ch} name={name} draft={draft} onClose={() => setSaving(false)} />}
      {kicking && <KickDialog ch={ch} onClose={() => setKicking(false)} />}
    </>
  )
}

// ---------------------------------------------------------------- hộp thoại lưu / đá

function SaveDialog({ ch, name, draft, onClose }: { ch: CharacterFull; name: string; draft: Data; onClose: () => void }) {
  const qc = useQueryClient()
  const toast = useToast()
  const [reason, setReason] = useState('')
  const m = useMutation({
    mutationFn: () => api.put<{ version: number; online: boolean }>(`/characters/${ch.id}`, { version: ch.version, name, data: draft, reason }),
    onSuccess: (r) => {
      toast(r.online ? 'Đã lưu — người chơi sẽ bị đá ra để nạp bản mới' : 'Đã lưu nhân vật')
      qc.invalidateQueries({ queryKey: ['character', String(ch.id)] })
      qc.invalidateQueries({ queryKey: ['account', String(ch.account_id)] })
      onClose()
    },
  })
  return (
    <Dialog
      open
      onClose={onClose}
      title="Lưu thay đổi nhân vật"
      desc="Ghi đè dữ liệu nhân vật bằng bản đang sửa. Mọi thay đổi được ghi vào nhật ký."
      footer={
        <>
          <Button onClick={onClose}>Hủy</Button>
          <Button variant="primary" loading={m.isPending} disabled={reason.trim().length < 5} onClick={() => m.mutate()}>Lưu</Button>
        </>
      }
    >
      <ReasonField value={reason} onChange={setReason} />
      {m.error && <div className="mt-3"><ErrorBox error={m.error} /></div>}
    </Dialog>
  )
}

function KickDialog({ ch, onClose }: { ch: CharacterFull; onClose: () => void }) {
  const qc = useQueryClient()
  const toast = useToast()
  const [reason, setReason] = useState('')
  const m = useMutation({
    mutationFn: () => api.post(`/characters/${ch.id}/kick`, { reason }),
    onSuccess: () => {
      toast('Đã gửi lệnh — người chơi bị đá ra trong vòng ~30 giây')
      qc.invalidateQueries({ queryKey: ['character', String(ch.id)] })
      onClose()
    },
  })
  return (
    <Dialog
      open
      onClose={onClose}
      title="Đá khỏi game"
      desc="Người chơi bị ngắt khỏi game (phần chơi chưa lưu bị mất). Họ vào lại được ngay."
      footer={
        <>
          <Button onClick={onClose}>Hủy</Button>
          <Button variant="danger" loading={m.isPending} disabled={reason.trim().length < 5} onClick={() => m.mutate()}>Đá ra</Button>
        </>
      }
    >
      <ReasonField value={reason} onChange={setReason} />
      {m.error && <div className="mt-3"><ErrorBox error={m.error} /></div>}
    </Dialog>
  )
}

// ---------------------------------------------------------------- ô nhập

function NumInput({ value, onChange, min, max, compact }: {
  value: number; onChange: (v: number) => void; min?: number; max?: number; compact?: boolean
}) {
  return (
    <input
      className={compact ? 'input no-spin px-1 text-center tabular' : 'input tabular'}
      type="number"
      value={Number.isFinite(value) ? value : 0}
      min={min}
      max={max}
      onChange={(e) => {
        let v = Math.trunc(Number(e.target.value) || 0)
        if (min !== undefined) v = Math.max(min, v)
        if (max !== undefined) v = Math.min(max, v)
        onChange(v)
      }}
    />
  )
}

function NumField({ d, k, label, update, min = 0, max, hint }: {
  d: Data; k: string; label: string; update: Update; min?: number; max?: number; hint?: ReactNode
}) {
  return (
    <Field label={label} hint={hint}>
      <NumInput value={Number(d[k] ?? 0)} min={min} max={max} onChange={(v) => update((n) => { n[k] = v })} />
    </Field>
  )
}

// ---------------------------------------------------------------- tổng quan

function Overview({ d, update, name, setName, cat }: {
  d: Data; update: Update; name: string; setName: (v: string) => void; cat: Catalog
}) {
  return (
    <div className="grid gap-4 p-5 sm:grid-cols-2 lg:grid-cols-3">
      <Field label="Tên nhân vật" hint="2–16 ký tự, không trùng trên máy chủ.">
        <input className="input" value={name} maxLength={16} onChange={(e) => setName(e.target.value)} />
      </Field>
      <Field label="Môn phái" hint="Đổi phái: hệ ngũ hành theo phái mới.">
        <select
          className="input"
          value={d.sect_id ?? ''}
          onChange={(e) => update((n) => {
            const s = cat.sects.find((x) => x.id === e.target.value)
            n.sect_id = s?.id ?? ''
            n.sect_name = s?.n ?? NO_SECT_NAME
          })}
        >
          <option value="">{NO_SECT_NAME}</option>
          {cat.sects.map((s) => <option key={s.id} value={s.id}>{s.n}</option>)}
        </select>
      </Field>
      <Field label="Giới tính">
        <input className="input" disabled value={Number(d.gender) === 1 ? 'Nữ' : 'Nam'} />
      </Field>
      <NumField d={d} k="level" label="Cấp" update={update} min={1} max={200} />
      <NumField d={d} k="exp" label="Kinh nghiệm" update={update} />
      <Field label="Phe">
        <select className="input" value={Number(d.nation ?? 0)} onChange={(e) => update((n) => { n.nation = Number(e.target.value) })}>
          {NATIONS.map((l, i) => <option key={i} value={i}>{l}</option>)}
        </select>
      </Field>
      <NumField d={d} k="gold" label="Lượng (tiền hành trang)" update={update} hint={fmtNum(Number(d.gold ?? 0))} />
      <NumField d={d} k="jade" label="Nguyên bảo" update={update} hint={fmtNum(Number(d.jade ?? 0))} />
      <NumField d={d} k="storage_gold" label="Tiền trong rương" update={update} hint={fmtNum(Number(d.storage_gold ?? 0))} />
      <NumField d={d} k="prestige" label="Danh vọng" update={update} />
      <NumField d={d} k="fuyuan" label="Phúc duyên" update={update} />
      <NumField d={d} k="pk_value" label="Điểm PK" update={update} max={10} />
      <NumField d={d} k="lead_level" label="Cấp lãnh đạo" update={update} />
      <NumField d={d} k="stamina" label="Thể lực" update={update} />
      <Field label="Danh hiệu">
        <input className="input" value={d.title ?? ''} onChange={(e) => update((n) => { n.title = e.target.value })} />
      </Field>
    </div>
  )
}

// ---------------------------------------------------------------- điểm + kỹ năng

function Points({ d, update, cat }: { d: Data; update: Update; cat: Catalog }) {
  const sect = cat.sects.find((s) => s.id === d.sect_id)
  const levels: Record<string, number> = d.skill_levels ?? {}
  const known = new Set(sect?.skills.map((s) => s.id) ?? [])
  const others = Object.keys(levels).filter((id) => !known.has(id))
  const setLevel = (id: string, v: number) => update((n) => {
    n.skill_levels = { ...(n.skill_levels ?? {}) }
    if (v > 0) n.skill_levels[id] = v
    else delete n.skill_levels[id]
  })
  const skillName = (id: string) => {
    for (const s of cat.sects) {
      const k = s.skills.find((x) => x.id === id)
      if (k) return `${k.n} (${s.n})`
    }
    return id
  }
  return (
    <div className="space-y-6 p-5">
      <div className="grid gap-4 sm:grid-cols-3 lg:grid-cols-6">
        <NumField d={d} k="strength" label="Sức mạnh" update={update} />
        <NumField d={d} k="dexterity" label="Thân pháp" update={update} />
        <NumField d={d} k="vitality" label="Sinh khí" update={update} />
        <NumField d={d} k="energy" label="Nội công" update={update} />
        <NumField d={d} k="potential_points" label="Điểm tiềm năng" update={update} />
        <NumField d={d} k="skill_points" label="Điểm kỹ năng" update={update} />
      </div>

      <Card
        title={`Kỹ năng ${sect ? '— ' + sect.n : '(chưa vào môn phái)'}`}
        bodyClass=""
        action={sect && (
          <Button size="sm" variant="ghost" onClick={() => update((n) => {
            n.skill_levels = { ...(n.skill_levels ?? {}) }
            for (const s of sect.skills) n.skill_levels[s.id] = s.max
          })}>Tất cả tối đa</Button>
        )}
      >
        {!sect || sect.skills.length === 0 ? (
          <Empty title="Không có kỹ năng môn phái" />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full">
              <thead className="border-b border-line bg-subtle/50">
                <tr><th className="th">Kỹ năng</th><th className="th">Cấp học</th><th className="th">Tối đa</th><th className="th w-40">Cấp hiện tại</th></tr>
              </thead>
              <tbody className="divide-y divide-line">
                {sect.skills.map((s) => (
                  <tr key={s.id}>
                    <td className="td"><div className="font-medium">{s.n}</div><div className="text-xs text-muted">{s.id}</div></td>
                    <td className="td tabular">{s.req}</td>
                    <td className="td tabular">{s.max}</td>
                    <td className="td"><NumInput value={Number(levels[s.id] ?? 0)} min={0} max={s.max} onChange={(v) => setLevel(s.id, v)} /></td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </Card>

      {others.length > 0 && (
        <Card title="Kỹ năng khác đã học (không thuộc phái hiện tại)" bodyClass="">
          <table className="w-full">
            <tbody className="divide-y divide-line">
              {others.map((id) => (
                <tr key={id}>
                  <td className="td"><div className="font-medium">{skillName(id)}</div><div className="text-xs text-muted">{id}</div></td>
                  <td className="td w-40"><NumInput value={Number(levels[id] ?? 0)} min={0} onChange={(v) => setLevel(id, v)} /></td>
                  <td className="td w-12 text-right">
                    <Button size="sm" variant="ghost" aria-label="Xóa" onClick={() => setLevel(id, 0)}><Trash2 className="h-3.5 w-3.5" /></Button>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Card>
      )}
    </div>
  )
}

// ---------------------------------------------------------------- JSON

function JsonTab({ d, setDraft }: { d: Data; setDraft: (d: Data) => void }) {
  const toast = useToast()
  const [text, setText] = useState(() => JSON.stringify(d, null, 2))
  const [err, setErr] = useState('')
  return (
    <div className="space-y-3 p-5">
      <p className="text-sm text-muted">Toàn bộ dữ liệu nhân vật (PlayerProfile). Sửa sai có thể làm hỏng nhân vật — chỉ dùng khi các tab khác không có trường cần sửa.</p>
      <textarea className="input h-[60vh] py-2 font-mono text-xs" value={text} onChange={(e) => setText(e.target.value)} spellCheck={false} />
      {err && <ErrorBox error={new Error(err)} />}
      <div className="flex gap-2">
        <Button variant="primary" onClick={() => {
          try {
            const v = JSON.parse(text)
            if (!v || typeof v !== 'object' || Array.isArray(v)) throw new Error()
            setDraft(v)
            setErr('')
            toast('Đã áp dụng vào bản đang sửa')
          } catch {
            setErr('JSON không hợp lệ (phải là 1 object)')
          }
        }}>Áp dụng</Button>
        <Button onClick={() => { setText(JSON.stringify(d, null, 2)); setErr('') }}>Lấy lại từ bản đang sửa</Button>
      </div>
    </div>
  )
}
