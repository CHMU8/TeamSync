/** Only restore app paths; never accept an external or authentication destination. */
export function loginDestination(value: unknown): string {
  const unsafe = (text: string) => [...text].some((char) => char === '\\' || char.charCodeAt(0) <= 32)
  if (typeof value !== 'string' || !value.startsWith('/') || value.startsWith('//') || unsafe(value))
    return '/projects'
  try {
    const decoded = decodeURIComponent(value)
    if (decoded.startsWith('//') || unsafe(decoded) || /^\/(login|register)(?:[/?#]|$)/.test(decoded))
      return '/projects'
    return value
  } catch {
    return '/projects'
  }
}
