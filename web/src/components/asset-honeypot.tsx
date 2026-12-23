import { ShieldOffIcon } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { assetHoneypot, type HoneypotTier, honeypotClearable, honeypotTier } from "@/lib/asset-honeypot";
import type { Asset } from "@/lib/types";

// 徽标色档跟表内状态色约定：high 红 / medium 琥珀 / low 中性灰。
const TIER_VARIANT: Record<HoneypotTier, "danger" | "warning" | "muted"> = {
  high: "danger",
  medium: "warning",
  low: "muted",
};

// 「疑似蜜罐」徽标：risk_level 定色，悬浮 title 显示评估 reason。
export function HoneypotBadge({ asset }: { asset: Pick<Asset, "extra"> }) {
  const hp = assetHoneypot(asset);
  if (!hp) return null;
  return (
    <Badge variant={TIER_VARIANT[honeypotTier(hp.risk_level)]} className="text-[11px]" title={hp.reason}>
      疑似蜜罐
    </Badge>
  );
}

// 仅 high 档行显示：清除蜜罐评估标记（清除后 guard 不再对该目标做蜜罐处置）。
export function HoneypotClearButton({
  asset,
  clearing,
  onClear,
}: {
  asset: Asset;
  clearing: boolean;
  onClear: (asset: Asset) => void;
}) {
  if (!honeypotClearable(assetHoneypot(asset))) return null;
  const label = [asset.domain, asset.ip, asset.app_name, asset.url].find((v) => v?.trim()) ?? `#${asset.id}`;
  return (
    <Button
      variant="ghost"
      size="icon-sm"
      className="text-muted-foreground hover:text-destructive"
      onClick={() => onClear(asset)}
      disabled={clearing}
      aria-label={`清除资产 ${label} 的蜜罐标记`}
      title="清除蜜罐标记"
    >
      <ShieldOffIcon />
    </Button>
  );
}
