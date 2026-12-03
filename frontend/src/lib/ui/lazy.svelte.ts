import type { Component } from 'svelte'

export type LazyComponent<T extends Component<any>> = {
  readonly current: T | null
  preload(): Promise<void>
}

/** Компонент, що вантажиться окремим чанком при першому показі. */
export function lazyComponent<T extends Component<any>>(load: () => Promise<{ default: T }>): LazyComponent<T> {
  let component = $state<T | null>(null)
  let pending: Promise<void> | null = null
  const preload = () => {
    pending ??= load().then(
      (m) => { component = m.default },
      (err) => { pending = null; throw err },
    )
    return pending
  }
  return {
    get current() {
      if (!component) void preload().catch(() => {})
      return component
    },
    preload,
  }
}

/** Підвантажує компоненти, поки вікно простоює. */
export function preloadWhenIdle(items: LazyComponent<any>[]) {
  const run = () => { for (const item of items) void item.preload().catch(() => {}) }
  if ('requestIdleCallback' in window) requestIdleCallback(run, { timeout: 5000 })
  else setTimeout(run, 2000)
}
