package vulnintel

// 概览聚合（/api/vulnintel/overview 的数据面）：一次返回前端图表所需的全部
// 聚合（severity 分布、30 天趋势、Top 产品/CWE、EPSS 分桶、来源构成、
// CVSS×EPSS 散点样本、最近 KEV）。查询都在 vuln_cves / vuln_cpe_products /
// vuln_pocs 上，server 层做 60s 内存缓存，避免每次刷新都全表聚合。

import (
	"context"
	"fmt"
	"strings"
)

type SeverityCount struct {
	Severity string `json:"severity"`
	Count    int64  `json:"count"`
}

type TrendPoint struct {
	Date     string `json:"date"`
	Severity string `json:"severity"`
	Count    int64  `json:"count"`
}

type ProductCount struct {
	Vendor  string `json:"vendor"`
	Product string `json:"product"`
	Count   int64  `json:"count"`
}

type CWECount struct {
	CWE   string `json:"cwe"`
	Count int64  `json:"count"`
}

type BucketCount struct {
	Bucket string `json:"bucket"`
	Count  int64  `json:"count"`
}

type SourceCount struct {
	Source string `json:"source"`
	Count  int64  `json:"count"`
}

type ScatterPoint struct {
	CVEID string   `json:"cve_id"`
	CVSS  *float64 `json:"cvss,omitempty"`
	EPSS  *float64 `json:"epss,omitempty"`
	KEV   bool     `json:"kev"`
}

// Overview 是一次概览聚合的完整结果。
type Overview struct {
	Total       int64           `json:"total"`
	Kev         int64           `json:"kev"`
	Recent7     int64           `json:"recent7"`
	Recent30    int64           `json:"recent30"`
	Critical    int64           `json:"critical"`
	Ghsa        int64           `json:"ghsa"`
	Pocs        int64           `json:"pocs"`
	CvesWithPoc int64           `json:"cves_with_poc"`
	WithRange   int64           `json:"with_range"`
	Severity    []SeverityCount `json:"severity"`
	Trend       []TrendPoint    `json:"trend"`
	TopProducts []ProductCount  `json:"top_products"`
	TopCWE      []CWECount      `json:"top_cwe"`
	EPSSBuckets []BucketCount   `json:"epss_buckets"`
	Sources     []SourceCount   `json:"sources"`
	Scatter     []ScatterPoint  `json:"scatter"`
	RecentKev   []VulnHit       `json:"recent_kev"`
}

// Overview 跑全部聚合查询。totals 失败整体报错；其余单项失败只丢该块数据。
func (s *Store) Overview(ctx context.Context) (*Overview, error) {
	o := &Overview{}
	err := s.db.QueryRowContext(ctx, `SELECT
		count(*),
		count(*) FILTER (WHERE kev),
		count(*) FILTER (WHERE published_at > now() - interval '7 days'),
		count(*) FILTER (WHERE published_at > now() - interval '30 days'),
		count(*) FILTER (WHERE severity = 'CRITICAL'),
		count(*) FILTER (WHERE source = 'ghsa')
		FROM vuln_cves`).Scan(&o.Total, &o.Kev, &o.Recent7, &o.Recent30, &o.Critical, &o.Ghsa)
	if err != nil {
		return nil, fmt.Errorf("overview totals: %w", err)
	}
	_ = s.db.QueryRowContext(ctx, `SELECT count(*), count(DISTINCT cve_id) FROM vuln_pocs`).Scan(&o.Pocs, &o.CvesWithPoc)
	_ = s.db.QueryRowContext(ctx, `SELECT count(DISTINCT cve_id) FROM vuln_cpe_products
		WHERE version_start_incl IS NOT NULL OR version_start_excl IS NOT NULL
		   OR version_end_incl IS NOT NULL OR version_end_excl IS NOT NULL`).Scan(&o.WithRange)
	_ = s.fillSeverity(ctx, o)
	_ = s.fillTrend(ctx, o)
	_ = s.fillTopProducts(ctx, o)
	_ = s.fillTopCWE(ctx, o)
	_ = s.fillEPSSBuckets(ctx, o)
	_ = s.fillSources(ctx, o)
	_ = s.fillScatter(ctx, o)
	o.RecentKev, _ = s.recentKev(ctx, 10)
	return o, nil
}

