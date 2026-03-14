package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
)

// TESTS ARE AI GENERATED AS LC DOESNOT ALLOW TO DOWNLOAD TEST FILES

// ─── Constructor edge cases ───────────────────────────────────────────────────

func TestConstructorCapacitySmallerThanShards(t *testing.T) {
	c := Constructor(2, 5)
	c.Put(1, 1)
	if got := c.Get(1); got != 1 {
		t.Errorf("expected 1, got %d", got)
	}
}

func TestConstructorSingleShard(t *testing.T) {
	c := Constructor(2, 1)
	c.Put(1, 1)
	c.Put(2, 2)
	c.Put(3, 3) // evicts 1
	if got := c.Get(1); got != -1 {
		t.Errorf("key 1 should be evicted, got %d", got)
	}
	if got := c.Get(3); got != 3 {
		t.Errorf("expected 3, got %d", got)
	}
}

// ─── Basic correctness ────────────────────────────────────────────────────────

func TestGetMiss(t *testing.T) {
	c := Constructor(4, 2)
	if got := c.Get(99); got != -1 {
		t.Errorf("expected -1, got %d", got)
	}
}

func TestPutAndGet(t *testing.T) {
	c := Constructor(4, 2)
	c.Put(1, 100)
	if got := c.Get(1); got != 100 {
		t.Errorf("expected 100, got %d", got)
	}
}

func TestOverwrite(t *testing.T) {
	c := Constructor(4, 2)
	c.Put(1, 10)
	c.Put(1, 20)
	if got := c.Get(1); got != 20 {
		t.Errorf("expected 20, got %d", got)
	}
}

// ─── Shard routing ────────────────────────────────────────────────────────────

func TestKeysOnDifferentShardsAreIndependent(t *testing.T) {
	c := Constructor(4, 2)
	c.Put(0, 0)
	c.Put(1, 1)
	c.Put(2, 2)
	c.Put(3, 3)
	assertEqual(t, "get(0)", c.Get(0), 0)
	assertEqual(t, "get(1)", c.Get(1), 1)
	assertEqual(t, "get(2)", c.Get(2), 2)
	assertEqual(t, "get(3)", c.Get(3), 3)
}

func TestEvictionIsLocalToShard(t *testing.T) {
	// capacity=2, shards=2 → 1 slot per shard
	c := Constructor(2, 2)
	c.Put(0, 10) // shard 0
	c.Put(1, 11) // shard 1
	c.Put(2, 12) // shard 0, evicts key 0
	c.Put(3, 13) // shard 1, evicts key 1

	if got := c.Get(0); got != -1 {
		t.Errorf("key 0 should be evicted, got %d", got)
	}
	if got := c.Get(1); got != -1 {
		t.Errorf("key 1 should be evicted, got %d", got)
	}
	assertEqual(t, "get(2)", c.Get(2), 12)
	assertEqual(t, "get(3)", c.Get(3), 13)
}

// ─── LRU ordering within a shard ─────────────────────────────────────────────

func TestGetPromotesKey(t *testing.T) {
	// capacity=4, shards=2 → 2 slots per shard; use only even keys → shard 0
	c := Constructor(4, 2)
	c.Put(0, 0)
	c.Put(2, 2)
	c.Get(0)    // promote 0 → key 2 becomes LRU
	c.Put(4, 4) // evicts key 2
	if got := c.Get(2); got != -1 {
		t.Errorf("key 2 should be evicted, got %d", got)
	}
	assertEqual(t, "get(0)", c.Get(0), 0)
	assertEqual(t, "get(4)", c.Get(4), 4)
}

func TestOverwritePromotesKey(t *testing.T) {
	c := Constructor(4, 2)
	c.Put(0, 0)
	c.Put(2, 2)
	c.Put(0, 99) // overwrite + promote → key 2 is LRU
	c.Put(4, 4)  // evicts key 2
	if got := c.Get(2); got != -1 {
		t.Errorf("key 2 should be evicted, got %d", got)
	}
	assertEqual(t, "get(0)", c.Get(0), 99)
}

// ─── Negative keys ────────────────────────────────────────────────────────────

