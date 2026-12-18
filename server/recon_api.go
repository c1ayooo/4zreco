// 4zrecon 模板仓的 HTTP 面：状态/配置/同步/取消/回退/重载。
package server

import (
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/c1ayooo/4zreco/traffic"
	"github.com/c1ayooo/4zrecon/source"
)

type reconConfigDTO struct {
	Repo             string `json:"repo"`
	Ref              string `json:"ref"`
	Token            string `json:"token"` // 读取时掩码；写入时留空=保持，"-"=清除
	TokenSet         bool   `json:"token_set"`
	Proxy            string `json:"proxy"`
	IntervalMinutes  int    `json:"interval_minutes"`
	MaintenanceProxy string `json:"maintenance_proxy"`
}

type reconSyncDTO struct {
	Running             bool           `json:"running"`
	Phase               string         `json:"phase,omitempty"`
	StartedAt           *time.Time     `json:"started_at,omitempty"`
	StateError          string         `json:"state_error,omitempty"`
	Repo                string         `json:"repo,omitempty"`
	Ref                 string         `json:"ref,omitempty"`
	Commit              string         `json:"commit,omitempty"`
	PreviousCommit      string         `json:"previous_commit,omitempty"`
	Head                string         `json:"head,omitempty"`
	Revision            string         `json:"revision,omitempty"`
	SyncedAt            *time.Time     `json:"synced_at,omitempty"`
	LastCheckAt         *time.Time     `json:"last_check_at,omitempty"`
	FileCount           int            `json:"file_count"`
	ConsecutiveFailures int            `json:"consecutive_failures"`
	LastResult          *source.Result `json:"last_result,omitempty"`
}

type reconEngineDTO struct {
	Loaded   bool   `json:"loaded"`
	Revision string `json:"revision,omitempty"`
	Fingers  int    `json:"fingers"`
	POCs     int    `json:"pocs"`
	Entries  int    `json:"entries"`
	Error    string `json:"error,omitempty"`
}

func (s *Server) reconConfigDTO() reconConfigDTO {
	pg := s.m.pg
	repo := strings.TrimSpace(settingString(pg, settingReconRepo))
	if repo == "" {
		repo = defaultReconRepo
	}
	ref := strings.TrimSpace(settingString(pg, settingReconRef))
	if ref == "" {
		ref = defaultReconRef
	}
	rawToken := strings.TrimSpace(settingString(pg, settingReconToken))
	return reconConfigDTO{
		Repo:             repo,
		Ref:              ref,
		Token:            maskSecret(rawToken),
		TokenSet:         rawToken != "",
		Proxy:            strings.TrimSpace(settingString(pg, settingReconProxy)),
		IntervalMinutes:  intSetting(pg, settingReconIntervalMin, defaultReconIntervalMin),
		MaintenanceProxy: s.m.vulnIntelProxy(),
	}
}

// reconStatus 读模板源状态 + 引擎加载摘要 + 脱敏配置。
func (s *Server) reconStatus(w http.ResponseWriter, r *http.Request) {
	if pg := s.pg(w); pg == nil {
		return
	}
	if s.m == nil || s.m.recon == nil || s.m.recon.src == nil {
		writeErr(w, 503, "4zrecon 模板源未初始化")
		return
	}
	st := s.m.recon.src.Status()
	state := st.State
	syncDTO := reconSyncDTO{
		Running:             st.Running,
		Phase:               st.Phase,
		StartedAt:           st.StartedAt,
		StateError:          st.StateError,
		Repo:                state.Repo,
		Ref:                 state.Ref,
		Commit:              state.Commit,
		PreviousCommit:      state.PreviousCommit,
		Head:                state.Head,
		Revision:            state.Revision,
		FileCount:           len(state.Files),
		ConsecutiveFailures: state.ConsecutiveFailures,
		LastResult:          state.LastResult,
	}
	if !state.SyncedAt.IsZero() {
		t := state.SyncedAt
		syncDTO.SyncedAt = &t
	}
	if !state.LastCheckAt.IsZero() {
		t := state.LastCheckAt
		syncDTO.LastCheckAt = &t
	}
	eng, rev, loadErr := s.m.recon.snapshot()
	engDTO := reconEngineDTO{Revision: rev, Error: loadErr}
	if eng != nil {
		engDTO.Loaded = true
		engDTO.Fingers = len(eng.Fingers.Names())
		engDTO.POCs = eng.POCs.Count()
		engDTO.Entries = len(eng.LocalKB)
	}
	writeJSON(w, 200, map[string]any{
		"config": s.reconConfigDTO(),
		"sync":   syncDTO,
		"engine": engDTO,
		"defaults": map[string]any{
			"repo":             defaultReconRepo,
			"ref":              defaultReconRef,
			"interval_minutes": defaultReconIntervalMin,
		},
		"next_tick_hint": "默认每 6 小时检查一次（启动后约 20 秒首检）；改配置下一趟生效",
	})
}

