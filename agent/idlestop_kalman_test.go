package agent

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/c1ayooo/4zreco/db"
	"github.com/c1ayooo/4zreco/kalman"
)

// newKalmanStopper 建一个显式 kalman 模式的 stopper（绕开环境开关，测试两种
// 模式的行为差异不依赖环境变量）。
func newKalmanStopper(t *testing.T, writes func() WriteCounts) *idleStopper {
	t.Helper()
	f, err := kalman.New(kalman.DefaultParams())
	if err != nil {
		t.Fatalf("kalman.New: %v", err)
	}
	return newIdleStopperEst(writes, f)
}

// kalman 模式对齐 legacy 的底线：新鲜方向连续 3 个干步要收场。这是灰度对比
// 「只差耐心、不差反应速度」的锚点。
func TestKalmanStopperFiresAtThirdDryStep(t *testing.T) {
	fw := &fakeWrites{}
	s := newKalmanStopper(t, fw.get)
	ageStopper(s, time.Hour)
	for i := 0; i < 2; i++ {
		s.advance(false)
		if prevent, _ := s.peek(); prevent {
			t.Fatalf("第 %d 个干步就要求收场", i+1)
		}
	}
	s.advance(false)
	if prevent, reason := s.peek(); !prevent {
		t.Fatal("第 3 个干步应要求收场")
	} else if !strings.Contains(reason, "产出率后验") || !strings.Contains(reason, "观测") {
		t.Errorf("收场原因应带后验可解释信息: %q", reason)
	}
}

// 写回折入 + 冷静期：深干方向一次写回会把 hit 折进滤波器，轮计数归零；写回后
// 至少 patience 轮内不许再提示（防抖在轮计数侧，不在滤波器侧）。
func TestKalmanStopperWriteFoldsAndResetsPatience(t *testing.T) {
	fw := &fakeWrites{}
	s := newKalmanStopper(t, fw.get)
	ageStopper(s, time.Hour)
	s.advance(false)
	s.advance(false)

	fw.addFacts(1)   // 写回工具（不走 advance）
	s.advance(false) // 下一个干步的 refresh 命中：hit 折入、轮计数清零
	if s.rounds != 0 {
		t.Fatalf("写回后轮计数应清零，实际 %d", s.rounds)
	}
	if s.est.ObsCount() != 3 || s.est.Mean() <= kalman.DefaultParams().PriorAlpha/(kalman.DefaultParams().PriorAlpha+kalman.DefaultParams().PriorBeta) {
		t.Fatalf("写回应折成 hit 观测: obs=%d mean=%.3f", s.est.ObsCount(), s.est.Mean())
	}
	// 深干稳态下 bound 仍可能低于地板，但轮计数刚清零——至少 2 轮内不许收场。
	for i := 0; i < 2; i++ {
		s.advance(false)
		if prevent, _ := s.peek(); prevent {
			t.Fatalf("写回后第 %d 个干步就被收场，冷静期失效", i+1)
		}
	}
}

// 全失败 worker：失败步在滤波器里是删失（Obs 不增长、上界不降），滤波器结构上
// 不触发；失败断路器必须在滤波器够不着时把门打开——否则坏环境烧穿预算。
func TestKalmanStopperCensorsFailuresThenBreakerOpens(t *testing.T) {
	fw := &fakeWrites{}
	s := newKalmanStopper(t, fw.get)
	ageStopper(s, time.Hour)
	for i := 0; i < 10; i++ {
		s.advance(true) // 工具全失败
		if prevent, _ := s.peek(); prevent {
			t.Fatalf("第 %d 个失败步就被收场：删失步不应累积「无产出」证据", i+1)
		}
	}
	if s.est.ObsCount() != 0 {
		t.Fatalf("删失步不应折入观测: obs=%d", s.est.ObsCount())
	}
	// 断路器输入走 valueTracker（observeTool）：失败 ≥3 且失败率 ≥60%。
	for i := 0; i < 4; i++ {
		s.observeTool("Bash", []byte(`{}`), true)
	}
	if prevent, reason := s.peek(); !prevent {
		t.Fatal("失败断路器应开门收场")
	} else if !strings.Contains(reason, "失败") {
		t.Errorf("断路器收场原因应带失败计数: %q", reason)
	}
}

// 有履历的方向更耐心：前 8 步一半有写回，转干后的收场必须晚于新鲜方向的第 3 步。
// 「耐心跟着实际产出走」在钩子层的端到端断言（替代按入参关键词抬阈值）。
func TestKalmanStopperTrackRecordExtendsPatience(t *testing.T) {
	fw := &fakeWrites{}
	s := newKalmanStopper(t, fw.get)
	ageStopper(s, time.Hour)
	for i := 0; i < 8; i++ {
		if i%2 == 0 {
			fw.addFacts(1)
		}
		s.advance(false)
	}
	dryToFire := -1
	for k := 1; k <= 40; k++ {
		s.advance(false)
		if prevent, _ := s.peek(); prevent {
			dryToFire = k
			break
		}
	}
	if dryToFire <= idleStopRounds {
		t.Fatalf("有履历的方向容忍应长于 %d 轮，实际 %d", idleStopRounds, dryToFire)
	}
}

