package lock

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

func TestLocal_GetLock(t *testing.T) {
	l := NewLocal()
	wg := sync.WaitGroup{}
	wg.Add(3)
	var l1 *sync.Mutex
	var l2 *sync.Mutex
	var l3 *sync.Mutex
	var i int64
	go func() {
		l1 = l.GetLock("key")
		fmt.Printf("l1 %p %d\n", l1, atomic.LoadInt64(&i))
		l1.Lock()
		fmt.Printf("l1 %d\n", atomic.LoadInt64(&i))
		atomic.AddInt64(&i, 1)
		l1.Unlock()
		wg.Done()
	}()
	go func() {
		l2 = l.GetLock("key")
		fmt.Printf("l2 %p %d\n", l2, atomic.LoadInt64(&i))
		l2.Lock()
		fmt.Printf("l2 %d\n", atomic.LoadInt64(&i))
		atomic.AddInt64(&i, 1)
		l2.Unlock()
		wg.Done()
	}()
	go func() {
		l3 = l.GetLock("key")
		fmt.Printf("l3 %p %d\n", l3, atomic.LoadInt64(&i))
		l3.Lock()
		fmt.Printf("l3 %d\n", atomic.LoadInt64(&i))
		atomic.AddInt64(&i, 1)
		l3.Unlock()
		wg.Done()
	}()
	wg.Wait()

	fmt.Printf("%p %p %p\n", l1, l2, l3)
	fmt.Println(l1 == l2, l2 == l3)
	fmt.Println(&sync.Mutex{} == &sync.Mutex{})
}

func TestLocal_Lock(t *testing.T) {
	l := NewLocal()
	wg := sync.WaitGroup{}
	m := 10
	wg.Add(m)
	i := 0
	for j := 0; j < m; j++ {
		go func() {
			l.Lock("key")
			//fmt.Println(j, i)
			i++
			fmt.Println(j, i)
			l.UnLock("key")
			wg.Done()
		}()
	}

	wg.Wait()
	fmt.Println(i)

}
func TestSyncMap(t *testing.T) {
	m := sync.Map{}
	wg := sync.WaitGroup{}
	wg.Add(3)
	go func() {
		v, ok := m.LoadOrStore("key", 1)
		fmt.Println(1, v, ok)
		wg.Done()
	}()
	go func() {
		v, ok := m.LoadOrStore("key", 2)
		fmt.Println(2, v, ok)
		wg.Done()
	}()
	go func() {
		v, ok := m.LoadOrStore("key", 3)
		fmt.Println(3, v, ok)
		wg.Done()
	}()
	wg.Wait()
}
