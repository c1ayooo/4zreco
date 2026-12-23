import type { Asset, HoneypotAssessment } from "@/lib/types";

// assets.extra.honeypot 的读取口径（后端 honeyguard.TargetAssessment 落库 JSON，
// 键：risk_level/confidence/signals/recommended_action/reason/policy_version/observed_at）。
// extra 是自由 map，旧数据/脏数据可能缺键或类型不对——按字段校验，不认就当没有徽标。
export function assetHoneypot(asset: Pick<Asset, "extra">): HoneypotAssessment | null {
  const raw = asset.extra?.honeypot;
  if (!raw || typeof raw !== "object") return null;
  const meta = raw as Record<string, unknown>;
  if (typeof meta.risk_level !== "string" || typeof meta.reason !== "string") return null;
  return meta as unknown as HoneypotAssessment;
}

export type HoneypotTier = "high" | "medium" | "low";

// 徽标与动作统一按三档读：critical 归入 high（后端目标评估会封顶 high，正常不出现）。
export function honeypotTier(riskLevel: string): HoneypotTier {
  if (riskLevel === "high" || riskLevel === "critical") return "high";
  if (riskLevel === "medium") return "medium";
  return "low";
}

// 「清除」动作只给 high 档：low/medium 仅提示，不打扰操作。
export function honeypotClearable(hp: HoneypotAssessment | null): hp is HoneypotAssessment {
  return !!hp && honeypotTier(hp.risk_level) === "high";
}
