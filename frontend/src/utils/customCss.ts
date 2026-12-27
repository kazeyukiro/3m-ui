export interface SavedCss {
  css: string;
  enabled: boolean;
}

export const MAX_CSS_BYTES = 256 * 1024;
export const EMPTY_CSS: SavedCss = { css: '', enabled: false };

export function cssStorageKey(basePath: string, username: string) {
  return '3m-ui-custom-css:' + JSON.stringify([basePath, username]);
}

export function fitsCssLimit(css: string) {
  return css.length <= MAX_CSS_BYTES && new TextEncoder().encode(css).length <= MAX_CSS_BYTES;
}

export function loadCss(key: string): SavedCss {
  try {
    const value = JSON.parse(localStorage.getItem(key) || 'null');
    if (typeof value?.css === 'string' && fitsCssLimit(value.css)) {
      return { css: value.css, enabled: value.enabled === true };
    }
  } catch {
    // Missing browser storage or damaged settings must not prevent sign-in.
  }
  return EMPTY_CSS;
}

export function saveCss(key: string, next: SavedCss): boolean {
  if (!fitsCssLimit(next.css)) return false;
  try {
    if (next.css) localStorage.setItem(key, JSON.stringify(next));
    else localStorage.removeItem(key);
    return true;
  } catch {
    return false;
  }
}

export function activeCss(saved: SavedCss, preview: string | null, safeMode: boolean) {
  if (safeMode) return '';
  return preview ?? (saved.enabled ? saved.css : '');
}
