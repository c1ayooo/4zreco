// nuclei 模板树与指纹/POC/知识同仓：4zrecon-template 的 nuclei/ 子目录
// （官方 nuclei-templates 的 fork 镜像）随 recon 同步一起换入。不再单独配置
// nuclei 模板地址；旧部署的 <data>/nuclei-templates（git clone 产物）在模板仓
// 尚无 nuclei/ 时作为回退保留。
package server

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"

	"github.com/c1ayooo/4zreco/agent"
	"github.com/c1ayooo/4zreco/vulnintel"
)

// updateNucleiDir 在每次模板树加载后解析 nuclei 模板目录：
//   - 模板仓 tree/nuclei 有 yaml → 用它（随模板仓同步）
//   - 否则回退旧 git 目录（兼容升级前的部署）
//
// 由 reconManager.reload 调用（同步成功/回退后都会触发）。
func (rm *reconManager) updateNucleiDir() {
	if rm.src == nil {
		return
	}
	tree := rm.src.TreeDir()
	dir := filepath.Join(tree, "nuclei")
	if n := vulnintel.CountTemplates(dir); n > 0 {
		if rm.m.nucleiDir != dir {
			rm.m.nucleiDir = dir
			agent.SetNucleiTemplatesDir(dir)
			log.Printf("[nuclei-tpl] 模板树已加载（模板仓 nuclei/）: %d 个 yaml", n)
		}
		return
	}
	// 模板仓还没有 nuclei/ 或尚未同步 → 回退旧 git 目录（若有）
	if rm.m.nucleiDir == "" || strings.HasPrefix(rm.m.nucleiDir, tree) {
		legacy := vulnintel.TemplatesDir(rm.m.dir)
		if n := vulnintel.CountTemplates(legacy); n > 0 {
			rm.m.nucleiDir = legacy
			agent.SetNucleiTemplatesDir(legacy)
			log.Printf("[nuclei-tpl] 模板仓尚无 nuclei/，回退旧模板目录: %d 个 yaml", n)
		}
	}
}

// nucleiTemplatesDTO 是 nuclei 模板树的状态视图。
type nucleiTemplatesDTO struct {
	Dir                string `json:"dir"`
	Exists             bool   `json:"exists"`
	Templates          int    `json:"templates"`
	SyncedFromTemplate bool   `json:"synced_from_template"`
	Hint               string `json:"hint"`
}

// nucleiTemplatesStatus 汇总 nuclei 模板树现状（随模板仓同步）。
func (s *Server) nucleiTemplatesStatus() nucleiTemplatesDTO {
	out := nucleiTemplatesDTO{Dir: s.m.nucleiDir}
	if out.Dir != "" {
		if info, err := os.Stat(out.Dir); err == nil && info.IsDir() {
			out.Exists = true
			out.Templates = vulnintel.CountTemplates(out.Dir)
		}
	}
	tree := ""
	if s.m.recon != nil && s.m.recon.src != nil {
		tree = s.m.recon.src.TreeDir()
	}
	out.SyncedFromTemplate = tree != "" && out.Dir != "" && strings.HasPrefix(out.Dir, tree)
	switch {
	case out.Templates > 0 && out.SyncedFromTemplate:
		out.Hint = fmt.Sprintf("已就绪：%d 个模板（随模板仓 nuclei/ 同步）", out.Templates)
	case out.Templates > 0:
		out.Hint = fmt.Sprintf("已就绪：%d 个模板（旧模板目录；模板仓补 nuclei/ 后自动切换）", out.Templates)
	default:
		out.Hint = "模板仓还没有 nuclei/ 目录：把官方 nuclei-templates fork 到 4zrecon-template/nuclei/ 并触发同步即可"
	}
	return out
}
