package server

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/c1ayooo/4zreco/db"
	"github.com/c1ayooo/4zreco/sidequestion"
)

// =====================================================================
// projects（任务/对话的归属主轴）
//
// 项目是任务的归属与隔离单位：任务挂项目，任务列表按项目过滤。项目范围是运营者
// 录入的组织定义，在该项目下建任务时种入任务的初始 task_scope。响应直接序列化
// db.Project（与 conversations 同款，无 DTO）。
// =====================================================================

const maxProjectNameRunes = 120

// Create-request rejections for an unusable project_id.
var (
	errProjectMissing      = errors.New("归属项目不存在")
	errProjectArchived     = errors.New("归属项目已归档，不能挂新任务")
	errTaskProjectRequired = errors.New("任务必须挂在项目下：请在顶栏选择项目；如还没有项目，请先创建")
)

// resolveTaskProject validates the optional project_id of a create request: the
// project must exist and be active to receive new tasks. nil (or <=0) means
// "no project" and returns (nil, nil).
func (s *Server) resolveTaskProject(raw *int64) (*int64, error) {
	if raw == nil || *raw <= 0 {
		return nil, nil
	}
	if s.m == nil || s.m.pg == nil {
		return nil, errors.New("管理后台数据源(PostgreSQL)未连接")
	}
	p, err := s.m.pg.Projects().GetProject(*raw)
	if err != nil {
		return nil, err
	}
	if p.ID == 0 {
		return nil, errProjectMissing
	}
	if p.Status != db.ProjectStatusActive {
		return nil, errProjectArchived
	}
	id := p.ID
	return &id, nil
}

// writeProjectResolveError maps a resolveTaskProject failure: a client-correctable
// rejection is a 400, anything else a 500.
func writeProjectResolveError(w http.ResponseWriter, err error) {
	if errors.Is(err, errProjectMissing) || errors.Is(err, errProjectArchived) || errors.Is(err, errTaskProjectRequired) {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeErr(w, http.StatusInternalServerError, err.Error())
}

// requireTaskProject 关闭「绕过项目直建任务」的口子：只要部署里存在项目，新任务
// 就必须挂一个 active 项目——顶栏按项目过滤时未挂任务会不可见，项目级 scope 与
// 统计也被旁路。零项目部署保持放行（UI 引导先建项目，同时兼容脚本直建任务）。
// 传入已带 project_id 时等价于 resolveTaskProject（存在性/归档校验）。
func (s *Server) requireTaskProject(raw *int64) (*int64, error) {
	if raw != nil && *raw > 0 {
		return s.resolveTaskProject(raw)
	}
	if s.m == nil || s.m.pg == nil {
		return nil, nil // 无 PG 的降级测试场景：与历史行为一致
	}
	projects, err := s.m.pg.Projects().ListProjects()
	if err != nil {
		return nil, fmt.Errorf("查询项目失败: %w", err)
	}
	if len(projects) == 0 {
		return nil, nil
	}
	return nil, errTaskProjectRequired
}

func (s *Server) listProjects(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	projects, err := pg.Projects().ListProjects()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"projects": projects})
}

