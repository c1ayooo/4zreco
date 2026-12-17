package server

// 目标连续不可达的「退避自动重试」（v0.12.19）。
//
// v0.12.18 的熔断一旦暂停就永久停住，任务会被甩死；本文件把暂停改成退避：
// 5m → 15m → 30m → 60m → 120m（封顶），到点自动恢复并清零失败窗口再试；
// 仍不可达就再次暂停、进入下一档。用户手动暂停/继续会接管节奏并重置退避级别。

import (
	"fmt"
	"log"
	"time"
)

var egressResumeBackoff = []time.Duration{
	5 * time.Minute, 15 * time.Minute, 30 * time.Minute, time.Hour, 2 * time.Hour,
}

// egressResumeDelay 返回第 level 次退避的等待时长（level 从 1 开始，超出取最后一档）。
func egressResumeDelay(level int) time.Duration {
	if level < 1 {
		level = 1
	}
	if level > len(egressResumeBackoff) {
		level = len(egressResumeBackoff)
	}
	return egressResumeBackoff[level-1]
}

type egressResumeState struct {
	timer *time.Timer
	level int
}

// scheduleEgressResume 为任务安排下一次自动恢复，返回等待时长与本次退避级别。
// 同一任务重复暂停只会保留一个 timer，级别持续递增。
func (s *Server) scheduleEgressResume(taskID string) (time.Duration, int) {
	if s == nil || taskID == "" {
		return 0, 0
	}
	s.egressMu.Lock()
	if s.egressResume == nil {
		s.egressResume = map[string]*egressResumeState{}
	}
	st := s.egressResume[taskID]
	if st == nil {
		if len(s.egressResume) >= 512 {
			for k, old := range s.egressResume {
				if old.timer != nil {
					old.timer.Stop()
				}
				delete(s.egressResume, k)
				break
			}
		}
		st = &egressResumeState{}
		s.egressResume[taskID] = st
	}
	st.level++
	if st.timer != nil {
		st.timer.Stop()
	}
	delay := egressResumeDelay(st.level)
	level := st.level
	st.timer = time.AfterFunc(delay, func() { s.fireEgressResume(taskID, level) })
	s.egressMu.Unlock()
	log.Printf("[egress] task %s 已暂停，%s 后自动恢复（第 %d 次退避）", taskID, delay, level)
	return delay, level
}

// fireEgressResume 到点恢复任务；任务已终态、被人工恢复/暂停或已删除时放弃本次恢复。
func (s *Server) fireEgressResume(taskID string, level int) {
	s.egressMu.Lock()
	st := s.egressResume[taskID]
	if st == nil || st.level != level {
		s.egressMu.Unlock()
		return
	}
	st.timer = nil
	s.egressMu.Unlock()

	t, ok := s.m.Task(taskID)
	if !ok {
		s.cancelEgressResume(taskID)
		return
	}
	lc := t.lifecycleSnapshot()
	if isTerminalStatus(lc.Status) || !lc.Paused {
		// 已经结束，或被用户手动恢复/暂停：平台不再干预，重置退避级别。
		s.cancelEgressResume(taskID)
		return
	}
	s.engine.ForgetEgress(taskID) // 清零失败窗口，给目标一个干净的观察期
	if _, err := s.applyTaskControlWithCause(t, "resume", nil); err != nil {
		log.Printf("[egress] task %s 自动恢复失败（第 %d 次退避）: %v", taskID, level, err)
		s.cancelEgressResume(taskID)
		return
	}
	log.Printf("[egress] task %s 已自动恢复（第 %d 次退避），重新尝试目标", taskID, level)
	s.engine.EmitSystemActivity(t, fmt.Sprintf(
		"目标连续不可达熔断：已按退避自动恢复并重新尝试（第 %d 次，冷却 %s）。若仍不可达会在下一档退避后再次重试。",
		level, egressResumeDelay(level).Round(time.Second)))
}

// cancelEgressResume 停止并清空一个任务的自动恢复（用户手动控制/任务结束/关停）。
func (s *Server) cancelEgressResume(taskID string) {
	if s == nil || taskID == "" {
		return
	}
	s.egressMu.Lock()
	if st := s.egressResume[taskID]; st != nil {
		if st.timer != nil {
			st.timer.Stop()
		}
		delete(s.egressResume, taskID)
	}
	s.egressMu.Unlock()
}

// stopAllEgressResumes 在 Server.Close 时停掉全部退避 timer，避免关库后回调。
func (s *Server) stopAllEgressResumes() {
	if s == nil {
		return
	}
	s.egressMu.Lock()
	for id, st := range s.egressResume {
		if st.timer != nil {
			st.timer.Stop()
		}
		delete(s.egressResume, id)
	}
	s.egressMu.Unlock()
}
