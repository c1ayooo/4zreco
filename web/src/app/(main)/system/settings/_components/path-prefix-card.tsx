"use client";

import * as React from "react";

import { Loader2Icon, RouteIcon, ShuffleIcon } from "lucide-react";
import { toast } from "sonner";

import { Note } from "@/components/forms/note";
import { SaveButton, useSaveAction } from "@/components/forms/save-button";
import { ValidatedField } from "@/components/forms/validated-field";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { api } from "@/lib/api";
import type { AdminHardening } from "@/lib/types";

// 路径前缀（issue #34）。保存后服务端立即按新前缀服务；本页 JS 里的前缀是
// 构建期哨兵被替换后的旧值，因此必须用响应里的新前缀跳转，不能调用 withBase。

const PREFIX_RULE = /^\/[A-Za-z0-9_-]{3,64}$/;

export function PathPrefixCard() {
  const [info, setInfo] = React.useState<AdminHardening | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [loadError, setLoadError] = React.useState<string | null>(null);
  const [enabled, setEnabled] = React.useState(false);
  const [prefix, setPrefix] = React.useState("");
  const [password, setPassword] = React.useState("");

  const apply = React.useCallback((v: AdminHardening) => {
    setInfo(v);
    setEnabled(v.path_prefix_enabled);
    setPrefix(v.path_prefix || "");
    setLoadError(null);
  }, []);

  const load = React.useCallback(async () => {
    setLoading(true);
    try {
      apply(await api.adminHardening());
    } catch (e) {
      setLoadError(e instanceof Error ? e.message : "读取加固配置失败");
    } finally {
      setLoading(false);
    }
  }, [apply]);

  React.useEffect(() => {
    void load();
  }, [load]);

  const randomize = () => {
    const buf = new Uint8Array(8);
    crypto.getRandomValues(buf);
    const hex = Array.from(buf, (b) => b.toString(16).padStart(2, "0")).join("");
    setPrefix(`/p-${hex}`);
  };

  // 实时校验：启用状态下前缀必须合法才允许保存。
  const prefixError =
    enabled && !PREFIX_RULE.test(prefix.trim()) ? "前缀必须以 / 开头，只含字母、数字、_ 与 -，长度 3–64" : null;

  const save = async () => {
    if (prefixError) throw new Error("invalid");
    try {
      const r = await api.saveAdminHardening({
        current_password: password,
        path_prefix_enabled: enabled,
        path_prefix: prefix.trim(),
      });
      apply(r.settings);
      setPassword("");
      const wasEnabled = info?.path_prefix_enabled;
      const next = r.settings.path_prefix;
      if (enabled && next) {
        toast.success("路径前缀已启用，正在跳转到新地址…");
        // 用服务端返回的新前缀，不能用旧页面里的 withBase。
        window.location.href = `${next}/`;
        return;
      }
      if (wasEnabled && !enabled) {
        toast.success("路径前缀已关闭，正在返回根路径…");
        window.location.href = "/"; // base-path-allow: 关闭前缀后必须离开旧前缀回到根
        return;
      }
      toast.success("已保存，立即生效");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "保存失败");
      throw e;
    }
  };
  const saveAction = useSaveAction(save);

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <RouteIcon className="size-4 text-muted-foreground" aria-hidden="true" />
          路径前缀
        </CardTitle>
        <CardDescription>
          启用后，管理面的页面、API、SSE 与静态资源只在该前缀下可达，其它路径一律
          404。这是不可发现性而非认证边界；真正的门禁仍是 Host 白名单 + JWT + TOTP。默认关闭。
        </CardDescription>
      </CardHeader>
      <CardContent className="flex flex-1 flex-col gap-4">
        {loading ? (
          <div className="flex items-center gap-2 text-muted-foreground text-sm">
            <Loader2Icon className="size-4 motion-safe:animate-spin" />
            正在读取配置…
          </div>
        ) : loadError ? (
          <div className="space-y-2">
            <p className="text-destructive text-sm">{loadError}</p>
            <Button variant="outline" size="sm" onClick={() => void load()}>
              重试
            </Button>
          </div>
        ) : (
          <>
            <div className="flex items-center justify-between gap-3 rounded-md bg-surface-2/50 p-3">
              <div>
                <div className="font-medium text-sm">启用路径前缀</div>
                <div className="text-muted-foreground text-xs">
                  关闭时管理面在根路径。改动保存后立即生效，需要刷新页面。
                </div>
              </div>
              <Switch
                aria-label="启用路径前缀"
                checked={enabled}
                onCheckedChange={setEnabled}
                disabled={saveAction.busy}
              />
            </div>

            <ValidatedField
              label="前缀"
              htmlFor="path-prefix"
              error={prefixError}
              hint="保留段 /api、/_next、/login、/setup 不可用；关闭前缀时保留配置，便于再次启用。"
            >
              <div className="flex gap-2">
                <Input
                  id="path-prefix"
                  value={prefix}
                  onChange={(e) => setPrefix(e.target.value)}
                  placeholder="/p-0123456789abcdef"
                  className="font-mono"
                  aria-invalid={!!prefixError || undefined}
                  disabled={saveAction.busy || !enabled}
                />
                <Button type="button" variant="outline" onClick={randomize} disabled={saveAction.busy || !enabled}>
                  <ShuffleIcon aria-hidden="true" />
                  随机生成
                </Button>
              </div>
            </ValidatedField>

            {enabled && (
              <div className="rounded-md bg-warning/10 p-3 text-xs">
                保存后当前页面会跳转到 <code className="font-mono">{prefix.trim() || "（未填写）"}/</code>。
                安装器、Docker healthcheck 与监控仍探测根 <code>GET /api/health</code>（唯一豁免）。
              </div>
            )}

            <div className="flex flex-col gap-2 border-hairline border-t pt-3 sm:flex-row sm:items-end">
              <div className="flex-1">
                <Label htmlFor="path-prefix-password" className="mb-1.5">
                  当前管理员密码
                </Label>
                <Input
                  id="path-prefix-password"
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="修改安全边界必须再次验证密码"
                  autoComplete="current-password"
                  disabled={saveAction.busy}
                />
              </div>
              <SaveButton action={saveAction} label="保存" loadingLabel="保存中…" disabled={!password.trim()} />
            </div>

            <Note>
              <p>
                反向代理必须使用不带 URI 的 <code>proxy_pass http://127.0.0.1:8787;</code>，否则前缀会被反代提前剥掉。
              </p>
              <p>其它根路径将返回 404；属于「不可发现性」层，与认证边界相互独立。</p>
            </Note>
          </>
        )}
      </CardContent>
    </Card>
  );
}
