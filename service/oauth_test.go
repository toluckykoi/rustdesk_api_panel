package service

import (
	"testing"
	"time"
)

// TestSetOauthCacheRenewal 续期后旧 TTL 定时器不应提前删除新条目
func TestSetOauthCacheRenewal(t *testing.T) {
	os := &OauthService{}
	key := "test-renew-key"
	item1 := &OauthCacheItem{Action: OauthActionTypeLogin}
	// 首次写入, 1s 后过期
	os.SetOauthCache(key, item1, 1)
	// 300ms 后续期为 2s: 旧定时器(1s)必须被取消
	time.Sleep(300 * time.Millisecond)
	item2 := &OauthCacheItem{Action: OauthActionTypeLogin, UserId: 1}
	os.SetOauthCache(key, item2, 2)
	// 等过旧 TTL(1s), 新条目必须仍然存在
	time.Sleep(900 * time.Millisecond)
	v := os.GetOauthCache(key)
	if v == nil || v.UserId != 1 {
		t.Fatalf("renewed item was deleted by stale timer: %+v", v)
	}
	// 等新 TTL(2s) 过期后应被删除(给清理留一点余量)
	time.Sleep(2200 * time.Millisecond)
	if v := os.GetOauthCache(key); v != nil {
		t.Fatalf("item should be expired after new TTL: %+v", v)
	}
}

// TestSetOauthCacheConcurrent 并发续期/读取不应误删或产生可见的损坏状态
func TestSetOauthCacheConcurrent(t *testing.T) {
	os := &OauthService{}
	key := "test-concurrent-key"
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func(n int) {
			defer func() { done <- struct{}{} }()
			for j := 0; j < 200; j++ {
				item := &OauthCacheItem{Action: OauthActionTypeLogin, UserId: uint(n)}
				os.SetOauthCache(key, item, 1)
				_ = os.GetOauthCache(key)
			}
		}(i)
	}
	for i := 0; i < 8; i++ {
		<-done
	}
	os.DeleteOauthCache(key)
}
