import { useEffect, useMemo, useState } from 'react'
import { Link, NavLink, Route, Routes, useNavigate, useParams } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Activity, Boxes, CalendarClock, CircleAlert, Cog, LayoutDashboard, ListTodo, LogOut, Moon, Network, Play, Sun, Users, Workflow } from 'lucide-react'
import { api } from './api'

function useTheme() {
  const [dark, setDark] = useState(() => localStorage.getItem('tf_theme') === 'dark')
  useEffect(() => { document.documentElement.classList.toggle('dark', dark); localStorage.setItem('tf_theme', dark ? 'dark' : 'light') }, [dark])
  return { dark, toggle: () => setDark(d => !d) }
}

function Btn(props: React.ButtonHTMLAttributes<HTMLButtonElement> & { variant?: 'primary'|'ghost'|'danger' }) {
  const v = props.variant || 'primary'
  const cls = v === 'primary' ? 'bg-brand-600 text-white hover:bg-brand-700' : v === 'danger' ? 'bg-red-600 text-white hover:bg-red-700' : 'bg-transparent hover:bg-slate-100 dark:hover:bg-slate-800 border border-slate-300 dark:border-slate-700'
  return <button {...props} className={`px-3 py-2 rounded-md text-sm font-medium disabled:opacity-50 ${cls} ${props.className||''}`} />
}
function Card({title, children, right}:{title:string; children:any; right?:any}) {
  return <div className="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl shadow-sm">
    <div className="px-4 py-3 border-b border-slate-200 dark:border-slate-800 flex items-center justify-between"><h3 className="font-semibold">{title}</h3>{right}</div>
    <div className="p-4">{children}</div>
  </div>
}
function Input(props: React.InputHTMLAttributes<HTMLInputElement>) { return <input {...props} className={`w-full px-3 py-2 rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 ${props.className||''}`} /> }
function Select(props: React.SelectHTMLAttributes<HTMLSelectElement>) { return <select {...props} className={`w-full px-3 py-2 rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 ${props.className||''}`} /> }
function Badge({children, color='slate'}:{children:any;color?:string}) {
  const map:any={slate:'bg-slate-100 text-slate-700 dark:bg-slate-800 dark:text-slate-200', green:'bg-green-100 text-green-700 dark:bg-green-900/40 dark:text-green-300', red:'bg-red-100 text-red-700 dark:bg-red-900/40 dark:text-red-300', amber:'bg-amber-100 text-amber-700 dark:bg-amber-900/40 dark:text-amber-300', blue:'bg-blue-100 text-blue-700 dark:bg-blue-900/40 dark:text-blue-300'}
  return <span className={`inline-flex px-2 py-0.5 rounded text-xs font-medium ${map[color]||map.slate}`}>{children}</span>
}
function statusColor(s:string){ if(['succeeded'].includes(s)) return 'green'; if(['failed','dead_letter'].includes(s)) return 'red'; if(['running','cancellation_requested'].includes(s)) return 'blue'; if(['retry_scheduled','pending','available','ready'].includes(s)) return 'amber'; return 'slate' }
function fmt(s?:string|null){ return s? new Date(s).toLocaleString() : '-' }
function shortId(s?:string){ return s? s.slice(0,8) : '-' }

export function App() {
  const { dark, toggle } = useTheme()
  const qc = useQueryClient()
  const me = useQuery({ queryKey: ['me'], queryFn: api.me, retry: false })
  const projects = useQuery({ queryKey: ['projects'], queryFn: api.projects, enabled: !!me.data })
  const [projectId, setProjectId] = useState<string>(() => localStorage.getItem('tf_project') || '')
  useEffect(() => { if (!projectId && projects.data?.data?.[0]?.id) setProjectId(projects.data.data[0].id) }, [projects.data, projectId])
  useEffect(() => { if (projectId) localStorage.setItem('tf_project', projectId) }, [projectId])
  const logout = useMutation({ mutationFn: api.logout, onSuccess: () => { qc.clear(); window.location.href='/' } })

  if (me.isLoading) return <div className="p-8 text-slate-500">Loading...</div>
  if (!me.data) return <AuthScreen onDone={() => qc.invalidateQueries({queryKey:['me']})} />

  const nav = [
    {to:'/', label:'Overview', icon:LayoutDashboard},
    {to:'/jobs', label:'Jobs', icon:ListTodo},
    {to:'/queues', label:'Queues', icon:Boxes},
    {to:'/workers', label:'Workers', icon:Activity},
    {to:'/workflows', label:'Workflows', icon:Workflow},
    {to:'/schedules', label:'Schedules', icon:CalendarClock},
    {to:'/dead-letter', label:'Dead Letter', icon:CircleAlert},
    {to:'/admin', label:'Admin', icon:Cog},
  ]

  return <div className="min-h-screen flex">
    <aside className="w-64 border-r border-slate-200 dark:border-slate-800 bg-white dark:bg-slate-900 p-4 flex flex-col gap-4">
      <div>
        <div className="flex items-center gap-2 text-brand-600 dark:text-brand-400 font-bold text-xl"><Network className="w-6 h-6"/>TaskFlow</div>
        <div className="text-xs text-slate-500 mt-1">Durable jobs & workflows</div>
      </div>
      <div>
        <label className="text-xs text-slate-500">Project</label>
        <select className="mt-1 w-full px-2 py-2 rounded border border-slate-300 dark:border-slate-700 bg-transparent text-sm" value={projectId} onChange={e=>setProjectId(e.target.value)}>
          {(projects.data?.data||[]).map((p:any)=><option key={p.id} value={p.id}>{p.name}</option>)}
        </select>
      </div>
      <nav className="flex-1 flex flex-col gap-1">
        {nav.map(n=> <NavLink key={n.to} to={n.to} end={n.to==='/'} className={({isActive})=>`flex items-center gap-2 px-3 py-2 rounded-md text-sm ${isActive?'bg-brand-50 text-brand-700 dark:bg-brand-950 dark:text-brand-300':'hover:bg-slate-100 dark:hover:bg-slate-800'}`}><n.icon className="w-4 h-4"/>{n.label}</NavLink>)}
      </nav>
      <div className="border-t border-slate-200 dark:border-slate-800 pt-3 flex items-center justify-between gap-2">
        <div className="text-xs text-slate-500 truncate">{me.data.user.email}</div>
        <div className="flex gap-1">
          <button onClick={toggle} className="p-2 rounded hover:bg-slate-100 dark:hover:bg-slate-800" title="Toggle theme">{dark?<Sun className="w-4 h-4"/>:<Moon className="w-4 h-4"/>}</button>
          <button onClick={()=>logout.mutate()} className="p-2 rounded hover:bg-slate-100 dark:hover:bg-slate-800" title="Logout"><LogOut className="w-4 h-4"/></button>
        </div>
      </div>
    </aside>
    <main className="flex-1 p-6 overflow-auto">
      {!projectId ? <div className="text-slate-500">Create a project to get started.</div> :
      <Routes>
        <Route path="/" element={<Overview pid={projectId}/>} />
        <Route path="/jobs" element={<JobsPage pid={projectId}/>} />
        <Route path="/jobs/:id" element={<JobDetail pid={projectId}/>} />
        <Route path="/queues" element={<QueuesPage pid={projectId}/>} />
        <Route path="/workers" element={<WorkersPage pid={projectId}/>} />
        <Route path="/workflows" element={<WorkflowsPage pid={projectId}/>} />
        <Route path="/workflows/runs/:runId" element={<WorkflowRunDetail pid={projectId}/>} />
        <Route path="/schedules" element={<SchedulesPage pid={projectId}/>} />
        <Route path="/dead-letter" element={<DeadLetterPage pid={projectId}/>} />
        <Route path="/admin" element={<AdminPage pid={projectId}/>} />
      </Routes>}
    </main>
  </div>
}

