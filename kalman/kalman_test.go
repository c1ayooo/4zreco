package kalman

import (
	"math"
	"testing"
)

// mustNew 建一个参数合法的滤波器；参数非法直接让测试失败。
func mustNew(t *testing.T, p Params) *Filter {
	t.Helper()
	f, err := New(p)
	if err != nil {
		t.Fatalf("New(%+v): %v", p, err)
	}
	return f
}

// 增益恒等式：无论观测结果如何，后验均值变化都等于 K·(z − m⁻)，K = 1/(N⁻+1)。
// 这是「这确实是卡尔曼结构」的核心断言——预测、残差、增益三步在两种结果下都成立。
func TestGainIdentityBothOutcomes(t *testing.T) {
	p := Params{PriorAlpha: 1.2, PriorBeta: 2.8, Retain: 0.9, Floor: 0.25, Z: 0.84, MinObs: 3, MaxDrySteps: 30}
	for _, hit := range []bool{true, false} {
		f := mustNew(t, p)
		f.Observe(true)
		f.Observe(false)
		f.Observe(true)
		// Observe = 预测 + 计数。手工展开预测步得到 m⁻/N⁻，再验证计数步的
		// 增益恒等式（不能先调 Predict 再 Observe——那会预测两次）。
		pa := p.Retain*f.s.Alpha + (1-p.Retain)*p.PriorAlpha
		pb := p.Retain*f.s.Beta + (1-p.Retain)*p.PriorBeta
		mMinus := pa / (pa + pb)
		nMinus := pa + pb
		f.Observe(hit)
		z := 0.0
		if hit {
			z = 1
		}
		want := mMinus + (z-mMinus)/(nMinus+1)
		if got := f.Mean(); math.Abs(got-want) > 1e-12 {
			t.Fatalf("hit=%v: 增益恒等式不成立 m=%.12f want=%.12f", hit, got, want)
		}
	}
}

// 增益随证据收缩：同样一次「有写回」观测，证据多的方向被推动得更小。
// 这是与手工加减分（每步固定幅度）的本质区别。
func TestGainShrinksWithEvidence(t *testing.T) {
	p := DefaultParams()
	fresh := mustNew(t, p)
	fresh.Predict()
	mFresh := fresh.Mean()
	fresh.Observe(true)
	deltaFresh := math.Abs(fresh.Mean() - mFresh)

	mature := mustNew(t, p)
	for i := 0; i < 40; i++ { // 有产出的方向攒出可观证据
		mature.Observe(i%2 == 0)
	}
	mature.Predict()
	mMature := mature.Mean()
	mature.Observe(true)
	deltaMature := math.Abs(mature.Mean() - mMature)

	if deltaMature >= deltaFresh {
		t.Fatalf("证据多时单次观测的推动应更小: fresh=%.4f mature=%.4f", deltaFresh, deltaMature)
	}
}

// 默认参数下，新鲜方向的全干流恰在第 3 步触发——与 legacy「连续 3 轮零写回」
// 的收场节奏刻意对齐（见 DefaultParams）。改默认参数必须同步核对这条。
func TestFreshDryStreamFiresAtThirdStep(t *testing.T) {
	f := mustNew(t, DefaultParams())
	for k := 1; k <= 2; k++ {
		f.Observe(false)
		if f.ShouldStop() {
			t.Fatalf("第 %d 步不应触发（MinObs 未到或上界未进地板）", k)
		}
	}
	f.Observe(false)
	if !f.ShouldStop() {
		t.Fatalf("第 3 步应触发停手（bound=%.4f floor=%.2f）", f.Bound(), f.Floor())
	}
}

// 全干流的上界必须单调不升：证据只指向「干」时，信度不允许回摆。
func TestAllDryBoundDecreasesMonotonically(t *testing.T) {
	f := mustNew(t, DefaultParams())
	prev := f.Bound()
	for i := 0; i < 30; i++ {
		f.Observe(false)
		if b := f.Bound(); b > prev+1e-12 {
			t.Fatalf("第 %d 步上界回升: prev=%.4f now=%.4f", i+1, prev, b)
		}
		prev = f.Bound()
	}
}

// 一半步骤有写回的方向永不触发：滤波器对「有产出」的耐心是结构性的，
// 不是靠阈值加分撑出来的。
func TestSustainedOutputNeverTriggers(t *testing.T) {
	f := mustNew(t, DefaultParams())
	for i := 0; i < 1000; i++ {
		f.Observe(i%2 == 0)
		if f.ShouldStop() {
			t.Fatalf("第 %d 步误触发（bound=%.4f）", i+1, f.Bound())
		}
	}
}

// 有履历的方向更耐心：前 8 步一半有写回、随后转干，容忍步数必须长于新鲜方向。
// 这是「耐心跟着实际产出走」的核心断言（替代按入参关键词抬阈值的那套）。
func TestTrackRecordExtendsPatience(t *testing.T) {
	p := DefaultParams()
	warm := mustNew(t, p)
	for i := 0; i < 8; i++ {
		warm.Observe(i%2 == 0)
	}
	fresh := mustNew(t, p)
	fireAt := func(f *Filter) int {
		for k := 1; k <= 60; k++ {
			f.Observe(false)
			if f.ShouldStop() {
				return k
			}
		}
		return -1
	}
	stepsWarm, stepsFresh := fireAt(warm), fireAt(fresh)
	if stepsFresh != 3 {
		t.Fatalf("新鲜方向应在第 3 步触发，实际 %d", stepsFresh)
	}
	if stepsWarm <= stepsFresh {
		t.Fatalf("有履历的方向容忍应更长: warm=%d fresh=%d", stepsWarm, stepsFresh)
	}
}