func (s *Store) fillSeverity(ctx context.Context, o *Overview) error {
	rows, err := s.db.QueryContext(ctx, `SELECT severity, count(*) FROM vuln_cves GROUP BY severity ORDER BY count(*) DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c SeverityCount
		if err := rows.Scan(&c.Severity, &c.Count); err == nil {
			o.Severity = append(o.Severity, c)
		}
	}
	return rows.Err()
}

func (s *Store) fillTrend(ctx context.Context, o *Overview) error {
	rows, err := s.db.QueryContext(ctx, `SELECT to_char(date_trunc('day', published_at AT TIME ZONE 'UTC'),'YYYY-MM-DD') d,
		severity, count(*) FROM vuln_cves
		WHERE published_at > now() - interval '30 days'
		GROUP BY 1,2 ORDER BY 1`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var p TrendPoint
		if err := rows.Scan(&p.Date, &p.Severity, &p.Count); err == nil {
			o.Trend = append(o.Trend, p)
		}
	}
	return rows.Err()
}

func (s *Store) fillTopProducts(ctx context.Context, o *Overview) error {
	rows, err := s.db.QueryContext(ctx, `SELECT COALESCE(vendor,''), product, count(DISTINCT cve_id) c
		FROM vuln_cpe_products
		WHERE product <> '' AND product <> '*'
		GROUP BY 1,2 ORDER BY c DESC LIMIT 15`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var p ProductCount
		if err := rows.Scan(&p.Vendor, &p.Product, &p.Count); err == nil {
			o.TopProducts = append(o.TopProducts, p)
		}
	}
	return rows.Err()
}

func (s *Store) fillTopCWE(ctx context.Context, o *Overview) error {
	rows, err := s.db.QueryContext(ctx, `SELECT cwe, count(*) c FROM (
		SELECT unnest(cwes) cwe FROM vuln_cves WHERE cardinality(cwes) > 0
	) t WHERE cwe <> '' GROUP BY 1 ORDER BY c DESC LIMIT 10`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c CWECount
		if err := rows.Scan(&c.CWE, &c.Count); err == nil {
			o.TopCWE = append(o.TopCWE, c)
		}
	}
	return rows.Err()
}

func (s *Store) fillEPSSBuckets(ctx context.Context, o *Overview) error {
	rows, err := s.db.QueryContext(ctx, `SELECT CASE
		WHEN epss IS NULL THEN 'none'
		WHEN epss < 0.1 THEN '0-0.1'
		WHEN epss < 0.5 THEN '0.1-0.5'
		WHEN epss < 0.9 THEN '0.5-0.9'
		ELSE '0.9-1'
		END b, count(*) FROM vuln_cves GROUP BY 1`)
	if err != nil {
		return err
	}
	defer rows.Close()
	m := map[string]int64{}
	for rows.Next() {
		var b string
		var c int64
		if err := rows.Scan(&b, &c); err == nil {
			m[b] = c
		}
	}
	order := []string{"none", "0-0.1", "0.1-0.5", "0.5-0.9", "0.9-1"}
	for _, k := range order {
		o.EPSSBuckets = append(o.EPSSBuckets, BucketCount{Bucket: k, Count: m[k]})
	}
	return rows.Err()
}

func (s *Store) fillSources(ctx context.Context, o *Overview) error {
	rows, err := s.db.QueryContext(ctx, `SELECT source, count(*) FROM vuln_cves GROUP BY source ORDER BY count(*) DESC`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var c SourceCount
		if err := rows.Scan(&c.Source, &c.Count); err == nil {
			o.Sources = append(o.Sources, c)
		}
	}
	return rows.Err()
}

func (s *Store) fillScatter(ctx context.Context, o *Overview) error {
	rows, err := s.db.QueryContext(ctx, `SELECT cve_id, cvss_score, epss, kev FROM vuln_cves
		WHERE cvss_score IS NOT NULL AND epss IS NOT NULL
		ORDER BY published_at DESC NULLS LAST LIMIT 500`)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var p ScatterPoint
		if err := rows.Scan(&p.CVEID, &p.CVSS, &p.EPSS, &p.KEV); err == nil {
			o.Scatter = append(o.Scatter, p)
		}
	}
	return rows.Err()
}

// recentKev 取最近进入 KEV 的 N 条（按 kev_date_added 倒序）。
func (s *Store) recentKev(ctx context.Context, limit int) ([]VulnHit, error) {
	if limit <= 0 {
		limit = 10
	}
	rows, err := s.db.QueryContext(ctx, `SELECT cve_id, severity, cvss_score, kev, epss, epss_percentile,
		COALESCE(to_char(published_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"'),''),
		COALESCE(title,''), source,
		COALESCE(to_char(kev_date_added AT TIME ZONE 'UTC','YYYY-MM-DD'),'')
		FROM vuln_cves WHERE kev ORDER BY COALESCE(kev_date_added, published_at) DESC NULLS LAST LIMIT $1`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []VulnHit{}
	for rows.Next() {
		var h VulnHit
		var kevDate string
		if err := rows.Scan(&h.CVEID, &h.Severity, &h.Score, &h.KEV, &h.EPSS, &h.EPSSPercentile,
			&h.Published, &h.Title, &h.Source, &kevDate); err != nil {
			continue
		}
		if kevDate != "" {
			h.KEVDate = kevDate
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// ProductsForCVE 返回某条 CVE 的 (vendor/product) 清单（详情页用）。
func (s *Store) ProductsForCVE(ctx context.Context, cveID string) []string {
	rows, err := s.db.QueryContext(ctx, `SELECT DISTINCT vendor, product FROM vuln_cpe_products
		WHERE cve_id=$1 ORDER BY vendor, product LIMIT 50`, strings.ToUpper(strings.TrimSpace(cveID)))
	if err != nil {
		return nil
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var v, p string
		if err := rows.Scan(&v, &p); err == nil {
			if v != "" {
				out = append(out, v+"/"+p)
			} else {
				out = append(out, p)
			}
		}
	}
	return out
}

// PageQuery 是 /api/vulnintel/vulns 列表接口的筛选条件。
type PageQuery struct {
	Q          string
	Severities []string
	Kev        bool
	Days       int
	Source     string
	Page       int
	Limit      int
}

// PageVulns 分页检索 CVE（KEV 优先、发布时间倒序）。返回当页与总条数。
func (s *Store) PageVulns(ctx context.Context, q PageQuery) ([]VulnHit, int64, error) {
	if q.Limit <= 0 {
		q.Limit = 20
	}
	if q.Limit > 100 {
		q.Limit = 100
	}
	if q.Page <= 0 {
		q.Page = 1
	}
	var where []string
	var args []any
	add := func(cond string, val any) {
		args = append(args, val)
		where = append(where, strings.ReplaceAll(cond, "?", fmt.Sprintf("$%d", len(args))))
	}
	if qs := strings.TrimSpace(q.Q); qs != "" {
		args = append(args, "%"+strings.ToLower(qs)+"%")
		n := fmt.Sprintf("$%d", len(args))
		where = append(where, fmt.Sprintf("(lower(cve_id) LIKE %s OR lower(title) LIKE %s)", n, n))
	}
	if len(q.Severities) > 0 {
		placeholders := make([]string, 0, len(q.Severities))
		for _, s2 := range q.Severities {
			args = append(args, strings.ToUpper(strings.TrimSpace(s2)))
			placeholders = append(placeholders, fmt.Sprintf("$%d", len(args)))
		}
		where = append(where, fmt.Sprintf("severity IN (%s)", strings.Join(placeholders, ",")))
	}
	if q.Kev {
		where = append(where, "kev = true")
	}
	if q.Days > 0 {
		args = append(args, q.Days)
		where = append(where, fmt.Sprintf("published_at > now() - ($%d || ' days')::interval", len(args)))
	}
	if src := strings.TrimSpace(q.Source); src != "" {
		add("source = ?", src)
	}
	cond := ""
	if len(where) > 0 {
		cond = " WHERE " + strings.Join(where, " AND ")
	}
	var total int64
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM vuln_cves`+cond, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count vulns: %w", err)
	}
	limitArgs := append([]any{}, args...)
	limitArgs = append(limitArgs, q.Limit, (q.Page-1)*q.Limit)
	limitN := len(limitArgs) - 1
	offsetN := len(limitArgs)
	rows, err := s.db.QueryContext(ctx, `SELECT cve_id, severity, cvss_score, kev, epss, epss_percentile,
		COALESCE(to_char(published_at AT TIME ZONE 'UTC','YYYY-MM-DD"T"HH24:MI:SS"Z"'),''),
		COALESCE(left(title, 200),''), source
		FROM vuln_cves`+cond+fmt.Sprintf(` ORDER BY kev DESC, published_at DESC NULLS LAST, cve_id LIMIT $%d OFFSET $%d`, limitN, offsetN), limitArgs...)
	if err != nil {
		return nil, 0, fmt.Errorf("page vulns: %w", err)
	}
	defer rows.Close()
	out := []VulnHit{}
	for rows.Next() {
		var h VulnHit
		if err := rows.Scan(&h.CVEID, &h.Severity, &h.Score, &h.KEV, &h.EPSS, &h.EPSSPercentile,
			&h.Published, &h.Title, &h.Source); err != nil {
			return nil, 0, err
		}
		out = append(out, h)
	}
	return out, total, rows.Err()
}
