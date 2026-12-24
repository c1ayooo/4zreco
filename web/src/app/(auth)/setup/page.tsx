"use client";

import { useEffect, useState } from "react";

import { useRouter } from "next/navigation";

import { toast } from "sonner";

import { LanguageSwitcher } from "@/components/console/language-switcher";
import { SaveButton, useSaveAction } from "@/components/forms/save-button";
import { AttemptProvider, hasFieldErrors, useAttempt, ValidatedField } from "@/components/forms/validated-field";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Label } from "@/components/ui/label";
import { api } from "@/lib/api";
import { auth } from "@/lib/auth";
import { useT } from "@/lib/i18n/i18n-provider";

/** 校验失败的哨兵：SaveButton 不进入成功态，错误由 ValidatedField 内联展示。 */
class InvalidForm extends Error {}

export default function SetupPage() {
  const router = useRouter();
  const { t, tf } = useT();
  // 审计 B2：首次初始化需要服务器生成的 setup token（data/setup-token，0600）
  const [setupToken, setSetupToken] = useState("");
  const [password, setPassword] = useState("");
  const [confirm, setConfirm] = useState("");
  const [error, setError] = useState("");
  const [checking, setChecking] = useState(true);
  // 查不到初始化状态时不能默认当成"未初始化"——那样会把初始化表单摆给一个
  // 其实已经设过密码的实例，用户照着填就会覆盖掉原密码。此时关闭入口。
  const [unavailable, setUnavailable] = useState(false);
  const { attempted, markAttempted } = useAttempt();

  useEffect(() => {
    api
      .authStatus()
      .then(({ initialized }) => {
        if (initialized) router.replace("/login");
      })
      .catch((err) => {
        setError(err instanceof Error ? err.message : tf("setup.errConn", "无法连接到后端服务"));
        setUnavailable(true);
      })
      .finally(() => setChecking(false));
  }, [router, tf]);

  // 与提交校验完全同源的实时规则（mismatch / length<8），渲染期算出，
  // ValidatedField 负责展示时机（touched/attempted）与动效。
  const passwordError = password.length > 0 && password.length < 8 ? t("setup.errShort") : null;
  const confirmError = confirm.length > 0 && password !== confirm ? t("setup.errMismatch") : null;
  const fieldErrors = { password: passwordError, confirm: confirmError };

  const save = async () => {
    if (hasFieldErrors(fieldErrors)) {
      markAttempted();
      throw new InvalidForm();
    }
    try {
      const { token } = await api.initPassword(password, setupToken.trim());
      auth.setToken(token);
      router.replace("/function/tasks");
    } catch (err) {
      toast.error(err instanceof Error ? err.message : t("setup.errInit"));
      throw err;
    }
  };
  const saveAction = useSaveAction(save);

  if (checking) return null;

  return (
    <AttemptProvider attempted={attempted}>
      <div className="relative flex min-h-dvh items-center justify-center bg-muted/40 p-6">
        {/* 首装第一屏即可选界面语言（与登录页同形态，issue：首装语言选择） */}
        <div className="absolute top-4 right-4 z-10">
          <LanguageSwitcher />
        </div>
        {/* 与登录页同形态：居中单卡片，不带任何可哈希的图片资源 */}
        <div className="w-full max-w-sm">
          <div className="space-y-10 rounded-2xl border bg-card p-8 shadow-lg lg:p-10">
            <div className="space-y-4 text-center">
              <h2 className="font-medium text-2xl tracking-tight">
                {unavailable ? t("setup.titleUnavailable") : t("setup.titleInit")}
              </h2>
              <p className="mx-auto max-w-xl text-muted-foreground">
                {unavailable ? t("setup.unavailableBody") : t("setup.subtitle")}
              </p>
            </div>
            {unavailable ? (
              <div className="flex flex-col gap-4">
                {error && <p className="text-center text-destructive text-sm">{error}</p>}
                <Button type="button" className="w-full" onClick={() => window.location.reload()}>
                  {t("setup.retry")}
                </Button>
              </div>
            ) : (
              <div className="flex flex-col gap-4">
                <div className="space-y-1.5">
                  <Label htmlFor="setup-token">{t("setup.tokenLabel")}</Label>
                  <Input
                    id="setup-token"
                    value={setupToken}
                    onChange={(e) => setSetupToken(e.target.value)}
                    placeholder={t("setup.tokenPlaceholder")}
                    autoComplete="off"
                  />
                  <p className="text-muted-foreground text-xs">{t("setup.tokenHint")}</p>
                </div>
                <ValidatedField label={t("setup.passwordLabel")} htmlFor="password" error={passwordError}>
                  <Input
                    id="password"
                    type="password"
                    value={password}
                    onChange={(e) => setPassword(e.target.value)}
                    placeholder={t("setup.passwordPlaceholder")}
                    autoFocus
                    autoComplete="new-password"
                  />
                </ValidatedField>
                <ValidatedField label={t("setup.confirmLabel")} htmlFor="confirm" error={confirmError}>
                  <Input
                    id="confirm"
                    type="password"
                    value={confirm}
                    onChange={(e) => setConfirm(e.target.value)}
                    placeholder={t("setup.confirmPlaceholder")}
                    autoComplete="new-password"
                  />
                </ValidatedField>
                <SaveButton
                  action={saveAction}
                  label={t("setup.submit")}
                  loadingLabel={t("setup.saving")}
                  successLabel={t("common.saved")}
                  className="w-full"
                  disabled={!password || !confirm}
                />
              </div>
            )}
          </div>
        </div>
      </div>
    </AttemptProvider>
  );
}