// 工具失败是删失步：只向先验回落、不折入「无产出」。深干方向收到一串失败后
// 上界应升高（更不确定），而不是被失败推得更笃定「干了」——电平本身不因单步
// 删失翻转（深干方向仍低于地板是预期）；而从头到尾全失败的 worker 在滤波器里
// Obs 永不增长，结构上不可能触发，连续失败由 idlestop 的失败断路器收。
func TestPredictIsCensoredStep(t *testing.T) {
	f := mustNew(t, DefaultParams())
	for i := 0; i < 30; i++ {
		f.Observe(false)
	}
	before := f.Bound()
	f.Predict()
	if after := f.Bound(); after <= before {
		t.Fatalf("删失步应让上界向先验回落(不确定度增大): before=%.4f after=%.4f", before, after)
	}

	g := mustNew(t, DefaultParams())
	for i := 0; i < 30; i++ {
		g.Predict()
	}
	if g.ShouldStop() || g.ObsCount() != 0 {
		t.Fatalf("全删失流不允许触发停手: shouldStop=%v obs=%d", g.ShouldStop(), g.ObsCount())
	}
}

// 快照往返：Restore 后的上界与停手判定和原滤波器逐位一致。
// 重派续接（不归零）依赖这条。
func TestStateRoundTrip(t *testing.T) {
	f := mustNew(t, DefaultParams())
	for _, hit := range []bool{true, false, false, true, false, false} {
		f.Observe(hit)
	}
	g, err := Restore(DefaultParams(), f.State())
	if err != nil {
		t.Fatalf("Restore: %v", err)
	}
	if math.Abs(g.Bound()-f.Bound()) > 1e-12 || g.ShouldStop() != f.ShouldStop() || g.ObsCount() != f.ObsCount() {
		t.Fatalf("快照往返不一致: bound %f vs %f, stop %v vs %v", g.Bound(), f.Bound(), g.ShouldStop(), f.ShouldStop())
	}
}

// 损坏快照必须报错，不许悄悄回先验——静默重置会让「重派归零」这个本机制
// 要修的问题以脏数据的形态回来。
func TestRestoreRejectsInvalidState(t *testing.T) {
	cases := []State{
		{Alpha: 0, Beta: 1, Obs: 1},
		{Alpha: -1, Beta: 1, Obs: 1},
		{Alpha: 1, Beta: 0, Obs: 0},
		{Alpha: math.NaN(), Beta: 1, Obs: 1},
		{Alpha: math.Inf(1), Beta: 1, Obs: 1},
		{Alpha: 1, Beta: 1, Obs: -1},
	}
	for _, st := range cases {
		if _, err := Restore(DefaultParams(), st); err == nil {
			t.Fatalf("快照 %+v 应被拒绝", st)
		}
	}
}

// 参数范围校验。
func TestValidateRejectsOutOfRange(t *testing.T) {
	base := DefaultParams()
	mutate := []struct {
		name string
		p    Params
	}{
		{"PriorAlpha=0", func() Params { p := base; p.PriorAlpha = 0; return p }()},
		{"PriorBeta<0", func() Params { p := base; p.PriorBeta = -1; return p }()},
		{"Retain=1", func() Params { p := base; p.Retain = 1; return p }()},
		{"Retain<0", func() Params { p := base; p.Retain = -0.1; return p }()},
		{"Floor=0", func() Params { p := base; p.Floor = 0; return p }()},
		{"Floor=1", func() Params { p := base; p.Floor = 1; return p }()},
		{"Z<0", func() Params { p := base; p.Z = -1; return p }()},
		{"MinObs=0", func() Params { p := base; p.MinObs = 0; return p }()},
		{"MaxDrySteps<MinObs", func() Params { p := base; p.MaxDrySteps = 2; return p }()},
	}
	for _, c := range mutate {
		if err := c.p.Validate(); err == nil {
			t.Fatalf("%s 应被拒绝", c.name)
		}
	}
}

// 可达性校验：全干流的稳态上界压不进地板时，停手规则永不触发，必须建参时报错。
// 实算：先验 8 个伪观测 + ρ=0.9 时地板 0.15 触发不了（稳态上界 0.19）。
func TestValidateRejectsUnreachableFloor(t *testing.T) {
	unreachable := Params{PriorAlpha: 2.4, PriorBeta: 5.6, Retain: 0.9, Floor: 0.15, Z: 0.84, MinObs: 3, MaxDrySteps: 50}
	if err := unreachable.Validate(); err == nil {
		t.Fatal("稳态上界高于地板的参数应被拒绝")
	}
	reachable := unreachable
	reachable.Floor = 0.30 // 同参数、地板抬到 0.30：第 5 步可达
	if err := reachable.Validate(); err != nil {
		t.Fatalf("可达参数不应被拒绝: %v", err)
	}
}
