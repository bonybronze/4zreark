package service

import (
	"context"
	"net"
	"testing"
	"time"
)

// 安全审计 M17 验证：probeHTTPAndCert 已无自递归（改为每 scheme 至多一次的
// 显式循环）。对「443 与 80 都无服务」的目标，函数必须在有限时间、有限资源
// 下返回——此前递归版本会无限重入。跑多轮同时验证无 panic 与栈累积。
//
// 环境注意：同包测试的 init() 会设 ZRE_SAFEHTTP_ALLOW_PRIVATE=1（httptest 需要），
// 此时 safehttp 不再拦回环——若宿主机 80 端口恰好有服务在监听，「无服务目标应
// 返回错误」这一前提不成立，本用例跳过而不是误报；有界耗时断言在任何环境下都有效。
func TestProbeHTTPAndCertBoundedRetries(t *testing.T) {
	if conn, err := net.DialTimeout("tcp", "127.0.0.1:80", 300*time.Millisecond); err == nil {
		_ = conn.Close()
		t.Skip("宿主机 127.0.0.1:80 有服务在监听，无法构造无服务目标")
	}
	deadline := time.Now().Add(30 * time.Second)
	for i := 0; i < 20; i++ {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		start := time.Now()
		_, _, _, err := probeHTTPAndCert(ctx, "127.0.0.1")
		elapsed := time.Since(start)
		cancel()
		if err == nil {
			t.Fatalf("无服务目标应返回错误")
		}
		// 每轮至多 https(1s TLS 失败) + http(6s dial) 两段，不应超 10s
		if elapsed > 10*time.Second {
			t.Fatalf("第 %d 轮耗时 %v——疑似回退失控", i, elapsed)
		}
		if time.Now().After(deadline) {
			t.Fatalf("20 轮未在 30s 内完成——疑似资源泄漏")
		}
	}
}
