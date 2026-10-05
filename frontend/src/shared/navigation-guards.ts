const checks = new Set<() => Promise<boolean>>()
const inputSynchronizers = new Set<() => void>()

export function registerInputSynchronizer(sync: () => void) {
  inputSynchronizers.add(sync)
  return () => inputSynchronizers.delete(sync)
}

export function flushPendingInputs() {
  for (const sync of inputSynchronizers) sync()
}

export function registerContextLeaveCheck(check: () => Promise<boolean>) {
  checks.add(check)
  return () => checks.delete(check)
}

export async function confirmContextLeave() {
  flushPendingInputs()
  for (const check of checks) if (!(await check())) return false
  return true
}
