package agent

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

// select_poc 软闸：finger/product/cve_id 全空时不得静默查询（空查询只会返回
// 无从下手的空结果），要引导模型先 fingerprint_match 识别组件——
// 「指纹→知识→POC」先决顺序在工具层的落地。任一非空必须照常放行，
// product 直查是合理路径；mode/limit 不参与判断。
//
// 本包测试不注入引擎（SetReconEngine 只有 server/recon.go 会调）：
// 带参用例落到 reconUnavailable（「尚未同步」）即算放行通过——软闸只管
// 「有没有查询上下文」，模板仓在不在是另一回事。
func TestSelectPocGateRequiresQueryContext(t *testing.T) {
	ts := &ToolSet{}
	cases := []struct {
		name     string
		args     string
		wantGate bool // true=必须报含 fingerprint_match 的引导错误；false=不得被软闸挡下
	}{
		{name: "三参全空报引导错误", args: `{}`, wantGate: true},
		{name: "空白参数等同全空", args: `{"finger":"  ","product":"","cve_id":" "}`, wantGate: true},
		{name: "只有 mode/limit 视为全空", args: `{"mode":"exploit","limit":5}`, wantGate: true},
		{name: "带 finger 放行", args: `{"finger":"tomcat"}`, wantGate: false},
		{name: "带 product 放行", args: `{"product":"nginx"}`, wantGate: false},
		{name: "带 cve_id 放行", args: `{"cve_id":"CVE-2020-1938"}`, wantGate: false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := ts.selectPoc().Call(context.Background(), json.RawMessage(c.args), nil)
			if err != nil {
				t.Fatal(err)
			}
			body := res.Flatten()
			gated := res.IsError && strings.Contains(body, "fingerprint_match")
			if c.wantGate && !gated {
				t.Fatalf("应返回含 fingerprint_match 的引导错误，实际 isErr=%v body=%.300s", res.IsError, body)
			}
			if !c.wantGate {
				if gated {
					t.Fatalf("带查询上下文不应被软闸挡下：%s", body)
				}
				// 引擎未注入时的 reconUnavailable 也算放行通过。
				if !res.IsError {
					t.Fatalf("引擎未注入应报 reconUnavailable 错误，实际正常返回：%.300s", body)
				}
				if !strings.Contains(body, "尚未同步") {
					t.Fatalf("放行后应报 reconUnavailable（文案含「尚未同步」），实际：%.300s", body)
				}
			}
		})
	}
}
