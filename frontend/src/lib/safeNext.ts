// Guards against open redirects. Only same-origin, root-relative paths pass:
// "//evil.example" and "/\evil.example" are protocol-relative in browsers, and
// a CR or LF could smuggle a header if the value ever reached a server.
export function isSafeInAppPath(raw: string | null | undefined): raw is string {
  if (!raw) return false;
  if (!raw.startsWith("/")) return false;
  if (raw.startsWith("//") || raw.startsWith("/\\")) return false;
  if (/[\r\n]/.test(raw)) return false;
  try {
    return new URL(raw, window.location.origin).origin === window.location.origin;
  } catch {
    return false;
  }
}

/** Returns the path when it is a safe in-app destination, otherwise null. */
export function safeNext(raw: string | null | undefined): string | null {
  return isSafeInAppPath(raw) ? raw : null;
}

// The OAuth round trip leaves the app, so the destination is parked in
// sessionStorage and read back exactly once by the callback page.
const NEXT_KEY = "auth.next";

export function storeNext(path: string | null): void {
  try {
    if (path) sessionStorage.setItem(NEXT_KEY, path);
    else sessionStorage.removeItem(NEXT_KEY);
  } catch {
    // Storage can be unavailable (private mode, quota). Falling back to /wins is fine.
  }
}

export function consumeNext(): string | null {
  try {
    const value = sessionStorage.getItem(NEXT_KEY);
    sessionStorage.removeItem(NEXT_KEY);
    return safeNext(value);
  } catch {
    return null;
  }
}
