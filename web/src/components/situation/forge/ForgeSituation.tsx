import { useEffect, useLayoutEffect, useRef, useState, type CSSProperties } from 'react'
import { cn } from '@/lib/utils'
import type { ForgePayload } from '@/lib/forge-data'
import { ForgeCore } from './ForgeCore'
import './forge.css'

/**
 * 运行态势大屏（FORGE 视界熔炉的 React 实现）。
 *
 * 版式：1920×1080 设计画布按容器等比缩放（--s），中央星核 + 左右侧卡片
 * + 底部四块遥测 + 底部状态条。统一页头由外层 Situation 的 <Page> 提供，
 * 大屏顶部只保留全屏按钮；原顶部标题/统计行与星核上的零件标注卡已移除。
 * 左右侧卡片各量出端口，线束从它们连向星核；数据全部来自 ForgePayload。
 *
 * 字号：设计画布里的字号按 12px 基准（<16px 的档位比原页大 20%），缩放后
 * 依然跟随画布，不另设第二套比例。
 */

const pad = (n: number) => String(n).padStart(2, '0')
const fmt = (n: number) => Math.round(n).toLocaleString('en-US')

export type Stage = { x: number; y: number; w: number; h: number }
export type Ports = { x: number; ys: number[]; hs?: number[] }
export type ForgeGeometry = { stage: Stage | null; left: Ports | null; right: Ports | null }

/** 窄屏没有设计画布：把整屏当作星核舞台，侧卡隐藏所以不量端口。抽成纯函数，
 *  几何回归测试可以直接喂假矩形验证，不用真实 DOM。 */
export function forgeGeometry(
  narrowNow: boolean,
  fit: HTMLElement | null,
  stage: HTMLElement | null,
  agents: HTMLElement | null,
  parts: HTMLElement | null,
  origin: { x: number; y: number },
): ForgeGeometry {
  if (narrowNow && fit) {
    return {
      stage: { x: 0, y: 0, w: fit.clientWidth, h: fit.clientHeight },
      left: null,
      right: null,
    }
  }
  const st = stage?.getBoundingClientRect()
  if (!st) return { stage: null, left: null, right: null }
  const readPorts = (host: HTMLElement | null, selector: string, edge: 'left' | 'right'): Ports | null => {
    if (!host || typeof host.querySelectorAll !== 'function') return null
    const rects = Array.from(host.querySelectorAll(selector)).map((node) =>
      (node as HTMLElement).getBoundingClientRect(),
    )
    if (rects.length === 0) return null
    // 端口取「朝星核那一侧」的边：左栏取卡片右缘（朝右），右栏取最左列卡片左缘
    // （朝左）。右栏若取最右列卡片的右缘，总线与线束会落到结果面板矩形下面被盖住。
    const x = edge === 'right'
      ? Math.max(...rects.map((rect) => rect.right)) - origin.x
      : Math.min(...rects.map((rect) => rect.left)) - origin.x
    return {
      x,
      ys: rects.map((rect) => rect.top + rect.height / 2 - origin.y),
      hs: rects.map((rect) => rect.height),
    }
  }
  return {
    stage: { x: st.left - origin.x, y: st.top - origin.y, w: st.width, h: st.height },
    left: readPorts(agents, '.ag', 'right'),
    right: readPorts(parts, '.pc', 'left'),
  }
}

export interface ForgeSituationProps {
  payload: ForgePayload
  immersive: boolean
  onToggleImmersive: () => void
}