function AuthScreen({onDone}:{onDone:()=>void}) {
  const [mode, setMode] = useState<'login'|'setup'>('login')
  const [err, setErr] = useState('')
  const [form, setForm] = useState({email:'', name:'', password:'', project_name:'Default Project'})
  const submit = async (e:any) => {
    e.preventDefault(); setErr('')
    try {
      if (mode==='setup') await api.setup(form)
      else await api.login({email:form.email,password:form.password})
      onDone()
    } catch (e:any) { setErr(e.message) }
  }
  return <div className="min-h-screen flex items-center justify-center p-6">
    <div className="w-full max-w-md bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-6 shadow-sm">
      <div className="flex items-center gap-2 text-brand-600 dark:text-brand-400 font-bold text-2xl mb-2"><Network className="w-7 h-7"/>TaskFlow</div>
      <p className="text-sm text-slate-500 mb-6">Durable distributed jobs and workflows.</p>
      <div className="flex gap-2 mb-4">
        <Btn variant={mode==='login'?'primary':'ghost'} onClick={()=>setMode('login')}>Login</Btn>
        <Btn variant={mode==='setup'?'primary':'ghost'} onClick={()=>setMode('setup')}>First-time setup</Btn>
      </div>
      <form onSubmit={submit} className="space-y-3">
        {mode==='setup' && <Input placeholder="Name" value={form.name} onChange={e=>setForm({...form,name:e.target.value})} />}
        <Input placeholder="Email" type="email" value={form.email} onChange={e=>setForm({...form,email:e.target.value})} />
        <Input placeholder="Password" type="password" value={form.password} onChange={e=>setForm({...form,password:e.target.value})} />
        {mode==='setup' && <Input placeholder="Project name" value={form.project_name} onChange={e=>setForm({...form,project_name:e.target.value})} />}
        {err && <div className="text-sm text-red-600">{err}</div>}
        <Btn type="submit" className="w-full">{mode==='setup'?'Create admin & project':'Login'}</Btn>
      </form>
    </div>
  </div>
}

function Overview({pid}:{pid:string}) {
  const {data} = useQuery({queryKey:['analytics',pid], queryFn:()=>api.analytics(pid), refetchInterval:5000})
  const a = data?.data || {}
  const stats = [
    ['Total jobs', a.total_jobs], ['Pending', a.pending_jobs], ['Running', a.running_jobs], ['Succeeded', a.succeeded_jobs],
    ['Failed', a.failed_jobs], ['Dead letter', a.dead_letter_jobs], ['Active workers', a.active_workers], ['Queues', a.queues],
  ]
  return <div className="space-y-6">
    <div><h1 className="text-2xl font-bold">Overview</h1><p className="text-slate-500 text-sm">Live operational snapshot for this project.</p></div>
    <div className="grid grid-cols-2 md:grid-cols-4 gap-4">
      {stats.map(([label,val])=> <div key={String(label)} className="bg-white dark:bg-slate-900 border border-slate-200 dark:border-slate-800 rounded-xl p-4">
        <div className="text-sm text-slate-500">{label}</div><div className="text-2xl font-semibold mt-1">{val ?? '-'}</div>
      </div>)}
    </div>
    <Card title="Recent 24h by status">
      <div className="flex flex-wrap gap-3">{Object.entries(a.recent_24h||{}).length===0 ? <div className="text-sm text-slate-500">No jobs in the last 24 hours.</div> :
        Object.entries(a.recent_24h||{}).map(([k,v]:any)=><div key={k} className="flex items-center gap-2"><Badge color={statusColor(k)}>{k}</Badge><span className="text-sm font-medium">{v}</span></div>)}
      </div>
    </Card>
  </div>
}

