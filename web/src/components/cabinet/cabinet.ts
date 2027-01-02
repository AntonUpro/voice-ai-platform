import type { RouteLocationNormalizedLoaded } from 'vue-router'
import { identity } from '../../api/identity'
import type {
  V1Organization,
  V1Scenario,
  V1ListScenariosResponse,
  V1Agent,
  V1AgentModel,
  V1UserSession,
  V1ListAuditEventsResponse,
  V1Invitation,
  V1Member,
  V1OwnershipTransfer,
} from '../../api/generated/Api'

export type Organization = Required<V1Organization>
export type Invitation = Required<V1Invitation>
export type Member = Required<V1Member>

export type Run = (
  action: () => Promise<Response | string | void>,
  message: string,
  destination?: string,
) => Promise<void>
export const roles: Record<string, string> = {
  owner: 'Владелец',
  admin: 'Администратор',
  operator: 'Оператор',
  viewer: 'Наблюдатель',
}
export function canManage(role: string) {
  return role === 'owner' || role === 'admin'
}
export function settings(id: string) {
  return '/app/organizations/' + id + '/settings'
}

export async function loadCabinet(
  route: RouteLocationNormalizedLoaded,
  signal: AbortSignal,
  pageToken?: string,
) {
  const id = route.params.organizationId
  const page = route.name
  const params = { signal, cache: 'no-store' as const }
  const { data: profile } = await identity.identityServiceGetProfile(params)
  if (!profile?.name || !profile.email) throw new Error()
  const { data } = await identity.identityServiceListOrganizations(params)
  const organizations = (data.organizations ?? []) as Organization[]
  const active = organizations.filter((o) => o.status === 'active')
  const current = active.find((o) => o.id === id)
  let invitations: Invitation[] = []
  let members: Member[] = []
  let transfer: Required<V1OwnershipTransfer> | undefined
  let sessions: V1UserSession[] = []
  let models: V1AgentModel[] = []
  let scenarios: V1ListScenariosResponse = {}
  let scenario: V1Scenario | undefined
  let agents: V1Agent[] = []
  let agent: V1Agent | undefined
  let audit: V1ListAuditEventsResponse = {}
  if (page === 'profile') {
    sessions = (await identity.identityServiceListSessions(params)).data.sessions ?? []
  } else if (page === 'scenarios' && current) {
    const scenarioId = String(route.params.scenarioId ?? '')
    if (current.role === 'viewer' || !scenarioId || scenarioId === 'archive' || scenarioId === 'templates') {
      scenarios = (
        await identity.scenarioServiceListScenarios(
          current.id,
          { archived: scenarioId === 'archive' },
          params,
        )
      ).data
    } else {
      try {
        scenario = (await identity.scenarioServiceGetScenario(current.id, scenarioId, params)).data
          .scenario
      } catch (reason) {
        if (!(reason instanceof Response && reason.status === 404)) throw reason
      }
    }
  } else if (page === 'agents' && current) {
    models = (await identity.agentServiceGetModelCatalog(current.id, params)).data.models ?? []
    const agentId = String(route.params.agentId ?? '')
    if (!agentId || agentId === 'archive') {
      agents =
        (
          await identity.agentServiceListAgents(
            current.id,
            { archived: agentId === 'archive' },
            params,
          )
        ).data.agents ?? []
    } else if (agentId !== 'new') {
      try {
        agent = (await identity.agentServiceGetAgent(current.id, agentId, params)).data.agent
      } catch (reason) {
        if (!(reason instanceof Response && reason.status === 404)) throw reason
      }
    }
  } else if (page === 'onboarding' && current && canManage(current.role)) {
    const [catalog, listAgents, listScenarios] = await Promise.all([
      identity.agentServiceGetModelCatalog(current.id, params),
      identity.agentServiceListAgents(current.id, {}, params),
      identity.scenarioServiceListScenarios(current.id, {}, params),
    ])
    models = catalog.data.models ?? []
    agents = listAgents.data.agents ?? []
    scenarios = listScenarios.data
  } else if (page === 'audit' && current && canManage(current.role)) {
    audit = (
      await identity.identityServiceListAuditEvents(current.id, { pageToken, pageSize: 10 }, params)
    ).data
  } else if (page === 'organizations') {
    invitations =
      ((await identity.identityServiceListIncomingInvitations(params)).data
        .invitations as Invitation[]) ?? []
  } else if (current && canManage(current.role)) {
    const id = current.id
    const staff = page === 'members'
    if (page === 'cabinet') {
      const [listAgents, listScenarios] = await Promise.all([
        identity.agentServiceListAgents(id, {}, params),
        identity.scenarioServiceListScenarios(id, {}, params),
      ])
      agents = listAgents.data.agents ?? []
      scenarios = listScenarios.data
    }
    if (staff || current.role === 'owner') {
      members =
        ((await identity.identityServiceListMembers(id, params)).data.members as Member[]) ?? []
    }
    if (staff) {
      invitations =
        ((await identity.identityServiceListInvitations(id, params)).data
          .invitations as Invitation[]) ?? []
    } else {
      transfer = (await identity.identityServiceGetOwnershipTransfer(id, params)).data.transfer as
        Required<V1OwnershipTransfer> | undefined
    }
  }
  return {
    profile: { name: profile.name, email: profile.email },
    sessions,
    audit,
    scenarios,
    scenario,
    agents,
    models,
    agent,
    organizations,
    active,
    current,
    members,
    invitations,
    transfer,
  }
}
export type Cabinet = Awaited<ReturnType<typeof loadCabinet>>

export const ownershipRestriction =
  'Пока вы владеете хотя бы одной организацией, удалить учётную запись нельзя. Передайте владение администратору или дождитесь постановки организации в очередь на очистку. После запроса удаления владение сохраняется до постановки в очередь по истечении 30 дней.'
