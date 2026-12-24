"use client";

import type * as React from "react";

import { ChevronRightIcon } from "lucide-react";

import { Collapsible, CollapsibleContent, CollapsibleTrigger } from "@/components/ui/collapsible";
import { cn } from "@/lib/utils";

// 卡片描述的「注意事项」收纳：默认只露一行入口，运维知识折叠展开，
// 页面保持短句节奏。信息不丢，噪音不进主视野。

export function Note({
  label = "注意事项",
  children,
  className,
  contentClassName,
}: {
  label?: string;
  children: React.ReactNode;
  className?: string;
  contentClassName?: string;
}) {
  return (
    <Collapsible className={className}>
      <CollapsibleTrigger className="group/note flex w-fit items-center gap-1 rounded text-muted-foreground text-xs outline-none transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring/60">
        <ChevronRightIcon
          aria-hidden="true"
          className="size-3.5 transition-transform group-data-[state=open]/note:rotate-90"
        />
        {label}
      </CollapsibleTrigger>
      <CollapsibleContent>
        <div
          className={cn(
            "mt-2 space-y-1.5 rounded-md bg-surface-2/50 p-3 text-muted-foreground text-xs leading-relaxed",
            contentClassName,
          )}
        >
          {children}
        </div>
      </CollapsibleContent>
    </Collapsible>
  );
}
