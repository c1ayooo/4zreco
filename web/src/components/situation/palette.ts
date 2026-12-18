// 账本环流画布的颜色兜底：与 app.css 的 .dark 令牌同值。运行时读法与图谱
// 一致（UI DESIGN.md §10）：getComputedStyle 读令牌，读不到才落回这里的 hex；
// 主题切换靠根元素 class 的 MutationObserver 重读（stage.tsx 的 useStagePalette）。
export const STAGE = {
  background: '#05070a',
  surface: '#080b10',
  hairline: '#111823',
  ink: '#d8e0ea',
  ink2: '#97a3b2',
  ink3: '#6f7b8a',
  primary: '#9cd0ff',
  success: '#86e3b6',
  info: '#b9a6ff',
  actor1: '#8fe3b9',
  actor2: '#8cc8ff',
  actor3: '#f2b872',
  actor4: '#f0a6c4',
  actor5: '#72d4d0',
  actor6: '#b9a6ff',
  actor7: '#d6df7c',
  actor8: '#ff9f8c',
}

const tokens: Record<keyof typeof STAGE, string> = {
  background: '--background',
  surface: '--card',
  hairline: '--hairline',
  ink: '--ink-1',
  ink2: '--ink-2',
  ink3: '--ink-3',
  primary: '--primary',
  success: '--success',
  info: '--info',
  actor1: '--actor-1',
  actor2: '--actor-2',
  actor3: '--actor-3',
  actor4: '--actor-4',
  actor5: '--actor-5',
  actor6: '--actor-6',
  actor7: '--actor-7',
  actor8: '--actor-8',
}

export type StagePalette = {
  [K in keyof typeof STAGE]: string
}

export function readStagePalette(style: Pick<CSSStyleDeclaration, 'getPropertyValue'>): StagePalette {
  const colors = { ...STAGE } as StagePalette
  for (const role of Object.keys(tokens) as (keyof typeof tokens)[]) {
    const value = style.getPropertyValue(tokens[role]).trim()
    if (value) colors[role] = value
  }
  return colors
}

/** 标识色档位 → 颜色（与 flow.ts 的 actorIndex 下标对齐）。 */
export function actorColor(palette: StagePalette, actor: number): string {
  const key = `actor${(actor % 8) + 1}` as keyof typeof STAGE
  return palette[key]
}
