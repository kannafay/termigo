import { t } from '../i18n.ts'
import { message } from '../errors.ts'
import { computed, onScopeDispose, shallowReactive, shallowRef, watch } from 'vue'
import {
  searchProject,
  type DirectoryReader,
  type Match,
  type Result,
  type Replacement,
} from '../editor/projectSearch.ts'
import type { ProjectFiles } from './useProjectFiles.ts'
import type { TextAPI } from './useRemoteText.ts'

export function useProjectSearch(
  root: string,
  session: () => string,
  files: ProjectFiles,
  api: Pick<TextAPI, 'ReadRemoteText'> & { RemoteDirectory: DirectoryReader },
) {
  const term = shallowRef('')
  const replacement = shallowRef('')
  const matchCase = shallowRef(false)
  const wholeWord = shallowRef(false)
  const replacing = shallowRef(false)
  const running = shallowRef(false)
  const status = shallowRef('')
  const error = shallowRef('')
  const results = shallowRef<Awaited<ReturnType<typeof searchProject>>>()
  const report = shallowRef<Awaited<ReturnType<ProjectFiles['replace']>>>()
  const excluded = shallowReactive(new Set<Match>())
  const confirmation = shallowRef<Replacement[]>()
  let generation = 0
  let pending: { cancel?: () => unknown } | undefined
  let searchedSession = ''

  function stop() {
    generation++
    void pending?.cancel?.()
    pending = undefined
    running.value = false
    status.value = ''
  }

  function reset() {
    stop()
    confirmation.value = undefined
    results.value = undefined
    report.value = undefined
    error.value = ''
    excluded.clear()
  }

  watch([term, matchCase, wholeWord, session], reset, { flush: 'sync' })
  onScopeDispose(stop)

  async function search() {
    if (running.value || files.saving.value || !session() || !term.value) return
    reset()
    const id = session()
    searchedSession = id
    const run = generation
    const stopped = () => run !== generation || session() !== id
    running.value = true
    status.value = t('正在搜索…')
    try {
      const data = await searchProject(
        root,
        { term: term.value, matchCase: matchCase.value, wholeWord: wholeWord.value },
        {
          list: (path) => (pending = api.RemoteDirectory(id, path)),
          read: (path, name) => (pending = api.ReadRemoteText(id, path, name)),
          lookup: files.lookup,
          stopped,
        },
        (scanned, count) => {
          status.value = t('已搜索 {0} 个文件 · {1} 处匹配', scanned, count)
        },
      )
      if (!stopped()) results.value = data
    } catch (e) {
      if (!stopped()) error.value = message(e)
    } finally {
      if (!stopped()) {
        pending = undefined
        running.value = false
        status.value = ''
      }
    }
  }

  const eligible = computed(() => {
    const items: Replacement[] = []
    for (const result of results.value?.results ?? []) {
      if (result.readOnly) continue
      const hits = result.matches.filter((hit) => hit.value !== replacement.value)
      if (hits.length) items.push({ result, hits })
    }
    return items
  })
  const plan = computed(() =>
    eligible.value.flatMap(({ result, hits }) => {
      const selected = hits.filter((hit) => !excluded.has(hit))
      return selected.length ? [{ result, hits: selected }] : []
    }),
  )
  const allSelected = computed(
    () =>
      eligible.value.length > 0 &&
      eligible.value.every((item) => item.hits.every((hit) => !excluded.has(hit))),
  )
  function selectAll(check: boolean) {
    excluded.clear()
    if (!check) for (const item of eligible.value) for (const hit of item.hits) excluded.add(hit)
  }

  const total = computed(() => plan.value.reduce((count, item) => count + item.hits.length, 0))

  function open(result: Result, hit: Match) {
    if (running.value || files.replacing.value || searchedSession !== session()) return
    files.open({ session: searchedSession, path: result.path, name: result.name }, hit)
  }

  async function apply(edited: (id: number, text: string) => void) {
    const jobs = confirmation.value
    if (!jobs?.length || files.saving.value || searchedSession !== session()) return
    confirmation.value = undefined
    const run = generation
    try {
      const outcome = await files.replace(jobs, replacement.value, edited, (index) => {
        status.value = t('正在替换 {0}/{1}', index, jobs.length)
      })
      if (run !== generation && !outcome.interrupted) return
      report.value = outcome
      results.value = undefined
      excluded.clear()
    } catch (e) {
      error.value = message(e)
    } finally {
      status.value = ''
    }
  }

  return {
    term,
    replacement,
    matchCase,
    wholeWord,
    replacing,
    running,
    status,
    error,
    results,
    report,
    excluded,
    confirmation,
    eligible,
    plan,
    total,
    selectAll,
    allSelected,
    open,
    apply,
    search,
    stop,
  }
}