export function ForgeSituation({ payload, immersive, onToggleImmersive }: ForgeSituationProps) {
  const screenRef = useRef<HTMLDivElement>(null)
  const fitRef = useRef<HTMLDivElement>(null)
  const boardRef = useRef<HTMLDivElement>(null)
  const stageRef = useRef<HTMLElement>(null)
  const agentsRef = useRef<HTMLElement>(null)
  const partsRef = useRef<HTMLElement>(null)
  const [narrow, setNarrow] = useState(false)
  const [geo, setGeo] = useState<ForgeGeometry>({ stage: null, left: null, right: null })

  // 画布缩放：--s 决定 1920×1080 设计画布的显示比例。
  useLayoutEffect(() => {
    const fit = fitRef.current
    const board = boardRef.current
    if (!fit || !board) return
    const apply = () => {
      const w = fit.clientWidth
      const h = fit.clientHeight
      if (w < 2 || h < 2) return
      const s = Math.min(w / 1920, h / 1080) || 0.2
      board.style.setProperty('--s', String(s))
      board.style.width = `${w / s}px`
      board.style.height = `${h / s}px`
      const narrowNow = w < 760 || w / h < 1.05
      setNarrow(narrowNow)
      measure(narrowNow)
    }
    // 宽屏量设计画布里的舞台与左右卡片端口，窄屏把整屏当舞台。
    const measure = (narrowNow: boolean) => {
      const origin = screenRef.current?.getBoundingClientRect()
      setGeo(
        forgeGeometry(
          narrowNow,
          fit,
          stageRef.current,
          agentsRef.current,
          partsRef.current,
          { x: origin?.left ?? 0, y: origin?.top ?? 0 },
        ),
      )
    }
    apply()
    if (typeof ResizeObserver === 'undefined') return
    const ro = new ResizeObserver(() => apply())
    ro.observe(fit)
    return () => ro.disconnect()
  }, [])

  // 数据或布局变化后重新量舞台；窄屏切换也走同一路径。
  useEffect(() => {
    const fit = fitRef.current
    const screen = screenRef.current
    if (!fit || !screen) return
    const id = requestAnimationFrame(() => {
      const origin = screen.getBoundingClientRect()
      setGeo(
        forgeGeometry(
          narrow,
          fit,
          stageRef.current,
          agentsRef.current,
          partsRef.current,
          { x: origin.left, y: origin.top },
        ),
      )
    })
    return () => cancelAnimationFrame(id)
  }, [payload, narrow])

  const reduced =
    typeof window !== 'undefined' && window.matchMedia
      ? window.matchMedia('(prefers-reduced-motion: reduce)').matches
      : false

  const steps = ['吸积', '成核', '意图', '执行', '落账']
  const stepEn = ['INGEST', 'CORE', 'INTENTS', 'RUN', 'FACTS']
  const stepOn = payload.phase === 'build' ? 3 : payload.phase === 'split' ? 2 : 0
  const pct = payload.intents.total > 0 ? Math.round((payload.intents.done / payload.intents.total) * 100) : 0
  const kinds = payload.kinds.slice(0, 7)
  const latestFinding = payload.findings[0]
  const latestDelivery = payload.deliveries[0]
  // In the light theme the additive WebGL core stays a dark viewport. The
  // measured stage gives CSS the clip rectangle; no second geometry source.
  const stageClipStyle = {
    '--forge-stage-x': `${geo.stage?.x ?? 0}px`,
    '--forge-stage-y': `${geo.stage?.y ?? 0}px`,
    '--forge-stage-w': `${geo.stage?.w ?? 0}px`,
    '--forge-stage-h': `${geo.stage?.h ?? 0}px`,
  } as CSSProperties

  return (
    <div ref={screenRef} className="forge-screen" style={stageClipStyle} data-testid="forge-screen">
      <ForgeCore agents={payload.agents} parts={payload.parts} stage={geo.stage} leftPorts={geo.left} rightPorts={geo.right} reduced={reduced} />
      <div className="vig" aria-hidden="true" />
      <div className={cn('nr', narrow && 'narrow')}>
        <div className="fit">
          <div className="fit-in" ref={fitRef}>
            <div className="board" ref={boardRef}>
              <div className="topfade" />
              <div className="tools pe">
                <button className="tb" type="button" data-act="full" data-f="full" data-testid="situation-fullscreen" onClick={onToggleImmersive}>
                  {immersive ? '退出全屏' : '全屏'}
                </button>
              </div>

              <aside className="col-l panel" ref={agentsRef}>
                <div className="ph">
                  <span>
                    <b>01</b> / 运行意图 · INTENTS
                  </span>
                  <span>
                    {payload.intents.running} 运行 / {payload.intents.total}
                  </span>
                </div>
                <div className="agents">
                  {payload.agents.slice(0, 8).map((agent, i) => {
                    const load = Math.round(agent.load * 100)
                    const ctx = Math.round(agent.ctx * 100)
                    return (
                      <div
                        key={agent.id}
                        className={cn('ag', agent.status === 'TX' && 'on', agent.status === 'BUSY' && 'busy')}
                        style={{ '--c': agent.color } as CSSProperties}
                      >
                        <div className="ag-h">
                          <span>{pad(i + 1)}</span>
                          <span>{agent.id}</span>
                          <span className="st">{agent.status}</span>
                        </div>
                        <div className="ag-b">
                          <div className="ag-r">
                            <span>LOAD</span>
                            <span className="bar">
                              <i style={{ width: `${load}%` }} />
                            </span>
                            <span className="v">{load}%</span>
                            <span>CTX</span>
                            <span className="bar">
                              <i style={{ width: `${ctx}%` }} />
                            </span>
                            <span className="v">{ctx}%</span>
                          </div>
                          <div className="ag-r2">
                            <span className="role">{agent.role}</span>
                            <span className="task">{agent.task}</span>
                          </div>
                          <div className="ag-r3" aria-hidden="true">
                            {Array.from({ length: 6 }, (_, k) => (
                              <i key={k} style={{ opacity: k < Math.min(agent.queue, 6) ? 0.7 : 0.18 }} />
                            ))}
                          </div>
                        </div>
                        <i className="port" aria-hidden="true" />
                      </div>
                    )
                  })}
                </div>
              </aside>

              <main className="stage" ref={stageRef}>
                <div className="hud-top">
                  <div className="job-line">
                    <span className="id">{payload.job.id}</span>
                    <span className="sep">/</span>
                    <span>{payload.job.formName}</span>
                  </div>
                  <ol className="steps">
                    {steps.map((label, i) => (
                      <li key={label} className={cn(i < stepOn && 'done', i === stepOn && 'on')}>
                        <span className="sn">{pad(i + 1)}</span>
                        <span className="sl">{label}</span>
                        <span className="se">{stepEn[i]}</span>
                        <i style={{ '--p': i < stepOn ? 1 : i === stepOn ? 0.34 : 0 } as React.CSSProperties} />
                      </li>
                    ))}
                  </ol>
                  <div className="hint">F 全屏 / Esc 退出 · 数据每 5 秒刷新</div>
                </div>
                <div className="hud-bl">
                  <div className="eyebrow">
                    <i />
                    <span>{payload.phaseLabel}</span>
                  </div>
                  <div className="now-title" title={payload.job.title}>
                    {payload.job.title}
                  </div>
                  <div className="now-sub">
                    运行 {payload.intents.running} · 待派 {payload.intents.pending} · 完成 {payload.intents.done}
                  </div>
                </div>
                <div className="hud-br">
                  <div className="big">
                    <span>{pad(payload.telemetry.facts)}</span>
                    <small>
                      / <span>{pad(payload.intents.total)}</span>
                    </small>
                  </div>
                  <div className="cap">事实 / 意图 · FACTS / INTENTS</div>
                </div>
              </main>

              <aside className="col-r pe" ref={partsRef}>
                <section className="panel bay">
                  <div className="ph">
                    <span>
                      <b>03</b> / 结果 · RESULTS
                    </span>
                    <span>{payload.findings.length} 事实</span>
                  </div>
                  <div className="bay-job">
                    <div className="bj-id">
                      {payload.job.id} · {payload.job.short}
                    </div>
                    <div className="bj-pct">{pct}%</div>
                    <div className="bj-t">{payload.job.title}</div>
                    <div className="bj-bar">
                      <i style={{ width: `${pct}%` }} />
                    </div>
                  </div>
                  <div className="parts">
                    {payload.parts.slice(0, 7).map((part, i) => (
                      <div
                        key={`${part.en}-${i}`}
                        className={cn('pc', part.status === 'DONE' && 'done', part.status === 'BLOCKED' && 'hot')}
                        style={{ '--c': part.color } as CSSProperties}
                      >
                        <div className="pc-t">
                          <span className="pc-n">{part.en}</span>
                          <span className="pc-s">{part.status}</span>
                        </div>
                        <div className="pc-task">{part.task}</div>
                        <div className="pc-m">
                          <i className="dot" aria-hidden="true" />
                          <span>{part.agent}</span>
                          <span className="pc-pct">{Math.round(part.progress * 100)}%</span>
                        </div>
                        <div className="pc-bar">
                          <i style={{ width: `${Math.round(part.progress * 100)}%` }} />
                        </div>
                      </div>
                    ))}
                  </div>
                  <div
                    className={cn('op', latestFinding?.kind === 'vuln' && 'hot')}
                    style={{ '--c': payload.parts[0]?.color ?? 'var(--ice)' } as CSSProperties}
                  >
                    <div className="op-h">
                      <span>当前结果 · LATEST RESULT</span>
                      <b>{latestFinding?.kind ?? '—'}</b>
                    </div>
                    <div className="op-main">
                      <div className="op-code">{latestFinding ? String(latestFinding.evidence ?? '—') : '--'}</div>
                      <div className="op-txt">
                        <div className="op-n">{latestFinding?.kind?.toUpperCase() ?? 'WAITING FOR CORE'}</div>
                        <div className="op-t">{latestFinding?.title ?? '等待星核成形'}</div>
                      </div>
                    </div>
                    <ol className="op-steps">
                      <li>意图</li>
                      <li>执行</li>
                      <li>事实</li>
                      <li>证据</li>
                      <li>落账</li>
                    </ol>
                    <div className="op-m">
                      <span>
                        证据<b>{latestFinding ? String(latestFinding.evidence ?? '—') : '—'}</b>
                      </span>
                      <span>
                        观察<b>{latestFinding?.t ?? '—'}</b>
                      </span>
                      <span>
                        类型<b>{payload.kinds.length}</b>
                      </span>
                      <span>
                        来源<b>{latestDelivery?.id ?? '—'}</b>
                      </span>
                    </div>
                  </div>
                </section>
                <section className="panel deliv">
                  <div className="ph">
                    <span>
                      <b>04</b> / 最近结果 · FACTS
                    </span>
                    <span>{payload.deliveries.length} TOTAL</span>
                  </div>
                  <div className="dl">
                    {payload.deliveries.slice(0, 5).map((delivery, i) => (
                      <div key={`${delivery.id}-${i}`} className={cn('dr', i === 0 && 'new')}>
                        <span>{delivery.t}</span>
                        <span>{delivery.d}</span>
                        <span className="t">{delivery.title}</span>
                        <span className="d">{delivery.id}</span>
                      </div>
                    ))}
                  </div>
                </section>
              </aside>

              <section className="bottom">
                <div className="panel">
                  <div className="ph">
                    <span>
                      <b>05</b> / 事件流 · EVENTS
                    </span>
                    <span>LIVE</span>
                  </div>
                  <div className="log">
                    {payload.events.length === 0 ? (
                      <div className="lr">
                        <span className="x">账本还没有变更</span>
                      </div>
                    ) : (
                      payload.events.map((event, i) => (
                        <div key={`${event.text}-${i}`} className={cn('lr', i === 0 && 'fresh')}>
                          <span>{event.t}</span>
                          <span className="a" style={{ color: event.color }}>
                            {event.agent}
                          </span>
                          <span className="vb">{event.verb}</span>
                          <span className="x" title={event.text}>
                            {event.text}
                          </span>
                        </div>
                      ))
                    )}
                  </div>
                </div>
                <div className="panel">
                  <div className="ph">
                    <span>
                      <b>06</b> / TOKEN 消耗 · TOKENS
                    </span>
                    <span>{payload.telemetry.tokens > 0 ? `${fmt(payload.telemetry.tokens)} 合计` : '—'}</span>
                  </div>
                  <div className="disp">
                    {payload.tokens.map((row) => (
                      <div key={row.id ?? row.label} className={cn('tok', row.label === '合计' && 'hot')}>
                        <span className="n">{row.label}</span>
                        <span className="bar">
                          <i style={{ width: `${Math.round(row.ratio * 100)}%` }} />
                        </span>
                        <span className="q">{row.value === null ? '—' : fmt(row.value)}</span>
                      </div>
                    ))}
                  </div>
                </div>
                <div className="panel">
                  <div className="ph">
                    <span>
                      <b>07</b> / 事实构成 · BY KIND
                    </span>
                    <span>{kinds.length} 类</span>
                  </div>
                  <ol className="code" aria-label="事实按类型统计">
                    {kinds.length === 0 ? (
                      <li data-n="--">暂无事实</li>
                    ) : (
                      kinds.map((row, i) => (
                        <li key={row.label} data-n={pad(i + 1)}>
                          <span className="xn">{row.label}</span> · {fmt(row.value ?? 0)}
                        </li>
                      ))
                    )}
                  </ol>
                </div>
                <div className="panel">
                  <div className="ph">
                    <span>
                      <b>08</b> / 项目遥测 · TELEMETRY
                    </span>
                    <span>{payload.generated_at.slice(11, 19)}</span>
                  </div>
                  <div className="tele">
                    <div className="tv">
                      <span className="tk">TOKEN 消耗 · TOKENS</span>
                      <span className="tn">{payload.telemetry.tokens > 0 ? fmt(payload.telemetry.tokens) : '—'}</span>
                    </div>
                    <div className="tv">
                      <span className="tk">漏洞 · VULNS</span>
                      <span className="tn">{payload.telemetry.vulns}</span>
                    </div>
                    <div className="tv">
                      <span className="tk">事实 · FACTS</span>
                      <span className="tn">{payload.telemetry.facts}</span>
                    </div>
                    <div className="tv">
                      <span className="tk">完成意图 · DONE</span>
                      <span className="tn">{payload.telemetry.done}</span>
                    </div>
                    <SparkBars values={payload.tokens.map((row) => row.ratio)} />
                  </div>
                </div>
              </section>

              <footer className="sb">
                <span className="on">SYSTEM ONLINE</span>
                <span>
                  完成意图 <b>{payload.intents.done}</b>
                </span>
                <span>
                  事实 <b>{payload.telemetry.facts}</b>
                </span>
                <span>
                  漏洞 <b>{payload.telemetry.vulns}</b>
                </span>
                <span>
                  当前项目 <b>{payload.job.id}</b>
                </span>
                <span className="wm">DEVELOPED BY @赛博老爸</span>
              </footer>
            </div>

            <div className="mini">
              <div className="m-top">
                <div className="m-title">
                  HORIZON FORGE<i>视界熔炉 · 项目数据</i>
                </div>
                <div className="m-btns pe">
                  <button className="tb" type="button" data-act="full" onClick={onToggleImmersive}>
                    {immersive ? '退出全屏' : '全屏'}
                  </button>
                </div>
              </div>
              <div className="m-bot">
                <div className="m-cap">{payload.job.title}</div>
                <div className="m-stats">
                  <div>
                    <span>当前项目</span>
                    <b>{payload.job.id}</b>
                  </div>
                  <div>
                    <span>执行进度</span>
                    <b>{pct}%</b>
                  </div>
                  <div>
                    <span>完成意图</span>
                    <b>{payload.intents.done}</b>
                  </div>
                </div>
                <div className="m-wm">DEVELOPED BY @赛博老爸</div>
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}

/** 遥测里的走势条：Token 各分项相对最大项的占比（真实数字，没有就空）。 */
function SparkBars({ values }: { values: number[] }) {
  if (values.length === 0) return <svg className="spark" aria-hidden="true" />
  const step = 100 / values.length
  return (
    <svg className="spark" viewBox="0 0 100 30" preserveAspectRatio="none" aria-hidden="true">
      {values.map((v, i) => {
        const h = Math.max(v > 0 ? 1.2 : 0.5, v * 26)
        return (
          <rect
            key={i}
            x={(i * step + step * 0.18).toFixed(2)}
            y={(28 - h).toFixed(2)}
            width={(step * 0.64).toFixed(2)}
            height={h.toFixed(2)}
            fill="var(--ice)"
            opacity={v > 0 ? 0.62 : 0.18}
          />
        )
      })}
    </svg>
  )
}