func TestNegativeKeys(t *testing.T) {
	c := Constructor(4, 2)
	c.Put(-1, 101)
	c.Put(-2, 102)
	assertEqual(t, "get(-1)", c.Get(-1), 101)
	assertEqual(t, "get(-2)", c.Get(-2), 102)
}

func TestNegativeKeyEviction(t *testing.T) {
	// -1 % 2 == -1 → index=1; -3 % 2 == -1 → index=1 (same shard)
	c := Constructor(2, 2)
	c.Put(-1, 1)
	c.Put(-3, 3) // evicts -1 on shard 1
	if got := c.Get(-1); got != -1 {
		t.Errorf("key -1 should be evicted, got %d", got)
	}
	assertEqual(t, "get(-3)", c.Get(-3), 3)
}

// ─── Capacity ceiling ─────────────────────────────────────────────────────────

func TestShardNeverExceedsCapacity(t *testing.T) {
	numShards := 4
	capPerShard := 3
	c := Constructor(capPerShard*numShards, numShards)
	for i := 0; i < 100; i++ {
		c.Put(i, i)
	}
	for _, shard := range c.shards {
		if len(shard.cache) > capPerShard {
			t.Errorf("shard exceeded capacity: size=%d cap=%d", len(shard.cache), capPerShard)
		}
	}
}

// ─── Concurrency ──────────────────────────────────────────────────────────────

func TestConcurrentMixedOps(t *testing.T) {
	c := Constructor(16, 4)
	var wg sync.WaitGroup
	for i := 0; i < 200; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c.Put(i%20, i)
			c.Get(i % 20)
		}(i)
	}
	wg.Wait()
}

func TestConcurrentDifferentShards(t *testing.T) {
	c := Constructor(400, 4)
	var wg sync.WaitGroup
	var completed int64
	for shard := 0; shard < 4; shard++ {
		wg.Add(1)
		go func(shardID int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				key := shardID + i*4 // pinned to this shard
				c.Put(key, key*10)
				c.Get(key)
				atomic.AddInt64(&completed, 1)
			}
		}(shard)
	}
	wg.Wait()
	if completed != 200 {
		t.Errorf("expected 200 completed ops, got %d", completed)
	}
}

func TestConcurrentSameKey(t *testing.T) {
	c := Constructor(8, 2)
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(v int) {
			defer wg.Done()
			c.Put(42, v)
		}(i)
	}
	wg.Wait()
	if got := c.Get(42); got == -1 {
		t.Error("key 42 should still be present after concurrent puts")
	}
}

// ─── Example ──────────────────────────────────────────────────────────────────

func ExampleShardedLRUCache() {
	c := Constructor(4, 2)
	c.Put(1, 1)
	c.Put(2, 2)
	fmt.Println(c.Get(1)) // 1
	c.Put(3, 3)           // evicts LRU on shard 1 (keys 1 and 3 are both odd)
	fmt.Println(c.Get(1)) // 1 — promoted by earlier Get
	fmt.Println(c.Get(2)) // 2 — shard 0, untouched
	// Output:
	// 1
	// 1
	// 2
}

// ─── Helper ───────────────────────────────────────────────────────────────────

func assertEqual(t *testing.T, label string, got, want int) {
	t.Helper()
	if got != want {
		t.Errorf("%s: expected %d, got %d", label, want, got)
	}
}

func BenchmarkLRU_SingleShard(b *testing.B) {
	// 1000 capacity, all bottlenecked on 1 shard
	cache := Constructor(1000, 1)

	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		i := 0 // Local counter for this specific goroutine
		for pb.Next() {
			// Modulo 500 forces a realistic mix of cache hits and misses
			key := i % 500
			cache.Put(key, i)
			cache.Get(key)
			i++
		}
	})
}

// Benchmark with 16 Shards (Simulating our high-throughput concurrent cache)
func BenchmarkLRU_16Shards(b *testing.B) {
	// 1000 capacity, load-balanced across 16 independent locks
	cache := Constructor(1000, 16)

	b.ResetTimer()

	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			key := i % 500
			cache.Put(key, i)
			cache.Get(key)
			i++
		}
	})
}
