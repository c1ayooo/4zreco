package server

import (
	"testing"
	"time"

	"github.com/c1ayooo/4zreco/traffic"
)

// TestWaitRecorderReady 锁住启动等待的三个契约：捕获关闭时没有录制代理，不等；
// 就绪后立刻返回（且返回时不可能是「未就绪」）；一直不就绪就等到超时。
// 断言只卡下界与状态，不卡上界——CI 高负载下轮询被拉长不算失败。
func TestWaitRecorderReady(t *testing.T) {
	t.Run("捕获关闭不等", func(t *testing.T) {
		m := &Manager{}
		m.recorderDown.Store(true)
		start := time.Now()
		m.waitRecorderReady(10 * time.Second)
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("捕获关闭时没有录制代理，不应等待，实际耗时 %v", elapsed)
		}
	})

	t.Run("就绪后返回", func(t *testing.T) {
		m := &Manager{traffic: &traffic.Traffic{}, trafficOn: true}
		m.recorderDown.Store(true)
		flipped := make(chan struct{})
		go func() {
			time.Sleep(60 * time.Millisecond)
			m.recorderDown.Store(false)
			close(flipped)
		}()
		m.waitRecorderReady(10 * time.Second)
		select {
		case <-flipped:
		default:
			t.Fatal("录制代理还没就绪就返回了")
		}
		if !m.RecorderReady() {
			t.Fatal("返回时录制代理应已就绪")
		}
	})

	t.Run("未就绪等到超时", func(t *testing.T) {
		m := &Manager{traffic: &traffic.Traffic{}, trafficOn: true}
		m.recorderDown.Store(true)
		start := time.Now()
		m.waitRecorderReady(80 * time.Millisecond)
		if elapsed := time.Since(start); elapsed < 80*time.Millisecond {
			t.Fatalf("未就绪应等到超时，实际 %v 就返回了", elapsed)
		}
		if m.RecorderReady() {
			t.Fatal("等待不能把未就绪当成就绪")
		}
	})
}
