"use client";

import * as React from "react";

import { PlusIcon, Trash2Icon } from "lucide-react";

import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

// 动态增减字段：重复内容做成独立信息组，增删时元素自动补位。
// 删除走「先标退出态，动画结束后真删」的两段式，新增直接进场动画。

export type DynamicListItem<T> = {
  key: string;
  value: T;
  exiting?: boolean;
};

export type DynamicListHelpers = {
  remove: () => void;
};

export type DynamicListProps<T> = {
  items: T[];
  onChange: (items: T[]) => void;
  /** 由条目生成稳定 key（增删动画依赖它）。默认取下标。 */
  keyOf?: (item: T, index: number) => string;
  create: () => T;
  render: (item: T, index: number, helpers: DynamicListHelpers) => React.ReactNode;
  addLabel?: React.ReactNode;
  addDisabled?: boolean;
  max?: number;
  className?: string;
  itemClassName?: string;
};

const EXIT_MS = 180;

export function DynamicList<T>({
  items,
  onChange,
  keyOf,
  create,
  render,
  addLabel = "添加一项",
  addDisabled,
  max,
  className,
  itemClassName,
}: DynamicListProps<T>) {
  // 退出态条目：key → true。渲染时叠加退出样式，动画结束后真正移除。
  const [exiting, setExiting] = React.useState<{ key: string; timer: ReturnType<typeof setTimeout> }[]>([]);
  // 定时器回调里要用最新列表（否则会拿调用时的快照写回旧数据）。
  const itemsRef = React.useRef(items);
  itemsRef.current = items;
  const onChangeRef = React.useRef(onChange);
  onChangeRef.current = onChange;

  React.useEffect(
    () => () => {
      exiting.forEach((e) => {
        clearTimeout(e.timer);
      });
    },
    [exiting],
  );

  const markExit = React.useCallback(
    (key: string) => {
      setExiting((prev) => {
        if (prev.some((e) => e.key === key)) return prev;
        const timer = setTimeout(() => {
          setExiting((cur) => cur.filter((e) => e.key !== key));
          const current = itemsRef.current;
          onChangeRef.current(current.filter((it, i) => (keyOf ? keyOf(it, i) : String(i)) !== key));
        }, EXIT_MS);
        return [...prev, { key, timer }];
      });
    },
    [keyOf],
  );

  const rows = items.map((item, index) => {
    const key = keyOf ? keyOf(item, index) : String(index);
    const isExiting = exiting.some((e) => e.key === key);
    return { key, index, item, isExiting };
  });

  const canAdd = !addDisabled && (max == null || items.length < max);

  return (
    <div className={cn("flex flex-col gap-2", className)}>
      {rows.map(({ key, index, item, isExiting }) => (
        <div
          key={key}
          data-exiting={isExiting || undefined}
          className={cn(
            "fade-in-0 slide-in-from-top-1 min-w-0 animate-in rounded-md bg-surface-2/40 transition-[opacity,transform,filter] duration-200 ease-out",
            isExiting && "pointer-events-none scale-[0.99] opacity-0 blur-[0.5px]",
            itemClassName,
          )}
        >
          {render(item, index, {
            remove: () => markExit(key),
          })}
        </div>
      ))}
      {canAdd && (
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="justify-start text-muted-foreground hover:text-foreground"
          disabled={addDisabled}
          onClick={() => onChange([...items, create()])}
        >
          <PlusIcon aria-hidden="true" />
          {addLabel}
        </Button>
      )}
    </div>
  );
}

/** 行内移除按钮（DynamicList.render 里配合 helpers.remove 使用）。 */
export function RemoveRowButton({
  onRemove,
  disabled,
  label = "移除",
  className,
}: {
  onRemove: () => void;
  disabled?: boolean;
  label?: string;
  className?: string;
}) {
  return (
    <Button
      type="button"
      variant="ghost"
      size="icon-sm"
      aria-label={label}
      title={label}
      disabled={disabled}
      onClick={onRemove}
      className={cn("shrink-0 text-muted-foreground hover:text-destructive", className)}
    >
      <Trash2Icon aria-hidden="true" />
    </Button>
  );
}
