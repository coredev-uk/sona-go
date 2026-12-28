package kit

// PageMemory keeps what a page wants back when it is made again (its scroll
// place, a sort, a find text), by history location: the shell makes a page
// anew on Back and Forward and on a theme or language change, so state that
// must survive lives in the feature, here. It holds the PageMemoryLen
// locations used most recently. The zero value is ready. Main thread.
type PageMemory[T any] struct {
	keys []string
	vals []T
}

// PageMemoryLen is how many locations a PageMemory keeps.
const PageMemoryLen = 32

// At returns what is kept for loc, made with make on first use, and makes
// loc the most recent.
func (m *PageMemory[T]) At(loc string, make func() T) T {
	for i, k := range m.keys {
		if k == loc {
			v := m.vals[i]
			m.keys = append(append(m.keys[:i], m.keys[i+1:]...), k)
			m.vals = append(append(m.vals[:i], m.vals[i+1:]...), v)
			return v
		}
	}
	v := make()
	if len(m.keys) == PageMemoryLen {
		m.keys, m.vals = m.keys[1:], m.vals[1:]
	}
	m.keys = append(m.keys, loc)
	m.vals = append(m.vals, v)
	return v
}

// Len is how many locations are kept.
func (m *PageMemory[T]) Len() int { return len(m.keys) }
