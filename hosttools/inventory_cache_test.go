package hosttools

import (
	"testing"
	"time"
)

// TestInventoryCache 锁住 Inventory 缓存的三个契约：
//  1. 返回的是缓存副本——调用方修改返回切片不污染缓存；
//  2. TTL 内命中缓存——篡改缓存本体对外可见（证明没有重新探测）；
//  3. TTL 过期重新探测——真实结果覆盖缓存；InvalidateInventory 清空缓存。
//
// 过期分支会真实重探一遍 catalog（本机 ≈2s），只付这一次。
func TestInventoryCache(t *testing.T) {
	InvalidateInventory()
	first := Inventory()
	if len(first) != len(catalog) {
		t.Fatalf("探测结果 %d 项，catalog %d 项", len(first), len(catalog))
	}

	// 契约 1：副本隔离
	first[0].Available = !first[0].Available
	hit := Inventory()
	if hit[0].Available == first[0].Available {
		t.Fatal("Inventory 返回的应是缓存副本：修改返回切片不得影响下一次结果")
	}

	// 契约 2：TTL 内命中缓存本体
	inventoryCache[1].Available = !inventoryCache[1].Available
	tampered := inventoryCache[1].Available
	hit2 := Inventory()
	if hit2[1].Available != tampered {
		t.Fatal("TTL 内应命中缓存而不是重新探测：篡改缓存对外不可见")
	}

	// 契约 3a：TTL 过期 → 重新探测，篡改被真实结果覆盖
	inventoryCacheAt = time.Now().Add(-inventoryCacheTTL - time.Second)
	re := Inventory()
	if re[1].Available == tampered {
		t.Fatal("TTL 过期后应重新探测：真实结果应覆盖篡改值")
	}
	if len(re) != len(catalog) {
		t.Fatalf("重探结果 %d 项，catalog %d 项", len(re), len(catalog))
	}

	// 契约 3b：InvalidateInventory 清空缓存
	InvalidateInventory()
	if inventoryCache != nil || !inventoryCacheAt.IsZero() {
		t.Fatal("InvalidateInventory 后缓存应为空")
	}
}
