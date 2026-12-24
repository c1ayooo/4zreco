"use client";

import * as React from "react";

import { DownloadIcon, KeyRoundIcon, Loader2Icon, RefreshCwIcon, ShieldCheckIcon, ShieldOffIcon } from "lucide-react";
import { toast } from "sonner";

import { Note } from "@/components/forms/note";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from "@/components/ui/card";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { auth } from "@/lib/auth";
import type { MFAStatus } from "@/lib/types";

type SetupResult = { secret: string; otpauth_uri: string; qr_png_data_url: string };

// 两步验证（TOTP，issue #34）。种子/恢复码只在服务端 data/mfa，接口响应
// Cache-Control: no-store；恢复码明文只在启用/重新生成的那一次显示。
export function MFACard() {
  const [status, setStatus] = React.useState<MFAStatus | null>(null);
  const [loading, setLoading] = React.useState(true);
  const [loadError, setLoadError] = React.useState<string | null>(null);
  const [busy, setBusy] = React.useState<string | null>(null);
  const [password, setPassword] = React.useState("");
  const [code, setCode] = React.useState("");
  const [recoveryCode, setRecoveryCode] = React.useState("");
  const [useRecovery, setUseRecovery] = React.useState(false);
  const [setup, setSetup] = React.useState<SetupResult | null>(null);
  const [recoveryCodes, setRecoveryCodes] = React.useState<string[] | null>(null);

  const apply = React.useCallback((v: MFAStatus) => {
    setStatus(v);
    setLoadError(null);
  }, []);

  const load = React.useCallback(async () => {
    setLoading(true);
    try {
      apply(await api.mfaStatus());
    } catch (e) {
      setLoadError(e instanceof Error ? e.message : "读取两步验证状态失败");
    } finally {
      setLoading(false);
    }
  }, [apply]);

  React.useEffect(() => {
    void load();
  }, [load]);

  const factorPayload = () => {
    if (!status?.enabled) return {};
    return useRecovery ? { recovery_code: recoveryCode.trim() } : { code: code.trim() };
  };

  const haveFactor = () => {
    if (!status?.enabled) return true;
    return useRecovery ? recoveryCode.trim().length > 0 : /^\d{6}$/.test(code.trim());
  };

  const run = async (key: string, fn: () => Promise<void>) => {
    if (!password.trim()) {
      toast.error("请输入当前管理员密码");
      return;
    }
    if (!haveFactor()) {
      toast.error(useRecovery ? "请输入恢复码" : "请输入 6 位验证码");
      return;
    }
    setBusy(key);
    try {
      await fn();
    } catch (e) {
      toast.error(e instanceof Error ? e.message : "操作失败");
    } finally {
      setBusy(null);
    }
  };

  const startSetup = () =>
    run("setup", async () => {
      const r = await api.mfaSetup({ current_password: password, ...factorPayload() });
      setSetup(r);
      setRecoveryCodes(null);
      setCode("");
      setRecoveryCode("");
      toast.success("已生成绑定二维码，请用身份验证器扫描");
    });

  const enable = () =>
    run("enable", async () => {
      if (!setup) return;
      if (!/^\d{6}$/.test(code.trim())) {
        toast.error("请输入身份验证器中的 6 位验证码");
        return;
      }
      const r = await api.mfaEnable({ current_password: password, code: code.trim() });
      auth.setToken(r.token);
      setRecoveryCodes(r.recovery_codes);
      setSetup(null);
      setPassword("");
      setCode("");
      toast.success("两步验证已启用；请立即保存恢复码");
      await load();
    });

  const disable = () =>
    run("disable", async () => {
      const r = await api.mfaDisable({ current_password: password, ...factorPayload() });
      auth.setToken(r.token);
      setRecoveryCodes(null);
      setSetup(null);
      setPassword("");
      setCode("");
      setRecoveryCode("");
      toast.success("两步验证已关闭");
      await load();
    });

  const regenerate = () =>
    run("regenerate", async () => {
      const r = await api.mfaRegenerateRecovery({ current_password: password, ...factorPayload() });
      setRecoveryCodes(r.recovery_codes);
      setPassword("");
      setCode("");
      setRecoveryCode("");
      toast.success("已生成新的恢复码；旧恢复码全部失效");
      await load();
    });

  const downloadCodes = () => {
    if (!recoveryCodes) return;
    const blob = new Blob([`${recoveryCodes.join("\n")}\n`], { type: "text/plain;charset=utf-8" });
    const url = URL.createObjectURL(blob);
    const a = document.createElement("a");
    a.href = url;
    a.download = "4zreco-recovery-codes.txt";
    a.click();
    URL.revokeObjectURL(url);
  };

  return (
    <Card>
      <CardHeader>
        <CardTitle className="flex items-center gap-2">
          <KeyRoundIcon className="size-4 text-muted-foreground" aria-hidden="true" />
          两步验证（TOTP）
          {status ? (
            <Badge variant={status.enabled ? "default" : "secondary"}>{status.enabled ? "已启用" : "未启用"}</Badge>
          ) : null}
        </CardTitle>
        <CardDescription>
          启用后需密码 + 验证器 6 位验证码（或一枚一次性恢复码）才能登录。种子与恢复码哈希存于服务端
          data/mfa（0600），不进设置回显与诊断包。
        </CardDescription>
      </CardHeader>
      <CardContent className="space-y-4">
        {loading ? (
          <div className="flex items-center gap-2 text-muted-foreground text-sm">
            <Loader2Icon className="size-4 motion-safe:animate-spin" />
            正在读取状态…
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
            {status?.enabled ? (
              <div className="rounded-md bg-surface-2/50 p-3 text-muted-foreground text-xs">
                已启用{status.bound_at ? `（绑定于 ${new Date(status.bound_at).toLocaleString()}）` : ""}；剩余恢复码{" "}
                <span className="font-medium text-foreground">{status.recovery_codes_remaining}</span> 个。
                {status.recovery_codes_remaining <= 3 ? " 建议尽快重新生成。" : ""}
              </div>
            ) : (
              <div className="rounded-md bg-surface-2/50 p-3 text-muted-foreground text-xs">
                未启用。绑定需要当前密码 + 一次验证器验证码；启用后当前会话续签，其他已登录会话立即失效。
              </div>
            )}

            {recoveryCodes ? (
              <div className="space-y-2 rounded-md border border-warning/40 bg-warning/5 p-3">
                <div className="font-medium text-sm">恢复码（只显示这一次）</div>
                <p className="text-muted-foreground text-xs">
                  每枚恢复码只能使用一次。请离线保存；丢失设备且恢复码用尽时，只能在本机运行
                  <code className="mx-1">4zreco-maint reset-admin-mfa</code>破窗。
                </p>
                <pre className="max-h-48 overflow-auto rounded bg-background/80 p-2 font-mono text-xs">
                  {recoveryCodes.join("\n")}
                </pre>
                <Button variant="outline" size="sm" onClick={downloadCodes}>
                  <DownloadIcon className="mr-1 size-4" />
                  下载 .txt
                </Button>
              </div>
            ) : null}

            {setup ? (
              <div className="space-y-3 rounded-md bg-surface-2/50 p-3">
                <div className="font-medium text-sm">扫描二维码并输入当前验证码完成绑定</div>
                <div className="flex flex-col gap-3 sm:flex-row sm:items-start">
                  {/* eslint-disable-next-line @next/next/no-img-element */}
                  <img
                    src={setup.qr_png_data_url}
                    alt="TOTP 绑定二维码"
                    width={192}
                    height={192}
                    className="size-48 shrink-0 rounded border bg-white p-1"
                  />
                  <div className="min-w-0 flex-1 space-y-2">
                    <div className="text-muted-foreground text-xs">无法扫码时手动输入密钥：</div>
                    <code className="block break-all rounded bg-muted/50 p-2 font-mono text-xs">{setup.secret}</code>
                    <div className="space-y-1.5">
                      <Label htmlFor="mfa-enable-code">验证器当前 6 位验证码</Label>
                      <Input
                        id="mfa-enable-code"
                        value={code}
                        onChange={(e) => setCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
                        placeholder="000000"
                        inputMode="numeric"
                        autoComplete="one-time-code"
                        maxLength={6}
                        className="max-w-40 text-center font-mono tracking-[0.3em]"
                      />
                    </div>
                    <div className="flex gap-2">
                      <Button
                        onClick={() => void enable()}
                        loading={busy === "enable"}
                        loadingLabel="绑定中…"
                        disabled={busy !== null || !/^\d{6}$/.test(code.trim())}
                      >
                        完成绑定
                      </Button>
                      <Button variant="ghost" onClick={() => setSetup(null)} disabled={busy !== null}>
                        取消
                      </Button>
                    </div>
                  </div>
                </div>
              </div>
            ) : (
              <div className="space-y-3">
                {status?.enabled ? (
                  <>
                    <div className="flex items-center gap-2">
                      <Checkbox
                        id="mfa-use-recovery"
                        checked={useRecovery}
                        onCheckedChange={(v) => {
                          setUseRecovery(v === true);
                          setCode("");
                          setRecoveryCode("");
                        }}
                        disabled={busy !== null}
                      />
                      <Label htmlFor="mfa-use-recovery" className="font-normal text-xs">
                        使用恢复码而不是验证器验证码
                      </Label>
                    </div>
                    <div className="space-y-1.5">
                      <Label htmlFor="mfa-factor">{useRecovery ? "恢复码" : "当前 6 位验证码"}</Label>
                      {useRecovery ? (
                        <Input
                          id="mfa-factor"
                          value={recoveryCode}
                          onChange={(e) => setRecoveryCode(e.target.value)}
                          placeholder="XXXX-XXXX-XXXX-XXXX-…"
                          autoComplete="one-time-code"
                          disabled={busy !== null}
                          className="font-mono"
                        />
                      ) : (
                        <Input
                          id="mfa-factor"
                          value={code}
                          onChange={(e) => setCode(e.target.value.replace(/\D/g, "").slice(0, 6))}
                          placeholder="000000"
                          inputMode="numeric"
                          autoComplete="one-time-code"
                          maxLength={6}
                          disabled={busy !== null}
                          className="max-w-40 text-center font-mono tracking-[0.3em]"
                        />
                      )}
                    </div>
                  </>
                ) : null}

                <div className="space-y-1.5">
                  <Label htmlFor="mfa-password">当前管理员密码</Label>
                  <Input
                    id="mfa-password"
                    type="password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder="修改第二因子必须再次验证密码"
                    autoComplete="current-password"
                    disabled={busy !== null}
                  />
                </div>

                <div className="flex flex-wrap gap-2 border-hairline border-t pt-3">
                  {status?.enabled ? (
                    <>
                      <Button
                        variant="outline"
                        loading={busy === "setup"}
                        loadingLabel="生成中…"
                        onClick={() => void startSetup()}
                        disabled={busy !== null}
                      >
                        <RefreshCwIcon aria-hidden="true" />
                        重新绑定
                      </Button>
                      <Button
                        variant="outline"
                        loading={busy === "regenerate"}
                        loadingLabel="生成中…"
                        onClick={() => void regenerate()}
                        disabled={busy !== null}
                      >
                        <DownloadIcon aria-hidden="true" />
                        重新生成恢复码
                      </Button>
                      <Button
                        variant="outline"
                        loading={busy === "disable"}
                        loadingLabel="关闭中…"
                        onClick={() => void disable()}
                        disabled={busy !== null}
                      >
                        <ShieldOffIcon aria-hidden="true" />
                        关闭两步验证
                      </Button>
                    </>
                  ) : (
                    <Button
                      loading={busy === "setup"}
                      loadingLabel="生成中…"
                      onClick={() => void startSetup()}
                      disabled={busy !== null || !password.trim()}
                    >
                      <ShieldCheckIcon aria-hidden="true" />
                      生成绑定二维码
                    </Button>
                  )}
                </div>
              </div>
            )}
            <Note>
              <p>
                恢复码只显示一次，请离线保存；丢失设备且恢复码用尽时，只能在本机运行 4zreco-maint reset-admin-mfa 破窗。
              </p>
              <p>启用 / 关闭 / 重绑都会续签当前会话 token。</p>
            </Note>
          </>
        )}
      </CardContent>
    </Card>
  );
}
