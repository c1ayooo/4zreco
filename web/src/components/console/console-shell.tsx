"use client";

import type * as React from "react";

import { ConsoleMobileNav } from "./console-mobile-nav";
import { ConsoleRail } from "./console-rail";

export function ConsoleShell({ children }: { children: React.ReactNode }) {
  return (
    <div className="c-app">
      <ConsoleRail />
      <div className="c-body">{children}</div>
      <ConsoleMobileNav />
    </div>
  );
}
