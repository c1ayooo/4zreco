// 漏洞情报概览/列表/详情接口：给前端「情报概览」页提供可视化数据。
package server

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/c1ayooo/4zreco/vulnintel"
)

const vulnOverviewTTL = 60 * time.Second

func (s *Server) loadVulnOverview(r *http.Request) (*vulnintel.Overview, error) {
	m := s.m
	if m == nil || m.vulnintel == nil {
		return nil, fmt.Errorf("漏洞情报库未初始化")
	}
	m.vulnOverviewMu.Lock()
	defer m.vulnOverviewMu.Unlock()
	if m.vulnOverviewData != nil && time.Since(m.vulnOverviewAt) < vulnOverviewTTL {
		return m.vulnOverviewData, nil
	}
	o, err := m.vulnintel.Overview(r.Context())
	if err != nil {
		return nil, err
	}
	m.vulnOverviewData = o
	m.vulnOverviewAt = time.Now()
	return o, nil
}

// vulnintelOverview 返回概览聚合（60s 缓存）。
func (s *Server) vulnintelOverview(w http.ResponseWriter, r *http.Request) {
	if pg := s.pg(w); pg == nil {
		return
	}
	o, err := s.loadVulnOverview(r)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	writeJSON(w, 200, o)
}

// vulnintelVulns 分页检索 CVE：q / severity(逗号) / kev / days / source / page / limit。
func (s *Server) vulnintelVulns(w http.ResponseWriter, r *http.Request) {
	if pg := s.pg(w); pg == nil {
		return
	}
	if s.m == nil || s.m.vulnintel == nil {
		writeErr(w, 503, "漏洞情报库未初始化")
		return
	}
	q := r.URL.Query()
	page, _ := strconv.Atoi(q.Get("page"))
	limit, _ := strconv.Atoi(q.Get("limit"))
	days, _ := strconv.Atoi(q.Get("days"))
	input := vulnintel.PageQuery{
		Q:      strings.TrimSpace(q.Get("q")),
		Kev:    q.Get("kev") == "1" || strings.EqualFold(q.Get("kev"), "true"),
		Days:   days,
		Source: strings.TrimSpace(q.Get("source")),
		Page:   page,
		Limit:  limit,
	}
	for _, part := range strings.Split(q.Get("severity"), ",") {
		if p := strings.TrimSpace(part); p != "" {
			input.Severities = append(input.Severities, p)
		}
	}
	items, total, err := s.m.vulnintel.PageVulns(r.Context(), input)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if input.Page <= 0 {
		input.Page = 1
	}
	if input.Limit <= 0 {
		input.Limit = 20
	}
	writeJSON(w, 200, map[string]any{
		"items": items,
		"total": total,
		"page":  input.Page,
		"limit": input.Limit,
	})
}

// vulnintelVulnDetail 返回单条 CVE 详情（含产品、PoC 聚合）。
func (s *Server) vulnintelVulnDetail(w http.ResponseWriter, r *http.Request) {
	if pg := s.pg(w); pg == nil {
		return
	}
	if s.m == nil || s.m.vulnintel == nil {
		writeErr(w, 503, "漏洞情报库未初始化")
		return
	}
	cve := strings.ToUpper(strings.TrimSpace(r.PathValue("cve_id")))
	if cve == "" {
		writeErr(w, 400, "cve_id 不能为空")
		return
	}
	d, err := s.m.vulnintel.GetVuln(r.Context(), cve)
	if err != nil {
		writeErr(w, 500, err.Error())
		return
	}
	if d == nil {
		writeErr(w, 404, cve+" 不在情报库中")
		return
	}
	pocs, _ := s.m.vulnintel.GetPoCs(r.Context(), cve)
	writeJSON(w, 200, map[string]any{
		"vuln":     d,
		"pocs":     pocs,
		"products": s.m.vulnintel.ProductsForCVE(r.Context(), cve),
	})
}
