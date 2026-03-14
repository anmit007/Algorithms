package main

import (
	"log"
	"sync"
)

type LRUCache struct {
	cache       map[int]*Node
	cap         int
	left, right *Node
	mu          sync.Mutex
}

type Node struct {
	key, val int
	prev     *Node
	next     *Node
}

type ShardedLRUCache struct {
	shards    []*LRUCache
	numshards int
}

func Constructor(capacity int, numshards int) ShardedLRUCache {
	shardCapacity := capacity / numshards
	if shardCapacity < 1 {
		shardCapacity = 1
	}
	shards := make([]*LRUCache, numshards)

	for i := 0; i < numshards; i++ {
		cache := make(map[int]*Node)
		lruCache := &LRUCache{
			cache: cache,
			cap:   shardCapacity,
			left:  &Node{},
			right: &Node{},
		}
		lruCache.left.next = lruCache.right
		lruCache.right.prev = lruCache.left
		shards[i] = lruCache
	}

	return ShardedLRUCache{
		shards:    shards,
		numshards: numshards,
	}
}

func (s *ShardedLRUCache) getShard(key int) *LRUCache {
	index := key % s.numshards
	if index < 0 {
		index = -index
	}
	return s.shards[index]
}

func (c *LRUCache) delete(node *Node) {
	prev, next := node.prev, node.next
	next.prev, prev.next = prev, next
}

func (c *LRUCache) insert(node *Node) {
	prev, next := c.right.prev, c.right
	prev.next = node
	next.prev = node
	node.next, node.prev = next, prev
}

func (c *ShardedLRUCache) Get(key int) int {
	shard := c.getShard(key)
	shard.mu.Lock()
	defer shard.mu.Unlock()

	if node, found := shard.cache[key]; found {
		shard.delete(node)
		shard.insert(node)
		return node.val
	}
	log.Println("Cache Miss")
	return -1
}

func (c *ShardedLRUCache) Put(key int, value int) {
	shard := c.getShard(key)
	shard.mu.Lock()
	defer shard.mu.Unlock()
	if node, found := shard.cache[key]; found {
		shard.delete(node)
	}
	node := &Node{key: key, val: value}
	shard.insert(node)
	shard.cache[key] = node
	if len(shard.cache) > shard.cap {
		lruNode := shard.left.next
		shard.delete(lruNode)
		delete(shard.cache, lruNode.key)
	}
}
