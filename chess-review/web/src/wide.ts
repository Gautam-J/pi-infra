import { useSyncExternalStore } from 'react'

// The width at which the styles put the board and the panel side by side.
const query = () => window.matchMedia('(min-width: 900px)')

/** Whether the board and the panel stand side by side. */
export function useWide(): boolean {
  return useSyncExternalStore((f) => {
    const q = query()
    q.addEventListener('change', f)
    return () => q.removeEventListener('change', f)
  }, () => query().matches)
}
