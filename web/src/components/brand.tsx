import wordmark from "@/assets/zrcin-wordmark.svg";

/**
 * 品牌字标（4zrcin 同款资产）：CSS mask 单色着色，颜色取当前主题的 `--primary`
 * ——换明暗或换系列时字标跟着强调色走，不引入第二张图。资产走模块导入
 * （哈希 URL，不在 public/ 下未鉴权可枚举），与旧 logo.png 同一约定。
 */
export function Brand({
  width = 84,
  label = "4zrcin",
  className,
}: {
  width?: number;
  label?: string;
  className?: string;
}) {
  return (
    <span
      role="img"
      aria-label={label}
      className={`block shrink-0 ${className ?? ""}`}
      style={{
        width,
        aspectRatio: "443 / 265",
        backgroundColor: "var(--primary)",
        maskImage: `url(${wordmark.src})`,
        maskRepeat: "no-repeat",
        maskSize: "contain",
        maskPosition: "center",
        WebkitMaskImage: `url(${wordmark.src})`,
        WebkitMaskRepeat: "no-repeat",
        WebkitMaskSize: "contain",
        WebkitMaskPosition: "center",
      }}
    />
  );
}
