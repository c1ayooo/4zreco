package db

import "testing"

// TestAssetsProjectFilter pins project-scoped asset queries: assets are linked to
// tasks via assets.task_ids, tasks carry project_id, so a project's assets are the
// ones linked to at least one task of the project.
func TestAssetsProjectFilter(t *testing.T) {
	d := openTestDB(t)
	as := d.Assets()

	p, err := d.Projects().CreateProject("资产筛选项目", "")
	if err != nil {
		t.Fatal(err)
	}
	pid := p.ID
	defer cleanupProject(d, pid, 0, 0)

	inTask, err := d.CreateTaskWithOptions("项目内任务", "目标", TaskCreateOptions{ProjectID: &pid})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanupProject(d, 0, inTask.ID, 0)
	outTask, err := d.CreateTaskWithOptions("项目外任务", "目标", TaskCreateOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer cleanupProject(d, 0, outTask.ID, 0)

	inID, err := as.UpsertRootDomain(UpsertRootDomainReq{Domain: "proj-asset.example.com", TaskID: inTask.ID})
	if err != nil {
		t.Fatal(err)
	}
	outID, err := as.UpsertRootDomain(UpsertRootDomainReq{Domain: "bare-asset.example.com", TaskID: outTask.ID})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_, _ = d.Exec(`DELETE FROM assets WHERE id=ANY($1::bigint[])`, []int64{inID, outID})
	}()

	// 列表与计数只含项目内任务的资产。
	list, err := as.QueryByProject(pid, "root_domain", 50, 0)
	if err != nil {
		t.Fatal(err)
	}
	foundIn, foundOut := false, false
	for _, a := range list {
		if a.ID == inID {
			foundIn = true
		}
		if a.ID == outID {
			foundOut = true
		}
	}
	if !foundIn || foundOut {
		t.Fatalf("QueryByProject: foundIn=%v foundOut=%v (want in=true out=false)", foundIn, foundOut)
	}
	if n, err := as.CountByProject(pid, "root_domain"); err != nil || n != 1 {
		t.Fatalf("CountByProject: n=%d err=%v, want 1", n, err)
	}
	if counts, err := as.CountsByTypeForProject(pid); err != nil || counts["root_domain"] != 1 {
		t.Fatalf("CountsByTypeForProject: %v err=%v, want root_domain=1", counts, err)
	}

	// DSL 搜索同样受项目过滤（命中项目外资产的查询不应返回）。
	if n, err := as.CountDSL("root_domain=proj-asset.example.com", "root_domain", 0, pid); err != nil || n != 1 {
		t.Fatalf("CountDSL project filter: n=%d err=%v, want 1", n, err)
	}
	if n, err := as.CountDSL("root_domain=bare-asset.example.com", "root_domain", 0, pid); err != nil || n != 0 {
		t.Fatalf("CountDSL project filter leak: n=%d err=%v, want 0", n, err)
	}
	if rows, err := as.QueryDSL("root_domain=proj-asset.example.com", "root_domain", 0, pid, 50, 0); err != nil || len(rows) != 1 || rows[0].ID != inID {
		t.Fatalf("QueryDSL project filter: rows=%v err=%v, want 1 row id=%d", rows, err, inID)
	}

	// 不挂项目的任务资产不因「项目过滤」丢失：全量视图仍能查到。
	if n, err := as.CountByType("root_domain"); err != nil || n < 2 {
		t.Fatalf("CountByType: n=%d err=%v, want >=2", n, err)
	}
}
