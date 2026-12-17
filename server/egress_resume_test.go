package server

import (
	"testing"
	"time"
)

func TestEgressResumeBackoffSequence(t *testing.T) {
	want := []time.Duration{5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour}
	for i, w := range want {
		if got := egressResumeDelay(i + 1); got != w {
			t.Fatalf("level %d = %v, want %v", i+1, got, w)
		}
	}
	if got := egressResumeDelay(99); got != want[len(want)-1] {
		t.Fatalf("超上限应封顶 %v，得到 %v", want[len(want)-1], got)
	}
	if got := egressResumeDelay(0); got != want[0] {
		t.Fatalf("level<1 应取第一档 %v，得到 %v", want[0], got)
	}
}

// 同一任务重复暂停只保留一个 timer，级别持续递增；取消后状态清空。
func TestEgressResumeScheduleAndCancel(t *testing.T) {
	s := &Server{}
	if d, lv := s.scheduleEgressResume("t1"); d != 5*time.Minute || lv != 1 {
		t.Fatalf("first schedule d=%v lv=%d", d, lv)
	}
	if d, lv := s.scheduleEgressResume("t1"); d != 15*time.Minute || lv != 2 {
		t.Fatalf("second schedule d=%v lv=%d", d, lv)
	}
	s.cancelEgressResume("t1")
	s.egressMu.Lock()
	_, exists := s.egressResume["t1"]
	s.egressMu.Unlock()
	if exists {
		t.Fatal("取消后仍残留自动恢复状态")
	}
}
