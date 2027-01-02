export type OnboardingStep = 'task' | 'agent' | 'scenario' | 'test' | 'publish'

export type OnboardingProgress = {
  taskId?: string
  agentId?: string
  scenarioId?: string
  step?: OnboardingStep
  testedAgentRevision?: number
  testedScenarioRevision?: number
}

const steps: OnboardingStep[] = ['task', 'agent', 'scenario', 'test', 'publish']

function progressKey(org: string, email: string) {
  return 'onboarding:v1:' + org + ':' + email
}

function skippedKey(org: string, email: string) {
  return 'onboarding-skipped:v1:' + org + ':' + email
}

export function readOnboardingProgress(org: string, email: string): OnboardingProgress | undefined {
  try {
    const value = JSON.parse(localStorage.getItem(progressKey(org, email)) ?? 'null') as unknown
    if (!value || typeof value !== 'object') return
    const source = value as Record<string, unknown>
    const text = (key: string) => (typeof source[key] === 'string' ? source[key] : undefined)
    const revision = (key: string) => {
      const value = source[key]
      return typeof value === 'number' && Number.isInteger(value) && value > 0 ? value : undefined
    }
    const step = steps.includes(source.step as OnboardingStep)
      ? (source.step as OnboardingStep)
      : undefined
    const progress: OnboardingProgress = {
      taskId: text('taskId'),
      agentId: text('agentId'),
      scenarioId: text('scenarioId'),
      step,
      testedAgentRevision: revision('testedAgentRevision'),
      testedScenarioRevision: revision('testedScenarioRevision'),
    }
    if (!progress.taskId && !progress.agentId && !progress.scenarioId) return
    return progress
  } catch {
    return
  }
}

export function writeOnboardingProgress(org: string, email: string, progress: OnboardingProgress) {
  try {
    localStorage.setItem(progressKey(org, email), JSON.stringify(progress))
  } catch {
    // The drafts are still saved by the usual operations.
  }
}

export function clearOnboardingProgress(org: string, email: string) {
  try {
    localStorage.removeItem(progressKey(org, email))
  } catch {
    // Nothing else to clear.
  }
}

export function isOnboardingSkipped(org: string, email: string) {
  try {
    return localStorage.getItem(skippedKey(org, email)) === '1'
  } catch {
    return false
  }
}

export function skipOnboarding(org: string, email: string) {
  try {
    localStorage.setItem(skippedKey(org, email), '1')
  } catch {
    // The wizard stays hidden for this visit.
  }
}
