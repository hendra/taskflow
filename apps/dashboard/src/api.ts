export type ApiError = { error: { code: string; message: string }; request_id?: string }

function csrfToken(): string {
  const m = document.cookie.match(/(?:^|; )taskflow_csrf=([^;]+)/)
  return m ? decodeURIComponent(m[1]) : ''
}

async function req<T>(path: string, init?: RequestInit): Promise<T> {
  const headers: Record<string,string> = { 'Content-Type': 'application/json', ...(init?.headers as any || {}) }
  const csrf = csrfToken()
  if (csrf) headers['X-CSRF-Token'] = csrf
  const res = await fetch(path, {
    credentials: 'include',
    headers,
    ...init,
  })
  if (!res.ok) {
    let msg = `HTTP ${res.status}`
    try { const j = await res.json() as ApiError; msg = j.error?.message || msg } catch {}
    throw new Error(msg)
  }
  return res.json() as Promise<T>
}

export const api = {
  me: () => req<{ user: any }>('/api/v1/auth/me'),
  setup: (body: any) => req('/api/v1/auth/setup', { method: 'POST', body: JSON.stringify(body) }),
  login: (body: any) => req('/api/v1/auth/login', { method: 'POST', body: JSON.stringify(body) }),
  logout: () => req('/api/v1/auth/logout', { method: 'POST' }),
  projects: () => req<{ data: any[] }>('/api/v1/projects'),
  createProject: (body: any) => req('/api/v1/projects', { method: 'POST', body: JSON.stringify(body) }),
  analytics: (pid: string) => req<{ data: any }>(`/api/v1/projects/${pid}/analytics`),
  jobs: (pid: string, qs='') => req<{ data: any[]; total: number }>(`/api/v1/projects/${pid}/jobs${qs}`),
  job: (pid: string, id: string) => req<{ data: any }>(`/api/v1/projects/${pid}/jobs/${id}`),
  jobAttempts: (pid: string, id: string) => req<{ data: any[] }>(`/api/v1/projects/${pid}/jobs/${id}/attempts`),
  createJob: (pid: string, body: any) => req(`/api/v1/projects/${pid}/jobs`, { method: 'POST', body: JSON.stringify(body) }),
  retryJob: (pid: string, id: string) => req(`/api/v1/projects/${pid}/jobs/${id}/retry`, { method: 'POST' }),
  cancelJob: (pid: string, id: string) => req(`/api/v1/projects/${pid}/jobs/${id}/cancel`, { method: 'POST' }),
  queues: (pid: string) => req<{ data: any[] }>(`/api/v1/projects/${pid}/queues`),
  createQueue: (pid: string, body: any) => req(`/api/v1/projects/${pid}/queues`, { method: 'POST', body: JSON.stringify(body) }),
  pauseQueue: (pid: string, id: string) => req(`/api/v1/projects/${pid}/queues/${id}/pause`, { method: 'POST' }),
  resumeQueue: (pid: string, id: string) => req(`/api/v1/projects/${pid}/queues/${id}/resume`, { method: 'POST' }),
  workers: (pid: string) => req<{ data: any[] }>(`/api/v1/projects/${pid}/workers`),
  workflows: (pid: string) => req<{ data: any[] }>(`/api/v1/projects/${pid}/workflows`),
  createWorkflow: (pid: string, body: any) => req(`/api/v1/projects/${pid}/workflows`, { method: 'POST', body: JSON.stringify(body) }),
  runWorkflow: (pid: string, id: string, body: any) => req(`/api/v1/projects/${pid}/workflows/${id}/run`, { method: 'POST', body: JSON.stringify(body) }),
  workflowRuns: (pid: string) => req<{ data: any[] }>(`/api/v1/projects/${pid}/workflow-runs`),
  workflowRun: (pid: string, id: string) => req<{ data: any }>(`/api/v1/projects/${pid}/workflow-runs/${id}`),
  workflowSteps: (pid: string, id: string) => req<{ data: any[] }>(`/api/v1/projects/${pid}/workflow-runs/${id}/steps`),
  cancelWorkflowRun: (pid: string, id: string) => req(`/api/v1/projects/${pid}/workflow-runs/${id}/cancel`, { method: 'POST' }),
  schedules: (pid: string) => req<{ data: any[] }>(`/api/v1/projects/${pid}/schedules`),
  createSchedule: (pid: string, body: any) => req(`/api/v1/projects/${pid}/schedules`, { method: 'POST', body: JSON.stringify(body) }),
  patchSchedule: (pid: string, id: string, body: any) => req(`/api/v1/projects/${pid}/schedules/${id}`, { method: 'PATCH', body: JSON.stringify(body) }),
  deleteSchedule: (pid: string, id: string) => req(`/api/v1/projects/${pid}/schedules/${id}`, { method: 'DELETE' }),
  deadLetters: (pid: string) => req<{ data: any[] }>(`/api/v1/projects/${pid}/dead-letter`),
  replayDeadLetter: (pid: string, id: string) => req(`/api/v1/projects/${pid}/dead-letter/${id}/replay`, { method: 'POST' }),
  auditLogs: (pid: string) => req<{ data: any[] }>(`/api/v1/projects/${pid}/audit-logs`),
  apiKeys: (pid: string) => req<{ data: any[] }>(`/api/v1/projects/${pid}/api-keys`),
  createApiKey: (pid: string, body: any) => req<{ data: any; secret: string }>(`/api/v1/projects/${pid}/api-keys`, { method: 'POST', body: JSON.stringify(body) }),
  revokeApiKey: (pid: string, id: string) => req(`/api/v1/projects/${pid}/api-keys/${id}/revoke`, { method: 'POST' }),
  workerCreds: (pid: string) => req<{ data: any[] }>(`/api/v1/projects/${pid}/worker-credentials`),
  createWorkerCred: (pid: string, body: any) => req<{ data: any; secret: string }>(`/api/v1/projects/${pid}/worker-credentials`, { method: 'POST', body: JSON.stringify(body) }),
  revokeWorkerCred: (pid: string, id: string) => req(`/api/v1/projects/${pid}/worker-credentials/${id}/revoke`, { method: 'POST' }),
  members: (pid: string) => req<{ data: any[] }>(`/api/v1/projects/${pid}/members`),
}
