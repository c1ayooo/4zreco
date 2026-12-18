package selfupdate

import (
	"context"
	"testing"
)

// issue #161：探测排序时镜像请求挂 mirrorChecker（镜像 host 放行 + 内嵌 GitHub
// 原始地址过白名单），下载如果仍用默认 GitHub-only 校验，健康镜像会在发请求前
// 被误拒（「拒绝非 GitHub 域名: gh-proxy.com」），探测与下载互相矛盾。
// checkerForURL 统一两端口径：官方直通、镜像借道放行（内嵌地址必须过白名单）、
// 无内嵌的非白名单地址维持拒绝（防借道 SSRF 语义不变）。
func TestCheckerForURLMirrorPassThrough(t *testing.T) {
	mirror := "https://gh-proxy.com/https://github.com/c1ayooo/4zreco/releases/download/v0.4.139/4zreco-0.4.139-linux-amd64.zip"

	// 官方白名单地址：直通（ctx 不挂额外校验器也能过）。
	ctx, err := checkerForURL(context.Background(), "https://github.com/c1ayooo/4zreco/releases/download/v0.4.139/4zreco-0.4.139-linux-amd64.zip")
	if err != nil {
		t.Fatalf("official url must pass: %v", err)
	}
	if err := checkURLCtx(ctx, mustURL(t, "https://objects.githubusercontent.com/x")); err != nil {
		t.Fatalf("official object store must pass: %v", err)
	}

	// 镜像借道地址：默认校验必拒（复现 issue #161 的原始报错），挂上
	// mirrorChecker 后放行。
	defCtx := context.Background()
	if err := checkURLCtx(defCtx, mustURL(t, mirror)); err == nil {
		t.Fatalf("mirror host must fail under default check (the reported bug)")
	}
	mCtx, err := checkerForURL(context.Background(), mirror)
	if err != nil {
		t.Fatalf("mirror url should get a mirror checker: %v", err)
	}
	if err := checkURLCtx(mCtx, mustURL(t, mirror)); err != nil {
		t.Fatalf("mirror url must pass with its checker: %v", err)
	}

	// 镜像 host 但未内嵌 GitHub 地址（借道指向任意主机）：维持拒绝。
	evil := "https://gh-proxy.com/https://evil.example/payload.zip"
	if _, err := checkerForURL(context.Background(), evil); err == nil {
		t.Fatalf("borrowed non-github target must stay rejected")
	}

	// 非白名单 host 且非镜像形态：维持拒绝。
	if _, err := checkerForURL(context.Background(), "https://downloads.example/4zreco.zip"); err == nil {
		t.Fatalf("plain non-allowlisted host must stay rejected")
	}
}
