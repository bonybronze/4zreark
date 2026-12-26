package middleware

import (
	"compress/gzip"
	"strings"

	"github.com/gin-gonic/gin"
)

// gzipResponseWriter 延迟到第一次写 body 时才开启压缩，
// 这样 204/304 这类无 body 响应不会被塞进 gzip 头。
// 流式响应（text/event-stream）识别为直通：SSE 逐事件推送，套 gzip 会把
// 数据攒在压缩缓冲里直到响应结束才一次性到达（浏览器下打字机效果全失），
// 识别到该 Content-Type 就直接透传，不压缩。
type gzipResponseWriter struct {
	gin.ResponseWriter
	writer     *gzip.Writer
	started    bool
	passthough bool
}

func (w *gzipResponseWriter) Write(b []byte) (int, error) {
	if !w.started {
		w.started = true
		if strings.Contains(w.Header().Get("Content-Type"), "text/event-stream") {
			w.passthough = true
			return w.ResponseWriter.Write(b)
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		w.Header().Del("Content-Length")
	}
	if w.passthough {
		return w.ResponseWriter.Write(b)
	}
	return w.writer.Write(b)
}

func (w *gzipResponseWriter) WriteString(s string) (int, error) {
	return w.Write([]byte(s))
}

// Flush 把压缩缓冲推到底层连接：SSE 与手动 flush 的流式响应才能逐块到达，
// 而不是攒在 gzip.Writer 里直到 Close。
func (w *gzipResponseWriter) Flush() {
	if w.started && !w.passthough {
		_ = w.writer.Flush()
	}
	w.ResponseWriter.Flush()
}

// Gzip 只压缩 /api/ JSON；静态资源交给前端/反向代理处理。
func Gzip() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !strings.HasPrefix(c.Request.URL.Path, "/api/") ||
			!strings.Contains(c.GetHeader("Accept-Encoding"), "gzip") {
			c.Next()
			return
		}
		gz := gzip.NewWriter(c.Writer)
		gw := &gzipResponseWriter{ResponseWriter: c.Writer, writer: gz}
		c.Writer = gw
		c.Next()
		if gw.started && !gw.passthough {
			_ = gz.Close()
		}
	}
}
