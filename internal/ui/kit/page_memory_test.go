package kit

import (
	"fmt"
	"testing"
)

// A PageMemory keeps the most recent locations, gives back what it kept
// for one, and drops the least recently used past its bound.
func TestPageMemoryKeepsTheMostRecentLocations(t *testing.T) {
	var m PageMemory[*int]
	made := 0
	mk := func() *int { made++; v := made; return &v }
	first := m.At("/a/0", mk)
	if again := m.At("/a/0", mk); again != first {
		t.Fatal("a kept location was made again")
	}
	for i := 1; i < PageMemoryLen; i++ {
		m.At(fmt.Sprint("/a/", i), mk)
	}
	m.At("/a/0", mk) // the most recent again: /a/1 is now the oldest
	m.At("/a/new", mk)
	if m.Len() != PageMemoryLen {
		t.Errorf("kept %d locations, want %d", m.Len(), PageMemoryLen)
	}
	if m.At("/a/0", mk) != first {
		t.Error("a location used recently was dropped")
	}
	n := made
	m.At("/a/1", mk)
	if made != n+1 {
		t.Error("the least recently used location was kept past the bound")
	}
}