function JobsPage({pid}:{pid:string}) {
  const qc = useQueryClient()
  const [status,setStatus]=useState('')
  const [type,setType]=useState('')
  const {data} = useQuery({queryKey:['jobs',pid,status,type], queryFn:()=>api.jobs(pid,`?limit=50${status?`&status=${encodeURIComponent(status)}`:''}${type?`&type=${encodeURIComponent(type)}`:''}`), refetchInterval:4000})
  const [show,setShow]=useState(false)
  const [form,setForm]=useState({type:'echo', queue:'default', payload:'{}', max_attempts:5, timeout_seconds:300, priority:0})
  const [err,setErr]=useState('')
  const create = useMutation({mutationFn:()=>api.createJob(pid,{...form,payload:JSON.parse(form.payload||'{}')}), onSuccess:()=>{setShow(false); qc.invalidateQueries({queryKey:['jobs',pid]});}, onError:(e:any)=>setErr(e.message)})
  return <div className="space-y-4">
    <div className="flex items-center justify-between"><div><h1 className="text-2xl font-bold">Jobs</h1><p className="text-sm text-slate-500">Submit, inspect, retry, and cancel jobs.</p></div><Btn onClick={()=>setShow(v=>!v)}><Play className="w-4 h-4 inline mr-1"/>New job</Btn></div>
    {show && <Card title="Submit job"><div className="grid grid-cols-2 gap-3">
      <div><label className="text-xs text-slate-500">Type</label><Input value={form.type} onChange={e=>setForm({...form,type:e.target.value})}/></div>
      <div><label className="text-xs text-slate-500">Queue</label><Input value={form.queue} onChange={e=>setForm({...form,queue:e.target.value})}/></div>
      <div><label className="text-xs text-slate-500">Max attempts</label><Input type="number" value={form.max_attempts} onChange={e=>setForm({...form,max_attempts:Number(e.target.value)})}/></div>
      <div><label className="text-xs text-slate-500">Timeout (s)</label><Input type="number" value={form.timeout_seconds} onChange={e=>setForm({...form,timeout_seconds:Number(e.target.value)})}/></div>
      <div className="col-span-2"><label className="text-xs text-slate-500">Payload (JSON)</label><textarea className="w-full px-3 py-2 rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 font-mono text-sm" rows={4} value={form.payload} onChange={e=>setForm({...form,payload:e.target.value})}/></div>
      {err && <div className="col-span-2 text-sm text-red-600">{err}</div>}
      <div className="col-span-2"><Btn onClick={()=>create.mutate()} disabled={create.isPending}>Submit</Btn></div>
    </div></Card>}
    <div className="flex gap-2">
      <Select value={status} onChange={e=>setStatus(e.target.value)} className="max-w-xs"><option value="">All statuses</option>{['pending','available','running','succeeded','retry_scheduled','failed','dead_letter','cancellation_requested','cancelled'].map(s=><option key={s} value={s}>{s}</option>)}</Select>
      <Input placeholder="Filter by type" value={type} onChange={e=>setType(e.target.value)} className="max-w-xs" />
    </div>
    <Card title={`Jobs (${data?.total ?? 0})`}>
      <div className="overflow-auto">
        <table className="w-full text-sm"><thead><tr className="text-left text-slate-500 border-b border-slate-200 dark:border-slate-800"><th className="py-2 pr-3">ID</th><th className="py-2 pr-3">Type</th><th className="py-2 pr-3">Queue</th><th className="py-2 pr-3">Status</th><th className="py-2 pr-3">Attempts</th><th className="py-2 pr-3">Updated</th></tr></thead>
        <tbody>{(data?.data||[]).map((j:any)=><tr key={j.id} className="border-b border-slate-100 dark:border-slate-800/60">
          <td className="py-2 pr-3"><Link className="text-brand-600 hover:underline font-mono" to={`/jobs/${j.id}`}>{shortId(j.id)}</Link></td>
          <td className="py-2 pr-3 font-mono">{j.type}</td><td className="py-2 pr-3">{j.queue_name}</td>
          <td className="py-2 pr-3"><Badge color={statusColor(j.status)}>{j.status}</Badge></td>
          <td className="py-2 pr-3">{j.attempt_count}/{j.max_attempts}</td><td className="py-2 pr-3">{fmt(j.updated_at)}</td>
        </tr>)}{(data?.data||[]).length===0 && <tr><td colSpan={6} className="py-6 text-center text-slate-500">No jobs found.</td></tr>}</tbody></table>
      </div>
    </Card>
  </div>
}

