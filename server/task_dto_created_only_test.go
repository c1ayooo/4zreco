package server

import "testing"

// TestTaskDTOCreatedOnlyFlag 覆盖「仅创建」派生：暂停态 + 从未运行(first_run 为空)
// 才是「仅创建」；跑过之后被暂停仍是普通暂停。前端靠这个标记换标签与配色。
func TestTaskDTOCreatedOnlyFlag(t *testing.T) {
	only := &Task{ID: "1", ExpID: 1, Status: "created", Paused: true}
	dto := taskDTO(only, "created")
	if !dto.CreatedOnly {
		t.Fatal("仅创建任务（paused + 未运行）必须带 created_only=true")
	}
	if dto.FirstRunUnix != 0 {
		t.Fatalf("未运行任务 first_run_unix 应为 0，得到 %d", dto.FirstRunUnix)
	}

	ranThenPaused := &Task{ID: "2", ExpID: 2, Status: "paused", Paused: true, FirstRunAt: 1700000000}
	dto2 := taskDTO(ranThenPaused, "paused")
	if dto2.CreatedOnly {
		t.Fatal("跑过之后被暂停的任务不能标成仅创建")
	}
	if dto2.FirstRunUnix != 1700000000 {
		t.Fatalf("时间字段未透出: first=%d", dto2.FirstRunUnix)
	}

	// 终态复活后 first_run_at 可能被清零，但 status 已是 running，暂停时仍是「已暂停」。
	revived := &Task{ID: "4", ExpID: 4, Status: "running", Paused: true, FirstRunAt: 0}
	if dto4 := taskDTO(revived, "running"); dto4.CreatedOnly {
		t.Fatal("终态复活后 first_run_at 为空的暂停任务不能标成仅创建")
	}

	// 终态任务即使 first_run 为空也不该显示「仅创建」（例如被人工直接收尾）。
	terminal := &Task{ID: "3", ExpID: 3, Status: "timeout", Paused: true}
	if dto3 := taskDTO(terminal, "timeout"); dto3.CreatedOnly {
		t.Fatal("终态任务不能标成仅创建")
	}
}
