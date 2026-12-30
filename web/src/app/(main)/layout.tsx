"use client";

import type { ReactNode } from "react";
import * as React from "react";

import { LogOutIcon } from "lucide-react";

import { RootKitBrand } from "@/components/rootkit-logo";
import { t } from "@/i18n";
import { signOut } from "@/lib/api-fetch";
import { auth } from "@/lib/auth";

// RootKit shell: a slim top bar (brand + sign out) over one full-screen workspace.
// The other console pages stay reachable by URL but have no menu entry.
export default function Layout({ children }: Readonly<{ children: ReactNode }>) {
  // Client-side auth gate: no token → bounce to /login; render nothing until confirmed.
  const [authed, setAuthed] = React.useState(false);
  React.useEffect(() => {
    if (auth.getToken()) {
      setAuthed(true);
    } else {
      auth.clearToken();
      window.location.href = "/login";
    }
  }, []);

  if (!authed) return null;

  return (
    <div className="flex h-dvh flex-col overflow-hidden">
      <header className="border-border/70 flex h-12 shrink-0 items-center justify-between border-b px-4">
        <a href="/chat" className="flex items-center" aria-label="RootKit chat">
          <RootKitBrand nameClassName="text-[15px]" />
        </a>
        <button
          type="button"
          onClick={() => void signOut()}
          className="text-muted-foreground hover:text-foreground hover:border-border inline-flex items-center gap-1.5 rounded-lg border border-transparent px-2.5 py-1.5 text-xs transition-colors"
        >
          <LogOutIcon className="size-3.5" />
          {t("Sign out")}
        </button>
      </header>
      <main className="min-h-0 flex-1">{children}</main>
    </div>
  );
}