function JobDetail({pid}:{pid:string}) {
  const {id=''} = useParams()
  const qc = useQueryClient()
  const job = useQuery({queryKey:['job',pid,id], queryFn:()=>api.job(pid,id), refetchInterval:3000})
  const attempts = useQuery({queryKey:['job-attempts',pid,id], queryFn:()=>api.jobAttempts(pid,id), refetchInterval:3000})
  const retry = useMutation({mutationFn:()=>api.retryJob(pid,id), onSuccess:()=>{qc.invalidateQueries({queryKey:['job',pid,id]}); qc.invalidateQueries({queryKey:['jobs',pid]})}})
  const cancel = useMutation({mutationFn:()=>api.cancelJob(pid,id), onSuccess:()=>{qc.invalidateQueries({queryKey:['job',pid,id]}); qc.invalidateQueries({queryKey:['jobs',pid]})}})
  const j = job.data?.data
  if (!j) return <div className="text-slate-500">Loading...</div>
  return <div className="space-y-4">
    <div className="flex items-center justify-between"><div><h1 className="text-2xl font-bold font-mono">{shortId(j.id)}</h1><p className="text-sm text-slate-500">{j.type} on {j.queue_name}</p></div>
      <div className="flex gap-2"><Btn variant="ghost" onClick={()=>retry.mutate()} disabled={retry.isPending}>Retry</Btn><Btn variant="danger" onClick={()=>cancel.mutate()} disabled={cancel.isPending}>Cancel</Btn></div></div>
    <div className="grid md:grid-cols-2 gap-4">
      <Card title="Job"><dl className="text-sm space-y-2">
        {[['Status', <Badge color={statusColor(j.status)}>{j.status}</Badge>], ['ID', <span className="font-mono">{j.id}</span>], ['Priority', j.priority], ['Attempts', `${j.attempt_count}/${j.max_attempts}`], ['Timeout', `${j.timeout_seconds}s`], ['Run at', fmt(j.run_at)], ['Created', fmt(j.created_at)], ['Updated', fmt(j.updated_at)], ['Worker', j.worker_id ? <span className="font-mono">{shortId(j.worker_id)}</span> : '-'], ['Fencing token', j.fencing_token], ['Last error', j.last_error || '-']].map(([k,v]:any)=><div key={String(k)} className="flex justify-between gap-4"><dt className="text-slate-500">{k}</dt><dd className="text-right">{v}</dd></div>)}
      </dl></Card>
      <Card title="Payload / Result">
        <div className="space-y-3">
          <div><div className="text-xs text-slate-500 mb-1">Payload</div><pre className="text-xs bg-slate-50 dark:bg-slate-950 p-3 rounded overflow-auto">{JSON.stringify(j.payload,null,2)}</pre></div>
          <div><div className="text-xs text-slate-500 mb-1">Result</div><pre className="text-xs bg-slate-50 dark:bg-slate-950 p-3 rounded overflow-auto">{JSON.stringify(j.result,null,2)}</pre></div>
        </div>
      </Card>
    </div>
    <Card title="Attempts">
      <table className="w-full text-sm"><thead><tr className="text-left text-slate-500 border-b border-slate-200 dark:border-slate-800"><th className="py-2 pr-3">#</th><th className="py-2 pr-3">Status</th><th className="py-2 pr-3">Worker</th><th className="py-2 pr-3">Started</th><th className="py-2 pr-3">Duration</th><th className="py-2 pr-3">Error</th></tr></thead>
      <tbody>{(attempts.data?.data||[]).map((a:any)=><tr key={a.id} className="border-b border-slate-100 dark:border-slate-800/60"><td className="py-2 pr-3">{a.attempt_number}</td><td className="py-2 pr-3"><Badge color={statusColor(a.status)}>{a.status}</Badge></td><td className="py-2 pr-3 font-mono">{shortId(a.worker_id)}</td><td className="py-2 pr-3">{fmt(a.started_at)}</td><td className="py-2 pr-3">{a.duration_ms!=null?`${a.duration_ms}ms`:'-'}</td><td className="py-2 pr-3 text-red-600">{a.error||'-'}</td></tr>)}
      {(attempts.data?.data||[]).length===0 && <tr><td colSpan={6} className="py-6 text-center text-slate-500">No attempts yet.</td></tr>}</tbody></table>
    </Card>
  </div>
}

function QueuesPage({pid}:{pid:string}) {
  const qc = useQueryClient()
  const {data} = useQuery({queryKey:['queues',pid], queryFn:()=>api.queues(pid), refetchInterval:5000})
  const [name,setName]=useState('')
  const create = useMutation({mutationFn:()=>api.createQueue(pid,{name,description:''}), onSuccess:()=>{setName(''); qc.invalidateQueries({queryKey:['queues',pid]})}})
  const pause = useMutation({mutationFn:(id:string)=>api.pauseQueue(pid,id), onSuccess:()=>qc.invalidateQueries({queryKey:['queues',pid]})})
  const resume = useMutation({mutationFn:(id:string)=>api.resumeQueue(pid,id), onSuccess:()=>qc.invalidateQueries({queryKey:['queues',pid]})})
  return <div className="space-y-4">
    <div><h1 className="text-2xl font-bold">Queues</h1><p className="text-sm text-slate-500">Manage queue capacity and pause state.</p></div>
    <Card title="Create queue"><div className="flex gap-2"><Input placeholder="queue-name" value={name} onChange={e=>setName(e.target.value)} className="max-w-xs"/><Btn onClick={()=>create.mutate()} disabled={!name||create.isPending}>Create</Btn></div></Card>
    <Card title="Queues">
      <table className="w-full text-sm"><thead><tr className="text-left text-slate-500 border-b border-slate-200 dark:border-slate-800"><th className="py-2 pr-3">Name</th><th className="py-2 pr-3">Paused</th><th className="py-2 pr-3">Max concurrency</th><th className="py-2 pr-3">Created</th><th className="py-2 pr-3">Actions</th></tr></thead>
      <tbody>{(data?.data||[]).map((q:any)=><tr key={q.id} className="border-b border-slate-100 dark:border-slate-800/60"><td className="py-2 pr-3 font-medium">{q.name}</td><td className="py-2 pr-3">{q.paused?<Badge color="amber">paused</Badge>:<Badge color="green">active</Badge>}</td><td className="py-2 pr-3">{q.max_concurrency||'unlimited'}</td><td className="py-2 pr-3">{fmt(q.created_at)}</td><td className="py-2 pr-3">{q.paused?<Btn variant="ghost" onClick={()=>resume.mutate(q.id)}>Resume</Btn>:<Btn variant="ghost" onClick={()=>pause.mutate(q.id)}>Pause</Btn>}</td></tr>)}</tbody></table>
    </Card>
  </div>
}

