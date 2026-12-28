package agent

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/c1ayooo/4zreco/db"
	"github.com/c1ayooo/4zreco/evidence"
)

// 弱键合并候选必须回给模型（对照实验实测：同任务内 LFI×2/CSRF×2/RCE×2 重复上报
// ——换了标题措辞就绕过强指纹，而弱键候选此前只给页面人工复核，模型不知道自己
// 报重了）。这里验证：同端点+同参数、不同 name（绕开强指纹）的第二条上报，回执
// 里必须带「可能重复提醒」+ 候选 id。
func TestReportFindingWeakKeyMergeCandidatesInReceipt(t *testing.T) {
	d := testDB(t)
	defer d.Close()
	task, err := d.CreateTask("weak key merge", "fixture", nil, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer d.DeleteTask(task.ID)
	ts := NewToolSet(nil, "")
	ts.ts, ts.taskID = d.Exploration(task.ExplorationID), task.ID
	ts.SetFindingRecorder(evidence.New(d, nil, t.TempDir()))
	ts.notifyFinding = func(int64, string) {}

	call := func(body string) db.RecordedFinding {
		t.Helper()
		res, err := ts.addFinding().Call(t.Context(), json.RawMessage(body), nil)
		if err != nil {
			t.Fatalf("report_finding: %v", err)
		}
		flat := res.Flatten()
		parts := strings.SplitN(flat, "\n", 2)
		if len(parts) != 2 {
			t.Fatalf("unexpected receipt: %s", flat)
		}
		var out db.RecordedFinding
		if err := json.Unmarshal([]byte(parts[1]), &out); err != nil {
			t.Fatalf("receipt json: %v", err)
		}
		return out
	}

	first := call(`{"vulnclass":"任意文件读取","name":"任意文件读取","severity":"high","summary":"fi 模块 page 参数本地文件包含","evidence":"$ curl -s 'http://192.0.2.1/vulnerabilities/fi/?page=../../../../../etc/passwd' → HTTP 200 OK；GET /vulnerabilities/fi/?page=../../../../../etc/passwd HTTP/1.1 → 响应 200，正文回显 root:x:0:0:root:/root:/bin/bash daemon:x:1:1:daemon:/usr/sbin:/usr/sbin/nologin，路径穿越读取成功，命令输出完整可复现","endpoint":"http://192.0.2.1/vulnerabilities/fi/","parameter":"page"}`)
	if first.FindingID <= 0 {
		t.Fatalf("first report failed: %+v", first)
	}
	if len(first.MergeCandidates) != 0 {
		t.Fatalf("first report should have no candidates: %+v", first.MergeCandidates)
	}

	second := call(`{"vulnclass":"本地文件包含","name":"LFI 本地文件包含","severity":"high","summary":"文件包含模块 fi 的 page 参数可穿越读任意文件","evidence":"$ curl -s 'http://192.0.2.1/vulnerabilities/fi/?page=....//....//....//etc/passwd' → HTTP 200 OK；GET /vulnerabilities/fi/?page=....//....//....//etc/passwd → 响应 200，正文含 daemon:x:1:1:daemon:/usr/sbin 与 root:x:0:0 两行 passwd 原文，换 payload 同样穿越成功，回显完整","endpoint":"http://192.0.2.1/vulnerabilities/fi/","parameter":"page"}`)
	if second.FindingID <= 0 || second.Duplicate {
		t.Fatalf("second report should be a new row (different name): %+v", second)
	}
	if len(second.MergeCandidates) == 0 {
		t.Fatalf("weak-key candidates missing on second report: %+v", second)
	}
}
