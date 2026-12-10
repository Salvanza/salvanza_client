package pbscommon

import (
	"bytes"
	"sync"
	"testing"
)

func TestByteChunkCacheEvictsOldestOverTheByteLimit(t *testing.T) {
	c := newByteChunkCache(100)
	c.put(1, make([]byte, 40))
	c.put(2, make([]byte, 40))
	if _, ok := c.get(1); !ok { // 1 is now the most recently used
		t.Fatal("1 should be cached")
	}
	c.put(3, make([]byte, 40)) // 120 bytes: the least recently used (2) goes
	if _, ok := c.get(2); ok {
		t.Error("2 should have been evicted")
	}
	if _, ok := c.get(1); !ok {
		t.Error("1 should have stayed")
	}
	if _, ok := c.get(3); !ok {
		t.Error("3 should be cached")
	}
	if c.bytes != 80 || c.ll.Len() != 2 {
		t.Errorf("cache holds %d bytes in %d chunks, want 80 in 2", c.bytes, c.ll.Len())
	}
}

func TestByteChunkCacheHoldsManySmallChunks(t *testing.T) {
	c := newByteChunkCache(1000)
	for i := 0; i < 100; i++ {
		c.put(i, make([]byte, 10))
	}
	if c.ll.Len() != 100 || c.bytes != 1000 {
		t.Errorf("cache holds %d bytes in %d chunks, want 1000 in 100 (no count limit)", c.bytes, c.ll.Len())
	}
	c.put(100, make([]byte, 25)) // 1025: evicts the oldest three (30 bytes)
	if c.bytes > 1000 {
		t.Errorf("cache holds %d bytes, over its limit 1000", c.bytes)
	}
	if _, ok := c.get(0); ok {
		t.Error("the oldest chunk should be gone")
	}
	if _, ok := c.get(99); !ok {
		t.Error("a recent chunk should stay")
	}
}

func TestByteChunkCacheKeepsOneChunkOverTheLimit(t *testing.T) {
	c := newByteChunkCache(10)
	c.put(1, make([]byte, 5))
	c.put(2, make([]byte, 50)) // alone over the limit: kept, the rest goes
	if _, ok := c.get(2); !ok {
		t.Fatal("the chunk just stored must stay")
	}
	if _, ok := c.get(1); ok {
		t.Error("1 should have been evicted to make room")
	}
	c.put(3, make([]byte, 4)) // the big one is now the oldest and goes
	if _, ok := c.get(2); ok {
		t.Error("the oversize chunk should go once something newer arrives")
	}
	if c.bytes != 4 {
		t.Errorf("cache holds %d bytes, want 4", c.bytes)
	}
}

func TestByteChunkCacheOverwriteAdjustsBytes(t *testing.T) {
	c := newByteChunkCache(100)
	c.put(1, make([]byte, 30))
	c.put(1, make([]byte, 10))
	if c.bytes != 10 || c.ll.Len() != 1 {
		t.Errorf("cache holds %d bytes in %d chunks after an overwrite, want 10 in 1", c.bytes, c.ll.Len())
	}
}

func TestCountChunkCacheStillCountsChunks(t *testing.T) {
	c := newChunkCache(2)
	c.put(1, make([]byte, 1<<20))
	c.put(2, make([]byte, 1<<20))
	c.put(3, make([]byte, 1<<20))
	if c.ll.Len() != 2 || c.bytes != 2<<20 {
		t.Errorf("cache holds %d chunks, %d bytes, want 2 and %d", c.ll.Len(), c.bytes, 2<<20)
	}
}

func TestByteChunkCacheConcurrent(t *testing.T) {
	c := newByteChunkCache(4096)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				c.put((g*31+i)%64, bytes.Repeat([]byte{byte(i)}, 100+i%50))
				c.get(i % 64)
			}
		}(g)
	}
	wg.Wait()
	if c.bytes > 4096 || c.bytes < 0 {
		t.Errorf("cache holds %d bytes, limit 4096", c.bytes)
	}
	var sum int64
	for el := c.ll.Front(); el != nil; el = el.Next() {
		sum += int64(len(el.Value.(*chunkCacheEntry).data))
	}
	if sum != c.bytes {
		t.Errorf("byte count %d does not match the chunks held (%d)", c.bytes, sum)
	}
}

// A reader with a blob cache fetches each chunk once however the reads jump
// about and however small its decompressed cache is; without one the same
// reads fetch the chunks again.
func TestBlobCacheAvoidsRefetch(t *testing.T) {
	order := []int{0, 5, 2, 4, 1, 3}
	run := func(blobBytes int64) DIDXReaderAtStats {
		a := makeDIDX(t, nil, payloadsOf(6, 64)...)
		f := newFakePBSWithDIDX(t, "a.didx", a, nil)
		r, _, err := f.NewDIDXReaderAt("a.didx", 2, nil)
		if err != nil {
			t.Fatal(err)
		}
		r.SetPrefetchEnabled(false)
		r.SetBlobCacheBytes(blobBytes)
		buf := make([]byte, 8)
		for round := 0; round < 3; round++ {
			for _, ci := range order {
				if _, err := r.ReadAt(buf, int64(ci*64)); err != nil {
					t.Fatal(err)
				}
			}
		}
		return r.Stats()
	}
	if st := run(0); st.ChunksRefetched == 0 {
		t.Errorf("without a blob cache the 2-chunk cache should refetch, got %d fetched and none twice", st.ChunksFetched)
	}
	if st := run(1 << 20); st.ChunksFetched != 6 || st.ChunksRefetched != 0 {
		t.Errorf("with a blob cache: %d fetched, %d refetched; want 6 and 0", st.ChunksFetched, st.ChunksRefetched)
	}
}

// What the blob cache hands back is the chunk's own bytes, checked against the
// index when first fetched.
func TestBlobCacheServesTheSameBytes(t *testing.T) {
	payloads := payloadsOf(4, 64)
	a := makeDIDX(t, nil, payloads...)
	f := newFakePBSWithDIDX(t, "a.didx", a, nil)
	r, _, err := f.NewDIDXReaderAt("a.didx", 1, nil)
	if err != nil {
		t.Fatal(err)
	}
	r.SetPrefetchEnabled(false)
	r.SetBlobCacheBytes(1 << 20)
	for round := 0; round < 2; round++ {
		for ci := len(payloads) - 1; ci >= 0; ci-- {
			got := make([]byte, len(payloads[ci]))
			if _, err := r.ReadAt(got, int64(ci*64)); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got, payloads[ci]) {
				t.Fatalf("round %d chunk %d: wrong bytes", round, ci)
			}
		}
	}
}

func TestImageBrowseCacheBytesSensible(t *testing.T) {
	if n := ImageBrowseCacheBytes(); n < 32<<20 || n > 256<<20 {
		t.Errorf("ImageBrowseCacheBytes = %d, want 32 to 256 MiB", n)
	}
}