function WorkersPage({pid}:{pid:string}) {
  const {data} = useQuery({queryKey:['workers',pid], queryFn:()=>api.workers(pid), refetchInterval:5000})
  return <div className="space-y-4">
    <div><h1 className="text-2xl font-bold">Workers</h1><p className="text-sm text-slate-500">Registered workers and heartbeats.</p></div>
    <Card title="Workers">
      <table className="w-full text-sm"><thead><tr className="text-left text-slate-500 border-b border-slate-200 dark:border-slate-800"><th className="py-2 pr-3">Name</th><th className="py-2 pr-3">Status</th><th className="py-2 pr-3">Queues</th><th className="py-2 pr-3">Concurrency</th><th className="py-2 pr-3">Last heartbeat</th></tr></thead>
      <tbody>{(data?.data||[]).map((w:any)=><tr key={w.id} className="border-b border-slate-100 dark:border-slate-800/60"><td className="py-2 pr-3"><div className="font-medium">{w.name}</div><div className="text-xs text-slate-500 font-mono">{shortId(w.id)}</div></td><td className="py-2 pr-3"><Badge color={w.status==='online'?'green':'slate'}>{w.status}</Badge></td><td className="py-2 pr-3">{(w.queues||[]).join(', ')}</td><td className="py-2 pr-3">{w.concurrency}</td><td className="py-2 pr-3">{fmt(w.last_heartbeat_at)}</td></tr>)}
      {(data?.data||[]).length===0 && <tr><td colSpan={5} className="py-6 text-center text-slate-500">No workers registered.</td></tr>}</tbody></table>
    </Card>
  </div>
}

function WorkflowsPage({pid}:{pid:string}) {
  const qc = useQueryClient()
  const {data} = useQuery({queryKey:['workflows',pid], queryFn:()=>api.workflows(pid), refetchInterval:5000})
  const runs = useQuery({queryKey:['workflow-runs',pid], queryFn:()=>api.workflowRuns(pid), refetchInterval:5000})
  const [name,setName]=useState('sample-workflow')
  const [def,setDef]=useState(`{
  "steps": [
    {"key":"receive_order","name":"Receive order","job_type":"echo","depends_on":[]},
    {"key":"validate_order","name":"Validate order","job_type":"echo","depends_on":["receive_order"]},
    {"key":"reserve_inventory","name":"Reserve inventory","job_type":"echo","depends_on":["validate_order"]},
    {"key":"generate_invoice","name":"Generate invoice","job_type":"echo","depends_on":["reserve_inventory"]},
    {"key":"prepare_notification","name":"Prepare notification","job_type":"echo","depends_on":["reserve_inventory"]},
    {"key":"complete_order","name":"Complete order","job_type":"echo","depends_on":["generate_invoice","prepare_notification"]}
  ]
}`)
  const [err,setErr]=useState('')
  const create = useMutation({mutationFn:()=>api.createWorkflow(pid,{name, description:'', definition:JSON.parse(def)}), onSuccess:()=>{qc.invalidateQueries({queryKey:['workflows',pid]}); setErr('')}, onError:(e:any)=>setErr(e.message)})
  const run = useMutation({mutationFn:(id:string)=>api.runWorkflow(pid,id,{input:{}}), onSuccess:()=>{qc.invalidateQueries({queryKey:['workflow-runs',pid]})}})
  return <div className="space-y-4">
    <div><h1 className="text-2xl font-bold">Workflows</h1><p className="text-sm text-slate-500">Versioned DAG workflows with durable execution.</p></div>
    <Card title="Create workflow definition">
      <div className="space-y-3">
        <Input value={name} onChange={e=>setName(e.target.value)} placeholder="Workflow name"/>
        <textarea className="w-full px-3 py-2 rounded-md border border-slate-300 dark:border-slate-700 bg-white dark:bg-slate-950 font-mono text-xs" rows={10} value={def} onChange={e=>setDef(e.target.value)}/>
        {err && <div className="text-sm text-red-600">{err}</div>}
        <Btn onClick={()=>create.mutate()} disabled={create.isPending}>Create workflow</Btn>
      </div>
    </Card>
    <Card title="Definitions">
      <table className="w-full text-sm"><thead><tr className="text-left text-slate-500 border-b border-slate-200 dark:border-slate-800"><th className="py-2 pr-3">Name</th><th className="py-2 pr-3">ID</th><th className="py-2 pr-3">Created</th><th className="py-2 pr-3">Action</th></tr></thead>
      <tbody>{(data?.data||[]).map((w:any)=><tr key={w.id} className="border-b border-slate-100 dark:border-slate-800/60"><td className="py-2 pr-3 font-medium">{w.name}</td><td className="py-2 pr-3 font-mono">{shortId(w.id)}</td><td className="py-2 pr-3">{fmt(w.created_at)}</td><td className="py-2 pr-3"><Btn variant="ghost" onClick={()=>run.mutate(w.id)}>Run</Btn></td></tr>)}
      {(data?.data||[]).length===0 && <tr><td colSpan={4} className="py-6 text-center text-slate-500">No workflows yet.</td></tr>}</tbody></table>
    </Card>
    <Card title="Recent runs">
      <table className="w-full text-sm"><thead><tr className="text-left text-slate-500 border-b border-slate-200 dark:border-slate-800"><th className="py-2 pr-3">Run</th><th className="py-2 pr-3">Workflow</th><th className="py-2 pr-3">Status</th><th className="py-2 pr-3">Created</th></tr></thead>
      <tbody>{(runs.data?.data||[]).map((r:any)=><tr key={r.id} className="border-b border-slate-100 dark:border-slate-800/60"><td className="py-2 pr-3"><Link className="text-brand-600 hover:underline font-mono" to={`/workflows/runs/${r.id}`}>{shortId(r.id)}</Link></td><td className="py-2 pr-3 font-mono">{shortId(r.workflow_id)}</td><td className="py-2 pr-3"><Badge color={statusColor(r.status)}>{r.status}</Badge></td><td className="py-2 pr-3">{fmt(r.created_at)}</td></tr>)}
      {(runs.data?.data||[]).length===0 && <tr><td colSpan={4} className="py-6 text-center text-slate-500">No runs yet.</td></tr>}</tbody></table>
    </Card>
  </div>
}

