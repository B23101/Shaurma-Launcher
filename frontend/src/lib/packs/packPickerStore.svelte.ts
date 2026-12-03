import type { ModTargetPicker } from './modTarget'

export const sharedPackPicker = $state<{ value: ModTargetPicker | null }>({ value: null })
