"use client";

import * as React from "react";

import { Loader2Icon, SaveIcon, ShieldCheckIcon } from "lucide-react";
import { toast } from "sonner";

import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
import { Textarea } from "@/components/ui/textarea";
import { api } from "@/lib/api";
import type { AdminHardening } from "@/lib/types";

// 管理面加固：Host 白名单（issue #34）。
// 保存属于安全边界变更，必须再次输入当前管理员密码；启用时若当前访问 Host
// 不在新列表内，后端会拒绝保存，需显式勾选“确认排除当前 Host”。
export function HostAllowlistCard() {
  const [info, setInfo] = React.useState<AdminHardening | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [loadError, setLoadError] = React.useState<string | null>(null);
  const [enabled, setEnabled] = React.useState(false);
  const [allowlist, setAllowlist] = React.useState("");
  const [password, setPassword] = React.useState("");
  const [confirmExclude, setConfirmExclude] = React.useState(false);
  const [saving, setSaving] = React.useState(false);

  const apply = React.useCallback((v: AdminHardening) => {
    setInfo(v);
    setEnabled(v.host_allow_enabled);
    setAllowlist(v.host_allowlist || "");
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

  const save = async () => {
    if (!password.trim()) {
      toast.error("请输入当前管理员密码");
      return;
    }
    setSaving(true);
    try {
      const r = await api.saveAdminHardening({
        current_password: password,
        host_allow_enabled: enabled,
        host_allowlist: allowlist,
        confirm_exclude_current: confirmExclude,
      });
      apply({ ...r.settings, current_host: r.current_host });
      setPassword("");
      setConfirmExclude(false);
      toast.success("Host 白名单已保存，立即生效");
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "保存失败");
    } finally {
      setSaving(false);
    }
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2 text-base">
          <ShieldCheckIcon className="size-4" />
          Host 白名单
        </CardTitle>
        <CardDescription>
          只接受列出的域名 / IP / CIDR，拒绝 DNS rebinding 与直接使用 IP 访问。默认关闭。
          可信反代可通过 <code className="text-xs">X-Forwarded-Host</code> 传递原始 Host
          （仅当来源命中 <code className="text-xs">trusted_proxies</code>）。
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {loading ? (
          <div className="flex items-center gap-2 text-muted-foreground text-sm">
            <Loader2Icon className="size-4 animate-spin" />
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
            <div className="flex items-center justify-between gap-3 rounded-md border border-border/60 p-3">
              <div>
                <div className="text-sm font-medium">启用 Host 白名单</div>
                <div className="text-xs text-muted-foreground">
                  关闭时接受任意 Host（与升级前一致）。
                </div>
              </div>
              <Switch
                aria-label="启用 Host 白名单"
                checked={enabled}
                onCheckedChange={setEnabled}
                disabled={saving}
              />
            </div>

            <div className="space-y-1.5">
              <Label htmlFor="host-allowlist">允许的 Host（每行一条）</Label>
              <Textarea
                id="host-allowlist"
                value={allowlist}
                onChange={(e) => setAllowlist(e.target.value)}
                rows={5}
                disabled={saving}
                placeholder={"panel.example.com\n*.apps.example.com\n127.0.0.1\n10.0.0.0/8\n::1\nfd00::/8"}
                className="font-mono text-xs"
              />
              <p className="text-xs text-muted-foreground">
                支持精确域名、<code>*.example.com</code>（仅子域，不含根域）、IP 与 CIDR；
                不接受 <code>*</code>、端口或中文域名（请用 punycode）。
              </p>
            </div>

            <div className="rounded-md border border-border/60 bg-muted/30 p-3 text-xs">
              当前访问 Host：<code className="font-mono">{info?.current_host || "无法解析"}</code>
              。保存时若它不在新列表内，后端会拒绝，防止把自己锁在门外。
            </div>

            <div className="flex items-start gap-2">
              <Checkbox
                id="confirm-exclude-host"
                checked={confirmExclude}
                onCheckedChange={(v) => setConfirmExclude(v === true)}
                disabled={saving}
                className="mt-0.5"
              />
              <Label htmlFor="confirm-exclude-host" className="font-normal text-xs leading-relaxed">
                我确认当前 Host 不在列表内也继续保存（仅用于“只允许另一个入口”的迁移场景，保存后当前地址将无法访问）
              </Label>
            </div>

            <div className="flex flex-col gap-2 border-t pt-3 sm:flex-row sm:items-end">
              <div className="flex-1 space-y-1.5">
                <Label htmlFor="host-allowlist-password">当前管理员密码</Label>
                <Input
                  id="host-allowlist-password"
                  type="password"
                  value={password}
                  onChange={(e) => setPassword(e.target.value)}
                  placeholder="修改安全边界必须再次验证密码"
                  autoComplete="current-password"
                  disabled={saving}
                />
              </div>
              <Button onClick={() => void save()} disabled={saving || !password.trim()}>
                {saving ? (
                  <Loader2Icon className="mr-1 size-4 animate-spin" />
                ) : (
                  <SaveIcon className="mr-1 size-4" />
                )}
                保存
              </Button>
            </div>
          </>
        )}
      </CardContent>
    </Card>
  );
}