function WorkflowRunDetail({pid}:{pid:string}) {
  const {runId=''} = useParams()
  const qc = useQueryClient()
  const run = useQuery({queryKey:['workflow-run',pid,runId], queryFn:()=>api.workflowRun(pid,runId), refetchInterval:3000})
  const steps = useQuery({queryKey:['workflow-steps',pid,runId], queryFn:()=>api.workflowSteps(pid,runId), refetchInterval:3000})
  const cancel = useMutation({mutationFn:()=>api.cancelWorkflowRun(pid,runId), onSuccess:()=>{qc.invalidateQueries({queryKey:['workflow-run',pid,runId]})}})
  const r = run.data?.data
  const list = steps.data?.data || []
  // simple DAG visualization by layers
  const layers = useMemo(() => {
    const byKey: Record<string, any> = {}
    list.forEach((s:any)=>byKey[s.step_key]=s)
    const depth: Record<string, number> = {}
    const getDepth = (k:string):number => { if(depth[k]!=null) return depth[k]; const s=byKey[k]; if(!s||!s.depends_on?.length){depth[k]=0; return 0;} depth[k]=1+Math.max(...s.depends_on.map(getDepth)); return depth[k] }
    list.forEach((s:any)=>getDepth(s.step_key))
    const max = Math.max(0, ...Object.values(depth))
    const out: any[][] = Array.from({length:max+1},()=>[])
    list.forEach((s:any)=>out[depth[s.step_key]||0].push(s))
    return out
  }, [list])
  if (!r) return <div className="text-slate-500">Loading...</div>
  return <div className="space-y-4">
    <div className="flex items-center justify-between"><div><h1 className="text-2xl font-bold">Workflow Run</h1><p className="text-sm text-slate-500 font-mono">{r.id}</p></div>
      <div className="flex items-center gap-2"><Badge color={statusColor(r.status)}>{r.status}</Badge><Btn variant="danger" onClick={()=>cancel.mutate()}>Cancel</Btn></div></div>
    <Card title="DAG view">
      <div className="space-y-4 overflow-auto">
        {layers.map((layer, i)=><div key={i} className="flex gap-3 items-stretch">
          <div className="w-20 text-xs text-slate-500 pt-3">Layer {i}</div>
          {layer.map((s:any)=><div key={s.step_key} className="min-w-[180px] border border-slate-200 dark:border-slate-700 rounded-lg p-3 bg-slate-50 dark:bg-slate-950">
            <div className="flex items-center justify-between gap-2"><div className="font-medium text-sm">{s.name}</div><Badge color={statusColor(s.status)}>{s.status}</Badge></div>
            <div className="text-xs text-slate-500 mt-1 font-mono">{s.step_key}</div>
            <div className="text-xs text-slate-500 mt-1">type: {s.job_type}</div>
            {s.depends_on?.length>0 && <div className="text-xs text-slate-500 mt-1">deps: {s.depends_on.join(', ')}</div>}
            {s.error && <div className="text-xs text-red-600 mt-1">{s.error}</div>}
          </div>)}
        </div>)}
        {layers.length===0 && <div className="text-sm text-slate-500">No steps.</div>}
      </div>
    </Card>
    <Card title="Step details">
      <table className="w-full text-sm"><thead><tr className="text-left text-slate-500 border-b border-slate-200 dark:border-slate-800"><th className="py-2 pr-3">Step</th><th className="py-2 pr-3">Status</th><th className="py-2 pr-3">Job</th><th className="py-2 pr-3">Attempts</th><th className="py-2 pr-3">Error</th></tr></thead>
      <tbody>{list.map((s:any)=><tr key={s.id} className="border-b border-slate-100 dark:border-slate-800/60"><td className="py-2 pr-3">{s.name}<div className="text-xs text-slate-500 font-mono">{s.step_key}</div></td><td className="py-2 pr-3"><Badge color={statusColor(s.status)}>{s.status}</Badge></td><td className="py-2 pr-3 font-mono">{s.job_id?shortId(s.job_id):'-'}</td><td className="py-2 pr-3">{s.attempt_count}/{s.max_attempts}</td><td className="py-2 pr-3 text-red-600">{s.error||'-'}</td></tr>)}</tbody></table>
    </Card>
  </div>
}

