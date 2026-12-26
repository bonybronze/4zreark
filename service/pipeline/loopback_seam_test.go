package pipeline

import "github.com/c1ayooo/4zreark/internal/safehttp"

// 本包测试经 httptest 打 127.0.0.1（爬虫 SPA 探测、WIH 模块等走扫描客户端），
// 置位 safehttp 测试接缝：仅放行环回地址，其余 SSRF 校验照常生效。
func init() { safehttp.AllowLoopbackForTests = true }
