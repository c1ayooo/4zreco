// Package kalman 是 worker 产出率的估计器：把「这个方向还在不在产出」从手工
// 加减分换成显式的估计环——先验预测 → 带噪观测 → 残差 → 增益 → 后验。
//
// 观测是二值的（本步有没有写回），伯努利似然的共轭先验是 Beta，因此信度用
// Beta(α, β) 表示。这正是标量高斯卡尔曼滤波对二值观测的精确形式：每步先做
// 预测（证据向先验回落 ρ），观测 z∈{0,1} 后按增益 K = 1/(N+1)（N=α+β）修正，
// 后验均值恰好满足 m' = m + K·(z − m)——预测、残差、增益的结构逐字成立。
//
// 与被替换的 valueTracker（agent/idlestop.go）的分工：
//   - 滤波器只回答一件事：当前产出率的后验上界是否低于地板；
//   - 工具失败的步是删失观测（Predict：证据向先验回落，不折入「无产出」）——
//     环境坏了不等于方向没产出，连续失败由 idlestop 的失败断路器收；
//   - 高价值命中不进滤波器，只在 idlestop 侧抬高耐心下限。
//
// 纯逻辑库：不做 I/O、不读时钟、不知道「写回」是什么。非并发安全，调用方
// 串行化（idleStopper 已持锁）。状态可快照（State）落库，重派时 Restore 续跑
// 不归零——接续链每次从先验重新起跑的问题在结构上修掉。
package kalman

import (
	"errors"
	"fmt"
	"math"
)

// DefaultZ 是 80% 单侧上界的正态分位数。二值观测下 90%/95% 把握度要十几步到
// 几十步才收得住（数值核对见 CHANGELOG），初始把握度取 80%；闭式上界与精确
// Beta 分位数在该把握度下差 <0.02 且偏保守，不需要特殊函数。
const DefaultZ = 0.84

// Params 是滤波器常数。默认值是保守初值，不是校准结论；线上校准靠默认开启
// 后的收场日志回放（ZRECO_IDLESTOP_ESTIMATOR=legacy 可整场退回旧判据对比）。
type Params struct {
	PriorAlpha  float64 // 先验 Beta(α₀, β₀)：α₀+β₀ 是先验证据强度
	PriorBeta   float64
	Retain      float64 // ρ：每步旧证据保留率，向先验回落 1−ρ（过程噪声形态）
	Floor       float64 // 产出率地板：后验上界低于它才算「干了」
	Z           float64 // 上界取几个标准差
	MinObs      int     // 至少折入几次观测才允许判定
	MaxDrySteps int     // 可达性上限：全干流必须在这步数内触发（Validate 校验）
}

// DefaultParams 全干流第 3 步触发——与 legacy「连续 3 轮零写回」的收场节奏刻意
// 对齐，让灰度对比只差「对有产出方向的耐心」，不差「对空转方向的反应速度」。
func DefaultParams() Params {
	return Params{
		// 均值 0.3、强度 2：新鲜方向的先验上界 0.52，一次写回就足以把它抬离地板。
		PriorAlpha: 0.6, PriorBeta: 1.4,
		// 半衰期 ≈ 6.6 步；证据上限 N* = N₀ + 1/(1−ρ) = 12——「有过产出的方向」
		// 攒到的耐心是有界的，长 run 不会越跑越收不动。
		Retain: 0.9,
		Floor:  0.25, Z: DefaultZ, MinObs: 3, MaxDrySteps: 5,
	}
}

// Validate 检查参数范围与可达性。可达性指：从先验出发的全干流必须在
// MaxDrySteps 内触发停手——否则规则永远够不着地板（例如先验 8 个伪观测 +
// Retain 0.9 时地板 0.15 永远触发不了），这种参数只能在建参时报错。
func (p Params) Validate() error {
	for name, v := range map[string]float64{"PriorAlpha": p.PriorAlpha, "PriorBeta": p.PriorBeta} {
		if !(v > 0) || math.IsInf(v, 0) {
			return fmt.Errorf("%s 必须为正且有限: %v", name, v)
		}
	}
	if !(p.Retain >= 0 && p.Retain < 1) {
		return fmt.Errorf("Retain 必须在 [0,1): %v", p.Retain)
	}
	if !(p.Floor > 0 && p.Floor < 1) || math.IsNaN(p.Floor) {
		return fmt.Errorf("Floor 必须在 (0,1): %v", p.Floor)
	}
	if !(p.Z >= 0) || math.IsNaN(p.Z) || math.IsInf(p.Z, 0) {
		return fmt.Errorf("Z 必须非负且有限: %v", p.Z)
	}
	if p.MinObs < 1 {
		return fmt.Errorf("MinObs 必须 ≥ 1: %d", p.MinObs)
	}
	if p.MaxDrySteps < p.MinObs {
		return fmt.Errorf("MaxDrySteps(%d) 必须 ≥ MinObs(%d)", p.MaxDrySteps, p.MinObs)
	}
	probe := &Filter{p: p, s: State{Alpha: p.PriorAlpha, Beta: p.PriorBeta}}
	for i := 0; i < p.MaxDrySteps; i++ {
		probe.Observe(false)
		if probe.ShouldStop() {
			return nil
		}
	}
	return errors.New("参数不可达：全干流在 MaxDrySteps 内触发不了停手（稳态上界压不进地板），请降低先验强度/Retain 或抬高 Floor")
}

