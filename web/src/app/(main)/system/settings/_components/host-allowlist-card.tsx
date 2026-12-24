"use client";

import * as React from "react";

import { Loader2Icon, ShieldCheckIcon } from "lucide-react";
import { toast } from "sonner";

import { DynamicList, RemoveRowButton } from "@/components/forms/dynamic-list";
import { Note } from "@/components/forms/note";
import { SaveButton, useSaveAction } from "@/components/forms/save-button";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { Switch } from "@/components/ui/switch";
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

  // 动态信息组：每行 Host 一个条目，增删自动补位；状态仍以换行文本为准（与后端同构）。
  const rows = React.useMemo(() => allowlist.split("\n"), [allowlist]);
  const hostRowError = (host: string): string | null => {
    const s = host.trim();
    if (s === "") return null;
    if (/\s/.test(s)) return "不能包含空格";
    if (/^https?:\/\//i.test(s)) return "只填 Host，不带协议";
    const wildcardBad = s.indexOf("*") > 0 || (s.startsWith("*") && !s.startsWith("*."));
    if (wildcardBad) return "通配符只能以 *. 开头（仅匹配子域）";
    if (/:\d+$/.test(s)) return "不接受端口";
    return null;
  };
  const rowErrors = rows.map(hostRowError);
  const hasRowErrors = rowErrors.some((e) => e != null);

  const save = async () => {
    if (hasRowErrors) {
      toast.error("Host 列表存在格式错误，请修正后保存");
      throw new Error("invalid");
    }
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
      throw e;
    }
  };
  const saveAction = useSaveAction(save);

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <ShieldCheckIcon className="size-4 text-muted-foreground" aria-hidden="true" />
          Host 白名单
        </CardTitle>
        <CardDescription>
          只接受列出的域名 / IP / CIDR，拒绝 DNS rebinding 与直接使用 IP 访问。默认关闭。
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
                <div className="font-medium text-sm">启用 Host 白名单</div>
                <div className="text-muted-foreground text-xs">关闭时接受任意 Host（与升级前一致）。</div>
              </div>
              <Switch
                aria-label="启用 Host 白名单"
                checked={enabled}
                onCheckedChange={setEnabled}
                disabled={saveAction.busy}
              />
            </div>

            <div className="flex flex-col gap-1.5">
              <Label>允许的 Host</Label>
              <DynamicList
                items={rows}
                onChange={(next) => setAllowlist(next.join("\n"))}
                create={() => ""}
                addLabel="添加 Host"
                render={(host, index, helpers) => (
                  <HostRow
                    value={host}
                    error={rowErrors[index]}
                    busy={saveAction.busy}
                    onChange={(v) => {
                      const next = [...rows];
                      next[index] = v;
                      setAllowlist(next.join("\n"));
                    }}
                    onRemove={helpers.remove}
                  />
                )}
              />
              <p className="text-muted-foreground text-xs">
                支持精确域名、<code>*.example.com</code>（仅子域，不含根域）、IP 与 CIDR；不接受 <code>*</code>
                、端口或中文域名（请用 punycode）。
              </p>
            </div>

            <div className="rounded-md bg-surface-2/50 p-3 text-xs">
              当前访问 Host：<code className="font-mono">{info?.current_host || "无法解析"}</code>
              。保存时若它不在新列表内，后端会拒绝，防止把自己锁在门外。
            </div>

            <div className="flex items-start gap-2">
              <Checkbox
                id="confirm-exclude-host"
                checked={confirmExclude}
                onCheckedChange={(v) => setConfirmExclude(v === true)}
                disabled={saveAction.busy}
                className="mt-0.5"
              />
              <Label htmlFor="confirm-exclude-host" className="font-normal text-xs leading-relaxed">
                我确认当前 Host 不在列表内也继续保存（仅用于“只允许另一个入口”的迁移场景，保存后当前地址将无法访问）
              </Label>
            </div>

            <div className="flex flex-col gap-2 border-hairline border-t pt-3 sm:flex-row sm:items-end">
              <div className="flex-1">
                <Label htmlFor="host-allowlist-password" className="mb-1.5">
                  当前管理员密码
                </Label>
                <Input
                  id="host-allowlist-password"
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
                可信反代可通过 <code>X-Forwarded-Host</code> 传递原始 Host（仅当来源命中 trusted_proxies）。
              </p>
              <p>保存属于安全边界变更，需要当前管理员密码确认。</p>
            </Note>
          </>
        )}
      </CardContent>
    </Card>
  );
}

// 每行 Host 的渲染：输入 + 移除按钮 + 行内校验。
function HostRow({
  value,
  error,
  busy,
  onChange,
  onRemove,
}: {
  value: string;
  error: string | null;
  busy: boolean;
  onChange: (v: string) => void;
  onRemove: () => void;
}) {
  return (
    <div className="flex items-center gap-2 p-1.5">
      <Input
        value={value}
        onChange={(e) => onChange(e.target.value)}
        disabled={busy}
        aria-invalid={!!error || undefined}
        placeholder="panel.example.com / 10.0.0.0/8 / *.apps.example.com"
        className="font-mono text-xs"
      />
      {error && <span className="shrink-0 text-destructive text-xs">{error}</span>}
      <RemoveRowButton onRemove={onRemove} disabled={busy} />
    </div>
  );
}
