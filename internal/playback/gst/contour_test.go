//go:build linux || (cgo && (darwin || windows))

package gst

import (
	"os"
	"testing"
	"time"
)

// A file's contour is its loudness per step, from its start: a steady
// tone measures the same in every step, silence measures nothing, and the
// span asked for bounds it. A file that does not decode fails.
func TestContour(t *testing.T) {
	if !Have("decodebin") {
		t.Skip("decodebin not installed")
	}
	tone, err := os.ReadFile("testdata/sine2s.m4a")
	if err != nil {
		t.Fatal(err)
	}
	c, err := Contour(tone, time.Minute, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	// 2.027 s of audio: 20 whole steps.
	if len(c) != 20 {
		t.Fatalf("%d steps, want 20: %v", len(c), c)
	}
	// The steps away from the encoder's ramp at either end.
	ref := c[len(c)/2]
	if ref < 1e-3 {
		t.Fatalf("a tone measured %g", ref)
	}
	for i, p := range c[2 : len(c)-2] {
		if p < ref*0.9 || p > ref*1.1 {
			t.Errorf("step %d measured %g, want a steady tone's %g", i+2, p, ref)
		}
	}

	short, err := Contour(tone, 500*time.Millisecond, 10*time.Second)
	if err != nil || len(short) != 5 {
		t.Errorf("a 500 ms span gave %d steps (%v), want 5", len(short), err)
	}

	silence, err := os.ReadFile("testdata/silence2s.adts")
	if err != nil {
		t.Fatal(err)
	}
	q, err := Contour(silence, time.Minute, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if len(q) == 0 {
		t.Fatal("silence measured no steps")
	}
	for i, p := range q {
		if p > 1e-8 {
			t.Errorf("silence measured %g at step %d", p, i)
		}
	}

	if _, err := Contour([]byte("not an audio file at all"), time.Minute, 10*time.Second); err == nil {
		t.Error("a file that does not decode was measured")
	}
}
