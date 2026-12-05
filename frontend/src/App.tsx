import { useEffect, useRef } from "react";
import { Outlet, useLocation } from "react-router";
import { Sidebar } from "@/components/Sidebar";
import { PublicFooter } from "@/components/PublicFooter";
import { TermsConsentGate } from "@/components/TermsConsentGate";
import { SearchPalette } from "@/components/search/SearchPalette";
import { useSearchShortcut } from "@/hooks/useSearchShortcut";
import { useUIStore } from "@/stores/ui";
import { useAuthStore } from "@/stores/auth";
import { useSetTimezoneMutation } from "@/hooks/queries/useUserQuery";
import { detectTimezone } from "@/lib/reminders";

// Streaks and the weekly prompt count days in the user's own zone. Send the
// browser's zone once per session when none is stored; only_if_unset means a
// stored zone is never overwritten, so travelling does not move anything.
function useTimezoneBootstrap() {
  const user = useAuthStore((s) => s.user);
  const accessToken = useAuthStore((s) => s.accessToken);
  const { mutate } = useSetTimezoneMutation();
  const sent = useRef(false);

  useEffect(() => {
    if (sent.current || !user || !accessToken || !user.email_verified) return;
    if (user.timezone) return;
    const timezone = detectTimezone();
    if (!timezone) return;
    sent.current = true;
    mutate({ timezone, only_if_unset: true });
  }, [user, accessToken, mutate]);
}

// A record opened from search lands keyboard and screen reader users at the
// start of the page they asked for, not on the control that opened the palette.
function useFocusMainAfterSearch() {
  const location = useLocation();
  const mainRef = useRef<HTMLElement>(null);
  const fromSearch = (location.state as { fromSearch?: unknown } | null)?.fromSearch === true;

  useEffect(() => {
    if (fromSearch) mainRef.current?.focus();
  }, [location.key, fromSearch]);

  return mainRef;
}

export default function App() {
  const theme = useUIStore((s) => s.theme);
  const resolvedTheme = useUIStore((s) => s.resolvedTheme)();
  useTimezoneBootstrap();
  useSearchShortcut();
  const mainRef = useFocusMainAfterSearch();

  useEffect(() => {
    document.documentElement.setAttribute("data-theme", resolvedTheme);
  }, [resolvedTheme]);

  useEffect(() => {
    if (theme !== "system") return;

    const mq = window.matchMedia("(prefers-color-scheme: dark)");
    const handler = () => {
      const resolved = mq.matches ? "dark" : "light";
      document.documentElement.setAttribute("data-theme", resolved);
    };
    mq.addEventListener("change", handler);
    return () => mq.removeEventListener("change", handler);
  }, [theme]);

  return (
    <div className="flex min-h-screen bg-[var(--bg-base)]">
      <a
        href="#main-content"
        className="sr-only focus:not-sr-only focus:fixed focus:left-4 focus:top-4 focus:z-[60]
          focus:rounded-[var(--radius-md)] focus:bg-[var(--accent-default)] focus:px-4 focus:py-2
          focus:text-sm focus:font-medium focus:text-white print:hidden"
      >
        Skip to main content
      </a>
      <Sidebar />
      <div className="flex min-w-0 flex-1 flex-col lg:ml-[var(--sidebar-width)] print:ml-0">
        <main id="main-content" ref={mainRef} tabIndex={-1} className="focus:outline-none">
          <Outlet />
        </main>
        <PublicFooter className="mt-auto print:hidden" />
      </div>
      <TermsConsentGate />
      <SearchPalette />
    </div>
  );
}