// 高价值命中抬耐心下限：depthProgress ≥1（深挖验证）时至少 idleStopHighRounds 轮。
func TestKalmanStopperHighValueRaisesPatience(t *testing.T) {
	fw := &fakeWrites{}
	s := newKalmanStopper(t, fw.get)
	ageStopper(s, time.Hour)
	// 一次 audit_finding 成功 → depthProgress=1（observeTool 的加分路径）。
	s.observeTool("audit_finding", []byte(`{"name":"x"}`), false)
	for i := 0; i < idleStopRounds; i++ {
		s.advance(false)
	}
	if prevent, _ := s.peek(); prevent {
		t.Fatalf("深挖方向 %d 个干步不应收场（耐心下限 %d）", idleStopRounds, idleStopHighRounds)
	}
}

// persistFinal：收尾前最后一次写回（不经过 advance）必须折进快照。
func TestKalmanPersistFinalFoldsPendingWrite(t *testing.T) {
	fw := &fakeWrites{}
	s := newKalmanStopper(t, fw.get)
	ageStopper(s, time.Hour)
	s.advance(false)
	fw.addFacts(1) // 收官写回，之后 run 直接结束
	var got kalman.State
	h := wrapIdleStop(nil, fw.get, nil, s.est, func(st kalman.State) { got = st })
	h.persistFinal()
	if got.Obs != 2 {
		t.Fatalf("终态快照应含收官写回的 hit 观测: obs=%d", got.Obs)
	}
}

// 快照解析：payload.kalman 正常/缺失/损坏三态。
func TestKalmanStateFromPayload(t *testing.T) {
	ok := json.RawMessage(`{"summary":"x","kalman":{"alpha":1.5,"beta":3.2,"obs":7}}`)
	if st := kalmanStateFromPayload(ok); st == nil || st.Obs != 7 || st.Alpha != 1.5 {
		t.Fatalf("正常快照应解析: %+v", st)
	}
	if st := kalmanStateFromPayload(json.RawMessage(`{"summary":"x"}`)); st != nil {
		t.Fatalf("缺 kalman 键应返回 nil: %+v", st)
	}
	if st := kalmanStateFromPayload(json.RawMessage(`{"kalman":{"alpha":"bad"}}`)); st != nil {
		t.Fatalf("损坏快照应返回 nil: %+v", st)
	}
	if st := kalmanStateFromPayload(json.RawMessage(`not json`)); st != nil {
		t.Fatalf("非 JSON payload 应返回 nil: %+v", st)
	}
}

// 环境开关：kalman 是默认；只有显式写 legacy 才退回手工价值分判据。回退必须是
// 一个明确动作——未设、空白、拼写错误的值都不该把线上悄悄降回 legacy。
func TestIdleStopEstimatorEnvSwitch(t *testing.T) {
	t.Setenv("ZRECO_IDLESTOP_ESTIMATOR", "")
	if !idleStopEstimatorEnabled() {
		t.Fatal("未设应默认启用 kalman 估计器")
	}
	t.Setenv("ZRECO_IDLESTOP_ESTIMATOR", "kalman")
	if !idleStopEstimatorEnabled() {
		t.Fatal("ZRECO_IDLESTOP_ESTIMATOR=kalman 应启用估计器")
	}
	t.Setenv("ZRECO_IDLESTOP_ESTIMATOR", " Legacy ")
	if idleStopEstimatorEnabled() {
		t.Fatal("legacy 值（大小写、首尾空白不敏感）不应启用估计器")
	}
	t.Setenv("ZRECO_IDLESTOP_ESTIMATOR", "legazy")
	if !idleStopEstimatorEnabled() {
		t.Fatal("未知值应落在默认（kalman），而不是回退")
	}
}

// 装配层默认：不设环境变量时 worker run 拿到的是滤波器与快照回调，而不是
// legacy 路径的 nil,nil——开关翻转必须落到 intentEstimator 的返回值上，否则
// 默认值只翻在开关函数里、线上行为没变。
func TestIntentEstimatorDefaultsToKalman(t *testing.T) {
	intent := &db.Node{ID: 7, Payload: json.RawMessage(`{"summary":"x"}`)}
	t.Setenv("ZRECO_IDLESTOP_ESTIMATOR", "")
	est, persist := intentEstimator(nil, intent)
	if est == nil || persist == nil {
		t.Fatalf("默认应装配 kalman 估计器: est=%v persist=%v", est != nil, persist != nil)
	}
	if st := est.State(); st.Obs != 0 {
		t.Fatalf("无快照的意图应从先验起跑: %+v", st)
	}
	t.Setenv("ZRECO_IDLESTOP_ESTIMATOR", "legacy")
	if est, persist := intentEstimator(nil, intent); est != nil || persist != nil {
		t.Fatalf("legacy 应返回 nil,nil: est=%v persist=%v", est != nil, persist != nil)
	}
}

// 耐心跟着最近的产出走：写回把 recent 计数清零，耐心回到 3——「耐心是写回后的
// 防抖，长期履历归滤波器」。防的是回放里实measured 的缺陷：run 前段几次关键词
// 命中把耐心锁成整场 7 轮，纯干尾巴收不掉。
func TestKalmanPatienceResetsOnWrite(t *testing.T) {
	fw := &fakeWrites{}
	s := newKalmanStopper(t, fw.get)
	s.observeTool("audit_finding", []byte(`{"name":"x"}`), false)
	if got := s.patienceLocked(); got != idleStopHighRounds {
		t.Fatalf("深挖后耐心应为 %d，实际 %d", idleStopHighRounds, got)
	}
	fw.addFacts(1)
	s.advance(false) // refreshLocked 命中：recent 清零
	if got := s.patienceLocked(); got != idleStopRounds {
		t.Fatalf("写回后耐心应回到 %d，实际 %d", idleStopRounds, got)
	}
}
