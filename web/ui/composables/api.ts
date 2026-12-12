// One place that talks to the server, so components never build a URL or repeat the
// error handling.
export type Project = {
  name: string
  team: string
  owner: string
  phase: string
  message?: string
}

export type MemberRow = { name: string; handle: string; role: string; phase: string }
export type RepositoryRow = {
  name: string; mode: string; fullName?: string; upstream?: string; phase: string; message?: string
}
export type AgentRow = {
  name: string; template: string; harness: string; phase: string
  revision?: string; sshPort?: number; message?: string
}
export type RoomRow = { name: string; alias?: string; phase: string; invited: number }
export type CapabilityRow = { name: string; phase: string; hash?: string }

export type ProjectDetail = {
  project: Project
  members: MemberRow[] | null
  repositories: RepositoryRow[] | null
  agents: AgentRow[] | null
  rooms: RoomRow[] | null
  capabilities: CapabilityRow[] | null
}

export type Me = {
  username: string
  email: string
  groups: string[]
  projects: string[]
}

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

async function call<T>(path: string, init: RequestInit = {}): Promise<T> {
  const res = await fetch(path, {
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    ...init,
  })
  if (res.status === 204) return undefined as T
  const text = await res.text()
  const body = text ? JSON.parse(text) : {}
  if (!res.ok) {
    throw new ApiError(res.status, body.error ?? `the server answered ${res.status}`)
  }
  return body as T
}

export const useApi = () => ({
  me: () => call<Me>('/api/me'),
  projects: () => call<{ projects: Project[] }>('/api/projects').then((r) => r.projects ?? []),
  project: (name: string) =>
    call<ProjectDetail>(`/api/projects/${encodeURIComponent(name)}`),
  addProject: (p: { name: string; team: string; owner: string }) =>
    call<Project>('/api/projects', { method: 'POST', body: JSON.stringify(p) }),
  removeProject: (name: string) =>
    call<void>(`/api/projects/${encodeURIComponent(name)}`, { method: 'DELETE' }),
})
