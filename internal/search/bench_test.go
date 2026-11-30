package search

import (
	"fmt"
	"strings"
	"testing"
)

// Representative final answers at two corpus sizes. Record index allocation
// separately from search so growth is visible instead of hidden in setup.
func BenchmarkAnswerIndexScale(b *testing.B) {
	for _, n := range []int{1000, 10000} {
		b.Run(fmt.Sprint(n), func(b *testing.B) {
			items := make([]Item, n)
			for i := range items {
				items[i] = Item{Kind: "answer", Text: fmt.Sprintf("answer %d: ", i) + strings.Repeat("The cache uses a write ahead log. ", 32), Prompt: "Why is the cache safe?", Title: "Cache investigation", Project: "/fixture/project"}
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				ix := New(items)
				if ix.Len() != n {
					b.Fatal(ix.Len())
				}
			}
			b.ReportMetric(float64(len(items[0].Text)), "answer-bytes/turn")
		})
	}
}

// A worst case: long prompts full of near misses, as pasted logs are.
func BenchmarkLongPrompts(b *testing.B) {
	text := strings.Repeat("f l a k e ", 800)
	items := make([]Item, 20000)
	for i := range items {
		items[i] = Item{Text: text}
	}
	ix := New(items)
	b.ResetTimer()
	for range b.N {
		ix.Search("flaky", 100)
	}
}