// State 是可落库的快照（意图 payload.kalman 的 JSON 形态）。三个数：证据计数
// 与折入步数——重派恢复所需的全部状态，没有隐藏字段。
type State struct {
	Alpha float64 `json:"alpha"`
	Beta  float64 `json:"beta"`
	Obs   int     `json:"obs"`
}

// Filter 是一个方向的后验。零值不可用，经 New/Restore 构造。
type Filter struct {
	p Params
	s State
}

// New 从先验起跑。参数非法报错——配置错误在装配时暴露，不延后到第一次判定。
func New(p Params) (*Filter, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	return &Filter{p: p, s: State{Alpha: p.PriorAlpha, Beta: p.PriorBeta}}, nil
}

// Restore 从快照续跑。快照不合法报错而不是悄悄回先验：静默重置会让「重派
// 归零」这个本机制要修的问题以脏数据的形态回来。
func Restore(p Params, st State) (*Filter, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}
	for name, v := range map[string]float64{"alpha": st.Alpha, "beta": st.Beta} {
		if !(v > 0) || math.IsInf(v, 0) {
			return nil, fmt.Errorf("快照 %s 必须为正且有限: %v", name, v)
		}
	}
	if st.Obs < 0 {
		return nil, fmt.Errorf("快照 obs 不能为负: %d", st.Obs)
	}
	return &Filter{p: p, s: st}, nil
}

// Predict 折入一个删失步（工具失败）：证据向先验回落、不折入任何结果。
// 上界因此升高（更不确定）——环境坏了不该让滤波器更笃定「方向干了」。
func (f *Filter) Predict() {
	if f == nil {
		return
	}
	f.s.Alpha = f.p.Retain*f.s.Alpha + (1-f.p.Retain)*f.p.PriorAlpha
	f.s.Beta = f.p.Retain*f.s.Beta + (1-f.p.Retain)*f.p.PriorBeta
}

// Observe 折入一步观测：先预测（向先验回落），再按结果计数。hit = 本步有写回。
func (f *Filter) Observe(hit bool) {
	if f == nil {
		return
	}
	f.Predict()
	if hit {
		f.s.Alpha++
	} else {
		f.s.Beta++
	}
	f.s.Obs++
}

// Mean 后验均值 m = α/(α+β)：当前产出率的点估计。
func (f *Filter) Mean() float64 {
	return f.s.Alpha / (f.s.Alpha + f.s.Beta)
}

// SD 后验标准差：m(1−m)/(N+1)——Beta 方差 αβ/((α+β)²(α+β+1)) 的等价形式，
// 分母的 +1 与增益 K=1/(N+1) 同源。
func (f *Filter) SD() float64 {
	m := f.Mean()
	n := f.s.Alpha + f.s.Beta
	return math.Sqrt(m * (1 - m) / (n + 1))
}

// Bound 后验上界（正态近似）：停手判定的那个数。80% 把握度下与精确 Beta
// 分位数差 <0.02 且偏保守；要更高把握度再换精确分位数，不阻塞本期。
func (f *Filter) Bound() float64 {
	if f == nil {
		return 1
	}
	return f.Mean() + f.p.Z*f.SD()
}

// ShouldStop 停手判定：折入的观测数达到下限、且上界压进地板。防抖不在这里
// ——「写回后的冷静期」是调用方（idleStopper 的轮计数）的职责。
func (f *Filter) ShouldStop() bool {
	if f == nil {
		return false
	}
	return f.s.Obs >= f.p.MinObs && f.Bound() < f.p.Floor
}

// State 返回快照副本。
func (f *Filter) State() State { return f.s }

// Floor 返回当前地板（收场原因文案用）。
func (f *Filter) Floor() float64 { return f.p.Floor }

// ObsCount 返回已折入的观测步数（收场原因文案用）。
func (f *Filter) ObsCount() int { return f.s.Obs }
