"use client";

import * as React from "react";

import { KeyRound, LogOut, ShieldAlert } from "lucide-react";

import { ChangePasswordDialog } from "@/app/(main)/_components/sidebar/change-password-dialog";
import { RevokeSessionsDialog } from "@/app/(main)/_components/sidebar/revoke-sessions-dialog";
import { Avatar, AvatarFallback, AvatarImage } from "@/components/ui/avatar";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import { useCurrentUser } from "@/hooks/use-current-user";
import { auth } from "@/lib/auth";
import { withBase } from "@/lib/base-path";
import { useT } from "@/lib/i18n/i18n-provider";
import { getInitials } from "@/lib/utils";

export function ConsoleUserMenu() {
  const user = useCurrentUser();
  const { t } = useT();
  const [pwOpen, setPwOpen] = React.useState(false);
  const [revokeOpen, setRevokeOpen] = React.useState(false);

  function handleLogout() {
    // 公开版无 /api/auth/logout 端点：清本地 token 即登出（服务端 JWT 自然过期）。
    auth.clearToken();
    window.location.href = withBase("/login");
  }

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <button type="button" className="c-avatar-btn" aria-label={t("shell.userMenu")}>
            <Avatar className="size-6">
              <AvatarImage src={user.avatar || undefined} alt={user.name} />
              <AvatarFallback className="bg-transparent text-[10px]">{getInitials(user.name)}</AvatarFallback>
            </Avatar>
          </button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end" sideOffset={6} className="min-w-60">
          <DropdownMenuLabel className="p-0 font-normal">
            <div className="flex items-center gap-2 px-1 py-1.5 text-left">
              <Avatar className="size-8">
                <AvatarImage src={user.avatar || undefined} alt={user.name} />
                <AvatarFallback className="text-xs">{getInitials(user.name)}</AvatarFallback>
              </Avatar>
              <div className="grid flex-1 leading-tight">
                <span className="truncate font-medium text-sm">{user.name}</span>
                <span className="truncate text-muted-foreground text-xs">{user.email}</span>
              </div>
            </div>
          </DropdownMenuLabel>
          <DropdownMenuSeparator />
          <DropdownMenuItem onClick={() => setPwOpen(true)}>
            <KeyRound />
            {t("shell.changePassword")}
          </DropdownMenuItem>
          <DropdownMenuItem onClick={() => setRevokeOpen(true)} className="text-destructive focus:text-destructive">
            <ShieldAlert />
            {t("shell.revokeSessions")}
          </DropdownMenuItem>
          <DropdownMenuSeparator />
          <DropdownMenuItem onClick={handleLogout} className="text-destructive focus:text-destructive">
            <LogOut />
            {t("shell.logout")}
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>
      <ChangePasswordDialog open={pwOpen} onOpenChange={setPwOpen} />
      <RevokeSessionsDialog open={revokeOpen} onOpenChange={setRevokeOpen} />
    </>
  );
}