function SchedulesPage({pid}:{pid:string}) {
  const qc = useQueryClient()
  const {data} = useQuery({queryKey:['schedules',pid], queryFn:()=>api.schedules(pid), refetchInterval:5000})
  const [form,setForm]=useState({name:'nightly-report', job_type:'report.generate', queue_name:'default', cron_expr:'0 0 * * *', timezone:'UTC', payload:'{}'})
  const [err,setErr]=useState('')
  const create = useMutation({mutationFn:()=>api.createSchedule(pid,{...form,payload:JSON.parse(form.payload||'{}')}), onSuccess:()=>{qc.invalidateQueries({queryKey:['schedules',pid]}); setErr('')}, onError:(e:any)=>setErr(e.message)})
  const patch = useMutation({mutationFn:({id,body}:{id:string;body:any})=>api.patchSchedule(pid,id,body), onSuccess:()=>qc.invalidateQueries({queryKey:['schedules',pid]})})
  const del = useMutation({mutationFn:(id:string)=>api.deleteSchedule(pid,id), onSuccess:()=>qc.invalidateQueries({queryKey:['schedules',pid]})})
  return <div className="space-y-4">
    <div><h1 className="text-2xl font-bold">Schedules</h1><p className="text-sm text-slate-500">Cron and one-time schedule management.</p></div>
    <Card title="Create schedule"><div className="grid grid-cols-2 gap-3">
      <Input placeholder="Name" value={form.name} onChange={e=>setForm({...form,name:e.target.value})}/>
      <Input placeholder="Job type" value={form.job_type} onChange={e=>setForm({...form,job_type:e.target.value})}/>
      <Input placeholder="Queue" value={form.queue_name} onChange={e=>setForm({...form,queue_name:e.target.value})}/>
      <Input placeholder="Cron (e.g. 0 0 * * *)" value={form.cron_expr} onChange={e=>setForm({...form,cron_expr:e.target.value})}/>
      <Input placeholder="Timezone" value={form.timezone} onChange={e=>setForm({...form,timezone:e.target.value})}/>
      <Input placeholder="Payload JSON" value={form.payload} onChange={e=>setForm({...form,payload:e.target.value})}/>
      {err && <div className="col-span-2 text-sm text-red-600">{err}</div>}
      <div className="col-span-2"><Btn onClick={()=>create.mutate()} disabled={create.isPending}>Create schedule</Btn></div>
    </div></Card>
    <Card title="Schedules">
      <table className="w-full text-sm"><thead><tr className="text-left text-slate-500 border-b border-slate-200 dark:border-slate-800"><th className="py-2 pr-3">Name</th><th className="py-2 pr-3">Cron</th><th className="py-2 pr-3">Next run</th><th className="py-2 pr-3">Status</th><th className="py-2 pr-3">Actions</th></tr></thead>
      <tbody>{(data?.data||[]).map((s:any)=><tr key={s.id} className="border-b border-slate-100 dark:border-slate-800/60"><td className="py-2 pr-3"><div className="font-medium">{s.name}</div><div className="text-xs text-slate-500">{s.job_type}</div></td><td className="py-2 pr-3 font-mono text-xs">{s.cron_expr} ({s.timezone})</td><td className="py-2 pr-3">{fmt(s.next_run_at)}</td><td className="py-2 pr-3">{s.paused?<Badge color="amber">paused</Badge>:s.enabled?<Badge color="green">enabled</Badge>:<Badge>disabled</Badge>}</td><td className="py-2 pr-3 flex gap-2"><Btn variant="ghost" onClick={()=>patch.mutate({id:s.id,body:{paused:!s.paused}})}>{s.paused?'Resume':'Pause'}</Btn><Btn variant="ghost" onClick={()=>del.mutate(s.id)}>Delete</Btn></td></tr>)}
      {(data?.data||[]).length===0 && <tr><td colSpan={5} className="py-6 text-center text-slate-500">No schedules.</td></tr>}</tbody></table>
    </Card>
  </div>
}

function DeadLetterPage({pid}:{pid:string}) {
  const qc = useQueryClient()
  const {data} = useQuery({queryKey:['dead-letter',pid], queryFn:()=>api.deadLetters(pid), refetchInterval:5000})
  const replay = useMutation({mutationFn:(id:string)=>api.replayDeadLetter(pid,id), onSuccess:()=>{qc.invalidateQueries({queryKey:['dead-letter',pid]}); qc.invalidateQueries({queryKey:['jobs',pid]})}})
  return <div className="space-y-4">
    <div><h1 className="text-2xl font-bold">Dead Letter Queue</h1><p className="text-sm text-slate-500">Failed jobs that exhausted retries.</p></div>
    <Card title="Dead letters">
      <table className="w-full text-sm"><thead><tr className="text-left text-slate-500 border-b border-slate-200 dark:border-slate-800"><th className="py-2 pr-3">Job</th><th className="py-2 pr-3">Type</th><th className="py-2 pr-3">Error</th><th className="py-2 pr-3">Failed</th><th className="py-2 pr-3">Action</th></tr></thead>
      <tbody>{(data?.data||[]).map((d:any)=><tr key={d.id} className="border-b border-slate-100 dark:border-slate-800/60"><td className="py-2 pr-3 font-mono">{shortId(d.job_id)}</td><td className="py-2 pr-3">{d.job_type}</td><td className="py-2 pr-3 text-red-600 max-w-md truncate">{d.error}</td><td className="py-2 pr-3">{fmt(d.failed_at)}</td><td className="py-2 pr-3"><Btn variant="ghost" onClick={()=>replay.mutate(d.id)} disabled={!!d.replayed_at}>{d.replayed_at?'Replayed':'Replay'}</Btn></td></tr>)}
      {(data?.data||[]).length===0 && <tr><td colSpan={5} className="py-6 text-center text-slate-500">No dead-letter jobs.</td></tr>}</tbody></table>
    </Card>
  </div>
}

