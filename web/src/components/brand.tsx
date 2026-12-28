import wordmark from "@/assets/zrcin-wordmark.svg";

/**
 * 品牌字标（产品名 4zreco；字标资产来自 4zrcin，逐字节沿用）：CSS mask 单色着色，
 * 颜色取当前主题的 `--primary`——换明暗或换系列时字标跟着强调色走，不引入第二张图。
 * 读屏名字走 aria-label，默认与顶栏一致为 "4zreco"。资产走模块导入
 * （哈希 URL，不在 public/ 下未鉴权可枚举），与旧 logo.png 同一约定。
 */
export function Brand({
  width = 84,
  label = "4zreco",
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
