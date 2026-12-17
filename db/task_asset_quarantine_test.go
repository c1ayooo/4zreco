package db

import "testing"

func TestCandidatesInApprovedScope(t *testing.T) {
	d := openTestDB(t)
	task, err := d.CreateTask("scope-s1b-candidates", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	as := d.Assets()
	if _, err := as.RegisterTaskAssetScopes(task.ID, []ScopeInput{
		{Kind: "domain", Value: "s1b-approved.example"},
		{Kind: "cidr", Value: "10.90.0.0/24"},
	}); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name     string
		domains  []string
		ips      []string
		urls     []string
		allowed  bool
		hasScope bool
	}{
		{"same root subdomain", []string{"api.s1b-approved.example"}, nil, nil, true, true},
		{"url host", nil, nil, []string{"https://s1b-approved.example:8443/x"}, true, true},
		{"other domain", []string{"other.example"}, nil, nil, false, true},
		{"ip in cidr", nil, []string{"10.90.0.5"}, nil, true, true},
		{"ip outside", nil, []string{"198.51.100.9"}, nil, false, true},
	}
	for _, c := range cases {
		allowed, has, _, err := as.CandidatesInApprovedScope(task.ID, c.domains, c.ips, c.urls, 0)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		if allowed != c.allowed || has != c.hasScope {
			t.Fatalf("%s: allowed=%v has=%v want %v/%v", c.name, allowed, has, c.allowed, c.hasScope)
		}
	}

	// 没有范围行的老任务：兼容放行且 hasScope=false。
	legacy, err := d.CreateTask("scope-s1b-legacy", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(legacy.ID) })
	allowed, has, _, err := as.CandidatesInApprovedScope(legacy.ID, []string{"anything.example"}, nil, nil, 0)
	if err != nil || !allowed || has {
		t.Fatalf("legacy no-scope: allowed=%v has=%v err=%v", allowed, has, err)
	}
}

func TestAssetQuarantineRoundTrip(t *testing.T) {
	d := openTestDB(t)
	task, err := d.CreateTask("scope-s1b-quarantine", "goal", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = d.DeleteTask(task.ID) })
	as := d.Assets()
	assetID, err := as.UpsertRootDomain(UpsertRootDomainReq{Domain: "quarantine-s1b.example", TaskID: 0})
	if err != nil {
		t.Fatal(err)
	}
	if err := as.AddAssetQuarantine(task.ID, assetID, "insert_assets", "outside scope"); err != nil {
		t.Fatal(err)
	}
	rows, err := as.ListAssetQuarantine(task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].AssetID != assetID || rows[0].Reason == "" {
		t.Fatalf("quarantine rows: %+v", rows)
	}
	ok, err := as.DeleteAssetQuarantine(task.ID, rows[0].ID)
	if err != nil || !ok {
		t.Fatalf("delete quarantine: ok=%v err=%v", ok, err)
	}
}
