package cache

import (
	"net/http"
	"testing"

	xc "github.com/gomooth/xerror/xcode"
)

// TestCacheEcodeCodes 锁定缓存域错误码三元组（码值/HTTP 状态/文案）
func TestCacheEcodeCodes(t *testing.T) {
	cases := []struct {
		name       string
		code       xc.XCode
		wantCode   int
		wantStatus int
		wantMsg    string
	}{
		{"ErrCacheMiss", ErrCacheMiss, 10401, http.StatusNotFound, "缓存未命中"},
		{"ErrCacheReadFailed", ErrCacheReadFailed, 10402, http.StatusInternalServerError, "缓存读取失败"},
		{"ErrCacheNotInitialized", ErrCacheNotInitialized, 10403, http.StatusServiceUnavailable, "缓存未初始化"},
	}
	for _, c := range cases {
		if got := c.code.Code(); got != c.wantCode {
			t.Errorf("%s.Code() = %d, want %d", c.name, got, c.wantCode)
		}
		if got := c.code.HttpStatus(); got != c.wantStatus {
			t.Errorf("%s.HttpStatus() = %d, want %d", c.name, got, c.wantStatus)
		}
		if got := c.code.String(); got != c.wantMsg {
			t.Errorf("%s.String() = %q, want %q", c.name, got, c.wantMsg)
		}
	}
}

// TestCacheEcodeRegistered 断言三码已登记全局注册表（对已注册码再 Register 应 panic）
func TestCacheEcodeRegistered(t *testing.T) {
	for _, c := range []xc.XCode{ErrCacheMiss, ErrCacheReadFailed, ErrCacheNotInitialized} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("code %d not registered: Register did not panic on duplicate", c.Code())
				}
			}()
			xc.Register(c)
		}()
	}
}
