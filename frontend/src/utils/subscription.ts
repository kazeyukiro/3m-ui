export function withTarget(base: string, target: string) {
  if (!base) return '';
  const join = base.includes('?') ? '&' : '?';
  return `${base}${join}target=${target}`;
}

// Keep the target, custom path and any existing escapes inside the nested URL.
export function shadowrocketDeepLink(subscription: string) {
  return subscription ? `shadowrocket://add/${encodeURIComponent(subscription)}` : '';
}
