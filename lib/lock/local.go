package lock

import (
	"sync"
)

type lockEntry struct {
	mu   sync.Mutex
	refs int
}

type Local struct {
	mu    sync.Mutex
	locks map[string]*lockEntry
}

func (l *Local) Lock(key string) {
	l.mu.Lock()
	entry := l.locks[key]
	if entry == nil {
		entry = &lockEntry{}
		l.locks[key] = entry
	}
	entry.refs++
	l.mu.Unlock()
	entry.mu.Lock()
}

func (l *Local) UnLock(key string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := l.locks[key]
	if entry == nil {
		return
	}
	entry.mu.Unlock()
	entry.refs--
	// 无人持有/等待时删除, 避免审计 nonce 等动态 key 造成 map 无限增长
	if entry.refs == 0 {
		delete(l.locks, key)
	}
}

// GetLock 返回 key 对应的互斥锁; 通过该接口持有的锁不参与自动回收
func (l *Local) GetLock(key string) *sync.Mutex {
	l.mu.Lock()
	defer l.mu.Unlock()
	entry := l.locks[key]
	if entry == nil {
		entry = &lockEntry{}
		l.locks[key] = entry
	}
	// 固定引用计数, 保证返回的锁对象在使用期间不会被回收
	entry.refs++
	return &entry.mu
}

func NewLocal() *Local {
	return &Local{
		locks: make(map[string]*lockEntry),
	}
}
