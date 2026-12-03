package cache

import (
	"net/http"

	xc "github.com/gomooth/xerror/xcode"
)

// 缓存域错误码，号段 104xx（族平台 10 段内）。
var (
	// ErrCacheMiss 缓存未命中。
	ErrCacheMiss = xc.NewWithHTTPStatus(10401, http.StatusNotFound, "缓存未命中")
	// ErrCacheReadFailed 缓存读取失败。
	ErrCacheReadFailed = xc.NewWithHTTPStatus(10402, http.StatusInternalServerError, "缓存读取失败")
	// ErrCacheNotInitialized 缓存未初始化。
	ErrCacheNotInitialized = xc.NewWithHTTPStatus(10403, http.StatusServiceUnavailable, "缓存未初始化")
)

func init() {
	xc.Register(ErrCacheMiss, ErrCacheReadFailed, ErrCacheNotInitialized)
}