func (s *Server) createProject(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	name, ok := validateProjectName(w, req.Name)
	if !ok {
		return
	}
	p, err := pg.Projects().CreateProject(name, strings.TrimSpace(req.Description))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) updateProject(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := projectID(w, r)
	if !ok {
		return
	}
	var req struct {
		Name        string `json:"name"`
		Description string `json:"description"`
		Status      string `json:"status"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	name, ok := validateProjectName(w, req.Name)
	if !ok {
		return
	}
	status := req.Status
	if status == "" {
		status = db.ProjectStatusActive
	}
	if status != db.ProjectStatusActive && status != db.ProjectStatusArchived {
		writeErr(w, http.StatusBadRequest, "status 只能为 active 或 archived")
		return
	}
	p, err := pg.Projects().UpdateProject(id, name, strings.TrimSpace(req.Description), status)
	if errors.Is(err, db.ErrProjectNotFound) {
		writeErr(w, http.StatusNotFound, "项目不存在")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, p)
}

// deleteProject 删项目 = 删干净：先删挂载的对话（取消在途 chat 后一把删），再逐个
// 完整删除挂在项目下的活任务（与单任务删除端点同一条 teardown），最后删项目行。
// 归档冷任务不在此列——归档包必须可恢复，它们只随项目行解除挂载（FK ON DELETE
// SET NULL）。
//
// 这里用 Background：级联要么删完要么明确报错，客户端断连不留半个删了一半的
// 项目。任务删除中途失败时，已删的任务不回滚，错误文案带出进度；重试自愈
// （已删任务退出活任务列表）。
func (s *Server) deleteProject(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := projectID(w, r)
	if !ok {
		return
	}
	p, err := pg.Projects().GetProject(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if p.ID == 0 {
		writeErr(w, http.StatusNotFound, "项目不存在")
		return
	}
	taskIDs, err := pg.Projects().ProjectLiveTaskIDs(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	convIDs, err := pg.Projects().ProjectConversationIDs(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	// 对话先删：本仓库 conversations.task_id 的 FK 是 ON DELETE CASCADE，若先删任务，
	// 绑定任务的对话会随任务级联消失，圈定列表就落空了。先取消在途 chat 与旁路
	// 提问（与批量删除端点同款），再一把删，计数也如实。
	for _, cid := range convIDs {
		s.cancelConversation(cid)
		s.cancelSideWhere(func(p sidequestion.Parent) bool { return p.ConversationID == cid })
	}
	convDeleted, err := pg.DeleteConversations(convIDs)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	tasksDeleted := 0
	var warnings []string
	for _, tid := range taskIDs {
		_, err := s.deleteTaskFully(context.Background(), strconv.FormatInt(tid, 10), DeleteTaskOptions{})
		if err == nil {
			tasksDeleted++
			continue
		}
		var committed *taskDeleteCommittedError
		if errors.As(err, &committed) {
			// DB 已删、仅外部清理未竟：任务视为已删，警告随响应带回。
			tasksDeleted++
			warnings = append(warnings, fmt.Sprintf("#%d：%v", tid, err))
			continue
		}
		// 被拒（屏障占用 / Agent 未静默 / 旁路提问未排空）按 409 原样透传原因；
		// 其余按 500。已删任务不回滚，文案带出进度，重试自愈。
		cause, status := err, http.StatusInternalServerError
		var rejected *taskDeleteRejectedError
		if errors.As(err, &rejected) {
			cause, status = rejected.err, http.StatusConflict
		}
		msg := fmt.Sprintf("#%d：%v", tid, cause)
		if tasksDeleted > 0 {
			msg = fmt.Sprintf("已删 %d 个任务后中止：%s", tasksDeleted, msg)
		}
		writeErr(w, status, msg)
		return
	}

	if err := pg.Projects().DeleteProject(id); err != nil {
		if errors.Is(err, db.ErrProjectNotFound) {
			writeErr(w, http.StatusNotFound, "项目不存在")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	resp := map[string]any{
		"ok":                    true,
		"tasks_deleted":         tasksDeleted,
		"conversations_deleted": len(convDeleted),
	}
	if len(warnings) > 0 {
		resp["cleanup_warning"] = strings.Join(warnings, "; ")
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *Server) addProjectScope(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := projectID(w, r)
	if !ok {
		return
	}
	var req struct {
		Scope  string `json:"scope"`
		Reason string `json:"reason"`
	}
	if err := decode(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(req.Scope) == "" {
		writeErr(w, http.StatusBadRequest, "范围内容不能为空")
		return
	}
	p, err := pg.Projects().GetProject(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if p.ID == 0 {
		writeErr(w, http.StatusNotFound, "项目不存在")
		return
	}
	added, skipped, invalid, errMsgs := pg.Projects().AddProjectScope(id, strings.Split(req.Scope, "\n"), strings.TrimSpace(req.Reason))
	updated, err := pg.Projects().GetProject(id)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"added": added, "skipped": skipped, "invalid": invalid,
		"errors": errMsgs, "project": updated,
	})
}

func (s *Server) deleteProjectScope(w http.ResponseWriter, r *http.Request) {
	pg := s.pg(w)
	if pg == nil {
		return
	}
	id, ok := projectID(w, r)
	if !ok {
		return
	}
	scopeID, ok := pathInt(r, "sid")
	if !ok || scopeID <= 0 {
		writeErr(w, http.StatusBadRequest, "范围规则 id 无效")
		return
	}
	if err := pg.Projects().DeleteProjectScope(id, scopeID); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func projectID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, ok := pathInt(r, "id")
	if !ok || id <= 0 {
		writeErr(w, http.StatusBadRequest, "项目 id 无效")
		return 0, false
	}
	return id, true
}

func validateProjectName(w http.ResponseWriter, raw string) (string, bool) {
	name := strings.TrimSpace(raw)
	if name == "" {
		writeErr(w, http.StatusBadRequest, "项目名称不能为空")
		return "", false
	}
	if utf8.RuneCountInString(name) > maxProjectNameRunes {
		writeErr(w, http.StatusBadRequest, fmt.Sprintf("项目名称最多 %d 个字符", maxProjectNameRunes))
		return "", false
	}
	return name, true
}
