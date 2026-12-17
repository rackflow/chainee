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

export type BudgetRow = {
  name: string; amount: number | null; policy: string
  phase: string; consumption: number; message?: string
  unit?: string; weekly?: number | null; monthly?: number | null; yearly?: number | null
}
export type BudgetLine = { project: string; budget: BudgetRow }
export type Team = { name: string; owner: string }
export type AdminProject = { name: string; team: string; phase: string }
export type AdminMember = {
  project: string; name: string; handle: string; role: string; phase: string
}
export type Administration = {
  projects: AdminProject[] | null; members: AdminMember[] | null
}
export type UserRow = {
  handle: string; role: string; phase: string; project: string
}

export type ProjectSummary = {
  name: string; team: string; phase: string
  members: number; repositories: number; agents: number
  budget?: number | null
}
export type Attention = {
  project: string; kind: string; name: string; phase: string; message?: string
}
export type Chat = {
  project: string; room: string; alias?: string; roomId?: string; phase: string; agents?: string[]
}
export type Overview = {
  projects: ProjectSummary[] | null; attention: Attention[] | null; chats?: Chat[] | null
}

export type SpecRef = { layer: string; url: string; ref?: string; path?: string }
export type AgentDetail = {
  name: string; template: string; harness: string; phase: string
  message?: string; revision?: string; specHash?: string; sshPort?: number
  templateSpecs: SpecRef[]; specs: SpecRef[]
}
export type AuditEvent = {
  at: string; who: string; action: string; kind: string; name: string; details?: string
}
export type AuditEntry = { project: string; event: AuditEvent }
export type CatalogEntry = { name: string; detail?: string; model?: string; specs?: SpecRef[] }
export type Catalog = { templates: CatalogEntry[] | null; harnesses: CatalogEntry[] | null }

export type ProjectDetail = {
  project: Project
  members: MemberRow[] | null
  repositories: RepositoryRow[] | null
  agents: AgentRow[] | null
  rooms: RoomRow[] | null
  capabilities: CapabilityRow[] | null
  budgets: BudgetRow[] | null
}

export type Me = {
  username: string
  email: string
  groups: string[]
  projects: string[]
}

const p = (s: string) => encodeURIComponent(s)

export class ApiError extends Error {
  status: number
  constructor(status: number, message: string) {
    super(message)
    this.status = status
  }
}

// The session is held by the server and can end while a tab sits open. When it does,
// every call answers 401 and the right move is not an error banner over stale data:
// it is to go back to the front door, which will ask for a sign-in again.
let leaving = false
function sessionEnded() {
  if (leaving) return
  leaving = true
  window.location.assign('/?ended=1')
}

async function call<T>(path: string, init: RequestInit = {}): Promise<T> {
  const res = await fetch(path, {
    credentials: 'same-origin',
    headers: { 'Content-Type': 'application/json' },
    ...init,
  })
  if (res.status === 401) {
    sessionEnded()
    throw new ApiError(401, 'your session ended')
  }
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
  overview: () => call<Overview>('/api/overview'),
  project: (name: string) =>
    call<ProjectDetail>(`/api/projects/${encodeURIComponent(name)}`),
  catalog: () => call<Catalog>('/api/catalog'),
  teams: () => call<{ teams: Team[] }>('/api/teams').then((r) => r.teams ?? []),
  administration: () => call<Administration>('/api/administration'),
  allBudgets: () => call<{ budgets: BudgetLine[] }>('/api/budgets').then((r) => r.budgets ?? []),
  addTeam: (t: { name: string; owner: string }) =>
    call<Team>('/api/teams', { method: 'POST', body: JSON.stringify(t) }),

  addMember: (project: string, handle: string, role: string) =>
    call(`/api/projects/${p(project)}/members`, { method: 'POST', body: JSON.stringify({ handle, role }) }),
  setMemberRole: (project: string, name: string, role: string) =>
    call(`/api/projects/${p(project)}/members/${p(name)}`, { method: 'PATCH', body: JSON.stringify({ role }) }),

  addRepository: (project: string, body: { name: string; mode: string; url?: string }) =>
    call(`/api/projects/${p(project)}/repositories`, { method: 'POST', body: JSON.stringify(body) }),

  addAgent: (project: string, body: { name: string; template: string; harness: string; capabilities: string[] }) =>
    call(`/api/projects/${p(project)}/agents`, { method: 'POST', body: JSON.stringify(body) }),
  agent: (project: string, name: string) =>
    call<AgentDetail>(`/api/projects/${p(project)}/agents/${p(name)}`),
  setAgentSpecs: (project: string, name: string, specs: SpecRef[]) =>
    call<AgentDetail>(`/api/projects/${p(project)}/agents/${p(name)}/specs`, {
      method: 'PATCH', body: JSON.stringify({ specs }),
    }),
  audit: (project: string) =>
    call<{ events: AuditEvent[] }>(`/api/projects/${p(project)}/audit`).then((r) => r.events ?? []),
  allAudit: () =>
    call<{ events: AuditEntry[] }>('/api/audit').then((r) => r.events ?? []),

  addBudget: (project: string, body: {
    name: string; amount?: number | null; policy: string
    unit?: string; weekly?: number | null; monthly?: number | null; yearly?: number | null
  }) =>
    call(`/api/projects/${p(project)}/budgets`, { method: 'POST', body: JSON.stringify(body) }),
  setBudget: (project: string, name: string, body: {
    amount: number | null; policy: string
    unit?: string; weekly?: number | null; monthly?: number | null; yearly?: number | null
  }) =>
    call(`/api/projects/${p(project)}/budgets/${p(name)}`, { method: 'PATCH', body: JSON.stringify(body) }),

  // one call for the four kinds: the path says which, and the core decides what may
  // be deleted at all
  remove: (project: string, kind: string, name: string) =>
    call(`/api/projects/${p(project)}/${kind}/${p(name)}`, { method: 'DELETE' }),
  addProject: (p: { name: string; team: string; owner: string }) =>
    call<Project>('/api/projects', { method: 'POST', body: JSON.stringify(p) }),
  removeProject: (name: string) =>
    call<void>(`/api/projects/${encodeURIComponent(name)}`, { method: 'DELETE' }),
})
