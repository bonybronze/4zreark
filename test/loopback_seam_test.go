package test

import "github.com/c1ayooo/4zreark/internal/safehttp"

// 集成测试里直接驱动扫描器（指纹扫描等）打 httptest 的 127.0.0.1：
// 置位 safehttp 测试接缝，仅放行环回地址，其余 SSRF 校验照常生效。
func init() { safehttp.AllowLoopbackForTests = true }
