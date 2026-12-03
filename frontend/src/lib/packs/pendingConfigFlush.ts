
import { App } from '../wails'
import type { InstanceConfig } from '../types'

const pending = new Map<string, InstanceConfig>()

// Register a config that needs saving before the next launch.
export function registerPendingConfig(packId: string, cfg: InstanceConfig) {
  pending.set(packId, { ...cfg })
}

// Remove a pack from pending (e.g. after it's been saved).
export function clearPendingConfig(packId: string) {
  pending.delete(packId)
}

// Flush all pending configs to disk immediately.
export async function flushAllPendingConfigs(): Promise<void> {
  const entries = [...pending.entries()]
  pending.clear()
  for (const [id, cfg] of entries) {
    try {
      await App.SaveInstanceConfig(cfg)
    } catch {
    }
  }
}
