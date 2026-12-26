package test

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/c1ayooo/4zreark/repo"
)

// 通知域的跨用户隔离（AGENTS 硬规则 7：推送渠道与站内通知是用户私有数据，
// 每个仓储方法配一条跨用户隔离测试）。此前 notify_configs / notifications
// 两个域完全没有隔离用例；全仓唯一的隔离用例在 intel_repo_scope_test.go。
//
// 打真实 PG，缺 ZRE_PG_PASSWORD 时整体跳过（与 intel_test.go 同约定）。

func notifyScopeRepo(t *testing.T) *repo.Repo {
	t.Helper()
	if os.Getenv("ZRE_PG_PASSWORD") == "" {
		t.Skip("跳过：未设置 ZRE_PG_PASSWORD")
	}
	return openTestRepo(t)
}

// TestNotifyConfigUserScope 个人渠道与系统级渠道互不可见、互不覆盖：
// B 的删除/视角必须动不了也看不到 A 的同名渠道；系统级（user_id 空）对所有人可见。
func TestNotifyConfigUserScope(t *testing.T) {
	r := notifyScopeRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	suffix := time.Now().Format("150405.000000")
	nameA := "scope-a-" + suffix
	nameSys := "scope-sys-" + suffix

	cfg := func(userID, name string) *repo.NotifyConfigRecord {
		return &repo.NotifyConfigRecord{
			Name: name, Type: "webhook", UserID: userID,
			Config: []byte(`{"type":"webhook","name":"` + name + `","webhook_url":"https://example.com/hook"}`),
		}
	}
	for _, rec := range []*repo.NotifyConfigRecord{
		cfg(scopeUserA, nameA), cfg("", nameSys), cfg(scopeUserB, nameA),
	} {
		rec := rec
		if err := r.Notify().UpsertConfig(ctx, rec); err != nil {
			t.Fatalf("准备渠道 %s@%s 失败: %v", rec.Name, rec.UserID, err)
		}
		t.Cleanup(func() {
			delCtx, delCancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer delCancel()
			_ = r.Notify().DeleteConfig(delCtx, rec.Name, rec.Type, rec.UserID)
		})
	}

	// 用户视角：B 只能看到 B 的个人渠道 + 系统级，看不到 A 的同名渠道。
	bRecs, err := r.Notify().ListConfigsForUser(ctx, scopeUserB)
	if err != nil {
		t.Fatalf("B 读渠道失败: %v", err)
	}
	seen := map[string]bool{}
	for _, rec := range bRecs {
		// user_id 列是 char(24)，读回带尾随填充空格：比较前剥掉。
		seen[strings.TrimRight(rec.UserID, " ")+"/"+rec.Name] = true
	}
	if seen[scopeUserA+"/"+nameA] {
		t.Fatalf("B 不应看到 A 的个人渠道 %s", nameA)
	}
	if !seen[scopeUserB+"/"+nameA] {
		t.Fatalf("B 应看到自己的同名渠道 %s", nameA)
	}
	if !seen["/"+nameSys] {
		t.Fatalf("B 应看到系统级渠道 %s", nameSys)
	}

	// B 删除自己的同名渠道不影响 A 的。
	if err := r.Notify().DeleteConfig(ctx, nameA, "webhook", scopeUserB); err != nil {
		t.Fatalf("B 删自己的渠道应成功: %v", err)
	}
	aRecs, err := r.Notify().ListConfigsForUser(ctx, scopeUserA)
	if err != nil {
		t.Fatalf("A 读渠道失败: %v", err)
	}
	still := false
	for _, rec := range aRecs {
		if strings.TrimRight(rec.UserID, " ") == scopeUserA && rec.Name == nameA {
			still = true
		}
	}
	if !still {
		t.Fatalf("B 的删除不应影响 A 的同名渠道")
	}
}

// TestNotificationsUserScope 站内通知全局广播、已读态按用户隔离：
// A 标全部已读不影响 B 的未读数。
func TestNotificationsUserScope(t *testing.T) {
	r := notifyScopeRepo(t)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	title := "scope-notify-" + time.Now().Format("150405.000000")
	id, err := r.Notify().AddNotification(ctx, "info", title, "隔离用例", "test", nil)
	if err != nil {
		t.Fatalf("准备全局通知失败: %v", err)
	}
	t.Cleanup(func() {
		delCtx, delCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer delCancel()
		_, _ = r.Pool().Exec(delCtx, `DELETE FROM notifications WHERE title = $1`, title)
	})
	_ = id

	// A 标已读：A 的这条归零，B 仍应有未读（已读态按 user_id 落库）。
	if _, err := r.Notify().MarkAllRead(ctx, scopeUserA); err != nil {
		t.Fatalf("A 标全部已读失败: %v", err)
	}
	aUnread, err := r.Notify().UnreadCount(ctx, scopeUserA)
	if err != nil {
		t.Fatalf("A 读未读失败: %v", err)
	}
	bUnread, err := r.Notify().UnreadCount(ctx, scopeUserB)
	if err != nil {
		t.Fatalf("B 读未读失败: %v", err)
	}
	if aUnread != 0 {
		t.Fatalf("A 标已读后未读应为 0，实际 %d", aUnread)
	}
	if bUnread == 0 {
		t.Fatalf("B 的未读不应被 A 的已读操作清掉（通知全局广播、已读按用户隔离）")
	}
}
