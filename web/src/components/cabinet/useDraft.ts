import { onMounted, onUnmounted, ref, shallowRef, watch } from 'vue'
import { onBeforeRouteLeave, onBeforeRouteUpdate } from 'vue-router'
import { requestError } from '../../api/identity'
import type { Run } from './cabinet'

export type SaveStatus = 'idle' | 'dirty' | 'saved' | 'loaded'
export type DraftInfo = {
  revision?: number
  updatedAt?: string
  updatedBy?: string
}
export const copyTitle = (title: string) => [...title.trim()].slice(0, 248).join('') + ' (копия)'

export function useDraft<T extends DraftInfo>(options: {
  initial?: T
  run: Run
  fields: () => unknown
  valid: () => boolean
  read: () => Promise<T | undefined>
  write: (revision: number, confirm: boolean) => Promise<T | undefined>
  restore: (number: number, revision: number) => Promise<T | undefined>
  apply: (value: T, reloaded: boolean) => void
  copy: () => Promise<string>
}) {
  const last = shallowRef(options.initial)
  // null means the server rejected the write but its current revision is still unknown.
  const conflict = shallowRef<T | null>()
  const dirty = ref(false)
  const saving = ref(false)
  const status = ref<SaveStatus>('idle')
  const error = ref('')
  const confirming = ref(false)
  let generation = 0
  let applying = false
  let disposed = false
  let timer: number | undefined
  let pending: Promise<void> | undefined

  function schedule() {
    window.clearTimeout(timer)
    if (conflict.value === undefined && !disposed) timer = window.setTimeout(() => save(), 1200)
  }

  function warn(event: BeforeUnloadEvent) {
    if (dirty.value) event.preventDefault()
  }
  async function flush() {
    if (pending) await pending
    if (dirty.value && !error.value && conflict.value === undefined && !confirming.value)
      await save()
  }
  async function leave() {
    await flush()
    return !dirty.value || window.confirm('Изменения не сохранены. Уйти со страницы и потерять их?')
  }

  if (options.initial) {
    onBeforeRouteLeave(leave)
    onBeforeRouteUpdate(leave)
    onMounted(() => {
      window.addEventListener('beforeunload', warn)
      watch(
        options.fields,
        () => {
          if (applying) return
          generation++
          dirty.value = true
          confirming.value = false
          status.value = 'dirty'
          schedule()
        },
        { deep: true, flush: 'sync' },
      )
    })
    onUnmounted(() => {
      disposed = true
      window.clearTimeout(timer)
      window.removeEventListener('beforeunload', warn)
    })
  }

  function failed(reason: unknown) {
    if (disposed) return
    if (reason instanceof Response && [401, 403, 404].includes(reason.status)) {
      void options.run(async () => {
        throw reason
      }, '')
      return
    }
    error.value =
      reason instanceof Response && reason.status === 400
        ? 'Проверьте введённые данные и доступность выбранных настроек.'
        : requestError(reason)
  }

  function apply(value: T, reloaded: boolean) {
    applying = true
    try {
      options.apply(value, reloaded)
      dirty.value = false
      conflict.value = undefined
    } finally {
      applying = false
    }
  }

  async function latest() {
    const value = await options.read()
    if (!value?.revision) throw new Error()
    return value
  }

  async function reload() {
    const sent = generation
    saving.value = true
    error.value = ''
    try {
      const value = await latest()
      if (disposed) return
      if (conflict.value === null || sent !== generation) {
        conflict.value = value
        return
      }
      last.value = value
      apply(value, true)
      status.value = 'loaded'
    } catch (reason) {
      failed(reason)
    } finally {
      saving.value = false
    }
  }

  async function persist(confirm: boolean, version?: number) {
    window.clearTimeout(timer)
    confirming.value = false
    if (disposed || conflict.value !== undefined || !last.value?.revision) return
    if (!options.valid()) {
      error.value = 'Проверьте заполнение полей.'
      return
    }
    const sent = generation
    saving.value = true
    error.value = ''
    try {
      const value = version
        ? await options.restore(version, last.value.revision)
        : await options.write(last.value.revision, confirm)
      if (version && !value) throw new Error()
      if (disposed) return
      if (!value) {
        confirming.value = sent === generation
        return
      }
      if (!value.revision) throw new Error()
      // A later edit needs the new revision but must keep its own fields.
      last.value = value
      if (version && sent !== generation) {
        conflict.value = value
      } else if (sent === generation) {
        apply(value, !!version)
        status.value = 'saved'
      }
    } catch (reason) {
      if (disposed) return
      if (reason instanceof Response && reason.status === 409) {
        conflict.value = null
        try {
          conflict.value = await latest()
        } catch (readError) {
          failed(readError)
        }
      } else failed(reason)
    } finally {
      saving.value = false
      if (sent !== generation) schedule()
    }
  }

  function save(confirm = false) {
    pending ??= persist(confirm).finally(() => {
      pending = undefined
    })
    return pending
  }

  function restore(number: number) {
    if (dirty.value || saving.value || pending || conflict.value !== undefined) return
    pending = persist(false, number).finally(() => {
      pending = undefined
    })
    return pending
  }

  function copy() {
    window.clearTimeout(timer)
    confirming.value = false
    return options.run(async () => {
      const sent = generation
      const target = await options.copy()
      if (sent !== generation || disposed) return
      dirty.value = false
      return target
    }, '')
  }

  return {
    last,
    conflict,
    dirty,
    saving,
    status,
    error,
    confirming,
    save,
    flush,
    reload,
    restore,
    copy,
  }
}