// reconSaveConfig 保存模板源配置。token 留空=保持，"-"=清除。
func (s *Server) reconSaveConfig(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var req struct {
		Repo            *string `json:"repo"`
		Ref             *string `json:"ref"`
		Token           *string `json:"token"`
		Proxy           *string `json:"proxy"`
		IntervalMinutes *int    `json:"interval_minutes"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, 400, err.Error())
		return
	}
	if req.Repo != nil {
		v := strings.TrimSpace(*req.Repo)
		if v != "" {
			if _, err := source.ParseRepo(v); err != nil {
				writeErr(w, 400, err.Error())
				return
			}
			if err := pg.SetSetting(settingReconRepo, v); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
		}
	}
	if req.Ref != nil {
		if err := pg.SetSetting(settingReconRef, strings.TrimSpace(*req.Ref)); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	if req.Token != nil {
		v := strings.TrimSpace(*req.Token)
		switch v {
		case "":
			// 留空=保持
		case "-":
			if err := pg.SetSetting(settingReconToken, ""); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
		default:
			if err := pg.SetSetting(settingReconToken, v); err != nil {
				writeErr(w, 500, err.Error())
				return
			}
		}
	}
	if req.Proxy != nil {
		p := strings.TrimSpace(*req.Proxy)
		if p != "" {
			if _, err := traffic.ValidateProxyURL(p); err != nil {
				writeErr(w, 400, err.Error())
				return
			}
		}
		if err := pg.SetSetting(settingReconProxy, p); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	if req.IntervalMinutes != nil {
		mn := *req.IntervalMinutes
		if mn < 0 {
			mn = 0
		}
		if err := pg.SetSetting(settingReconIntervalMin, fmt.Sprintf("%d", mn)); err != nil {
			writeErr(w, 500, err.Error())
			return
		}
	}
	writeJSON(w, 200, map[string]any{"ok": true})
}

// reconSyncNow 触发一趟模板同步（已有趟在跑时 409）。
func (s *Server) reconSyncNow(w http.ResponseWriter, r *http.Request) {
	if pg := s.pg(w); pg == nil {
		return
	}
	if err := s.m.ReconSyncNow(); err != nil {
		if errors.Is(err, source.ErrRunning) {
			writeErr(w, 409, "已有一趟模板同步在进行中")
			return
		}
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"accepted": true})
}

// reconSyncCancel 取消当前同步趟（协作式）。
func (s *Server) reconSyncCancel(w http.ResponseWriter, r *http.Request) {
	if pg := s.pg(w); pg == nil {
		return
	}
	writeJSON(w, 200, map[string]any{"cancelling": s.m.ReconCancelSync()})
}

// reconRollback 回退到上一次成功同步的提交。
func (s *Server) reconRollback(w http.ResponseWriter, r *http.Request) {
	if pg := s.pg(w); pg == nil {
		return
	}
	commit, err := s.m.ReconRollback()
	if err != nil {
		if errors.Is(err, source.ErrRunning) || errors.Is(err, source.ErrNoRollback) {
			writeErr(w, 409, err.Error())
			return
		}
		writeErr(w, 400, err.Error())
		return
	}
	writeJSON(w, 200, map[string]any{"accepted": true, "commit": commit})
}

// reconReload 从当前 tree 重新加载引擎（磁盘手工改动后修复用）。
func (s *Server) reconReload(w http.ResponseWriter, r *http.Request) {
	if pg := s.pg(w); pg == nil {
		return
	}
	if s.m == nil || s.m.recon == nil {
		writeErr(w, 503, "4zrecon 模板源未初始化")
		return
	}
	s.m.recon.reload()
	eng, rev, loadErr := s.m.recon.snapshot()
	dto := reconEngineDTO{Revision: rev, Error: loadErr}
	if eng != nil {
		dto.Loaded = true
		dto.Fingers = len(eng.Fingers.Names())
		dto.POCs = eng.POCs.Count()
		dto.Entries = len(eng.LocalKB)
	}
	writeJSON(w, 200, dto)
}