function AdminPage({pid}:{pid:string}) {
  const qc = useQueryClient()
  const keys = useQuery({queryKey:['api-keys',pid], queryFn:()=>api.apiKeys(pid)})
  const creds = useQuery({queryKey:['worker-creds',pid], queryFn:()=>api.workerCreds(pid)})
  const audit = useQuery({queryKey:['audit',pid], queryFn:()=>api.auditLogs(pid)})
  const members = useQuery({queryKey:['members',pid], queryFn:()=>api.members(pid)})
  const projects = useQuery({queryKey:['projects'], queryFn:()=>api.projects()})
  const [keyName,setKeyName]=useState('ci-key')
  const [keyRole,setKeyRole]=useState('operator')
  const [credName,setCredName]=useState('worker-1')
  const [secret,setSecret]=useState('')
  const [newProject,setNewProject]=useState('')
  const [projectErr,setProjectErr]=useState('')
  const createKey = useMutation({mutationFn:()=>api.createApiKey(pid,{name:keyName,role:keyRole,scopes:[]}), onSuccess:(r:any)=>{setSecret(r.secret); qc.invalidateQueries({queryKey:['api-keys',pid]})}})
  const revokeKey = useMutation({mutationFn:(id:string)=>api.revokeApiKey(pid,id), onSuccess:()=>qc.invalidateQueries({queryKey:['api-keys',pid]})})
  const createCred = useMutation({mutationFn:()=>api.createWorkerCred(pid,{name:credName}), onSuccess:(r:any)=>{setSecret(r.secret); qc.invalidateQueries({queryKey:['worker-creds',pid]})}})
  const revokeCred = useMutation({mutationFn:(id:string)=>api.revokeWorkerCred(pid,id), onSuccess:()=>qc.invalidateQueries({queryKey:['worker-creds',pid]})})
  const createProject = useMutation({mutationFn:()=>api.createProject({name:newProject,description:''}), onSuccess:()=>{setNewProject(''); setProjectErr(''); qc.invalidateQueries({queryKey:['projects']})}, onError:(e:any)=>setProjectErr(e.message)})
  return <div className="space-y-4">
    <div><h1 className="text-2xl font-bold">Admin</h1><p className="text-sm text-slate-500">Projects, API keys, worker credentials, members, and audit logs.</p></div>
    {secret && <Card title="New secret (copy now)"><div className="font-mono text-sm break-all bg-slate-50 dark:bg-slate-950 p-3 rounded">{secret}</div><div className="mt-2"><Btn variant="ghost" onClick={()=>setSecret('')}>Dismiss</Btn></div></Card>}
    <Card title="Projects" right={<div className="flex gap-2"><Input placeholder="New project name" value={newProject} onChange={e=>setNewProject(e.target.value)} className="!w-48"/><Btn onClick={()=>createProject.mutate()} disabled={!newProject||createProject.isPending}>Create project</Btn></div>}>
      {projectErr && <div className="text-sm text-red-600 mb-2">{projectErr}</div>}
      <table className="w-full text-sm"><thead><tr className="text-left text-slate-500"><th className="py-1 pr-2">Name</th><th className="py-1 pr-2">Slug</th><th className="py-1">Created</th></tr></thead>
      <tbody>{(projects.data?.data||[]).map((p:any)=><tr key={p.id} className="border-t border-slate-100 dark:border-slate-800/60"><td className="py-2 pr-2">{p.name}</td><td className="py-2 pr-2 font-mono text-xs">{p.slug}</td><td className="py-2">{fmt(p.created_at)}</td></tr>)}</tbody></table>
    </Card>
    <div className="grid md:grid-cols-2 gap-4">
      <Card title="API keys" right={<div className="flex gap-2"><Input value={keyName} onChange={e=>setKeyName(e.target.value)} className="!w-32"/><Select value={keyRole} onChange={e=>setKeyRole(e.target.value)} className="!w-28"><option>operator</option><option>admin</option><option>viewer</option><option>owner</option></Select><Btn onClick={()=>createKey.mutate()}>Create</Btn></div>}>
        <table className="w-full text-sm"><thead><tr className="text-left text-slate-500"><th className="py-1 pr-2">Name</th><th className="py-1 pr-2">Prefix</th><th className="py-1 pr-2">Role</th><th className="py-1">Action</th></tr></thead>
        <tbody>{(keys.data?.data||[]).map((k:any)=><tr key={k.id} className="border-t border-slate-100 dark:border-slate-800/60"><td className="py-2 pr-2">{k.name}</td><td className="py-2 pr-2 font-mono">{k.key_prefix}</td><td className="py-2 pr-2">{k.role}</td><td className="py-2">{k.revoked_at?'revoked':<Btn variant="ghost" onClick={()=>revokeKey.mutate(k.id)}>Revoke</Btn>}</td></tr>)}</tbody></table>
      </Card>
      <Card title="Worker credentials" right={<div className="flex gap-2"><Input value={credName} onChange={e=>setCredName(e.target.value)} className="!w-32"/><Btn onClick={()=>createCred.mutate()}>Create</Btn></div>}>
        <table className="w-full text-sm"><thead><tr className="text-left text-slate-500"><th className="py-1 pr-2">Name</th><th className="py-1 pr-2">Prefix</th><th className="py-1">Action</th></tr></thead>
        <tbody>{(creds.data?.data||[]).map((k:any)=><tr key={k.id} className="border-t border-slate-100 dark:border-slate-800/60"><td className="py-2 pr-2">{k.name}</td><td className="py-2 pr-2 font-mono">{k.key_prefix}</td><td className="py-2">{k.revoked_at?'revoked':<Btn variant="ghost" onClick={()=>revokeCred.mutate(k.id)}>Revoke</Btn>}</td></tr>)}</tbody></table>
      </Card>
    </div>
    <Card title="Members">
      <table className="w-full text-sm"><thead><tr className="text-left text-slate-500"><th className="py-1 pr-2">User ID</th><th className="py-1 pr-2">Role</th><th className="py-1">Joined</th></tr></thead>
      <tbody>{(members.data?.data||[]).map((m:any)=><tr key={m.user_id} className="border-t border-slate-100 dark:border-slate-800/60"><td className="py-2 pr-2 font-mono">{m.user_id}</td><td className="py-2 pr-2">{m.role}</td><td className="py-2">{fmt(m.created_at)}</td></tr>)}</tbody></table>
    </Card>
    <Card title="Audit logs">
      <div className="overflow-auto max-h-96">
        <table className="w-full text-sm"><thead><tr className="text-left text-slate-500"><th className="py-1 pr-2">Time</th><th className="py-1 pr-2">Action</th><th className="py-1 pr-2">Actor</th><th className="py-1">Resource</th></tr></thead>
        <tbody>{(audit.data?.data||[]).map((a:any)=><tr key={a.id} className="border-t border-slate-100 dark:border-slate-800/60"><td className="py-2 pr-2">{fmt(a.created_at)}</td><td className="py-2 pr-2 font-mono text-xs">{a.action}</td><td className="py-2 pr-2">{a.actor_type}:{shortId(a.actor_id)}</td><td className="py-2 pr-2">{a.resource_type}:{shortId(a.resource_id)}</td></tr>)}</tbody></table>
      </div>
    </Card>
  </div>
}
