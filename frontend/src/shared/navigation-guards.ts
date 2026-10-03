const checks = new Set<() => Promise<boolean>>()

export function registerContextLeaveCheck(check: () => Promise<boolean>) {
  checks.add(check)
  return () => checks.delete(check)
}

export async function confirmContextLeave() {
  for (const check of checks) if (!(await check())) return false
  return true
}
