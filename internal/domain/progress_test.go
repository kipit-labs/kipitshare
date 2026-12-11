package domain

import (
	"slices"
	"testing"
)

func TestRanges(t *testing.T) {
	var r Ranges
	// A download manager's chunks, the last one first: whole only once every chunk is in.
	r = r.Add(75, 100)
	if r.Covers(100) {
		t.Fatal("the last chunk alone covers the file")
	}
	r = r.Add(0, 25).Add(50, 75)
	if r.Covers(100) || r.String() != "0-25,50-100" {
		t.Fatalf("three chunks: %s", r)
	}
	r = r.Add(25, 50)
	if !r.Covers(100) || r.String() != "0-100" {
		t.Fatalf("four chunks: %s", r)
	}
	if r.Covers(101) {
		t.Error("covers a larger file")
	}

	// Overlaps, repeats, empty and negative pieces.
	r = Ranges{}.Add(10, 20).Add(15, 30).Add(10, 20).Add(5, 5).Add(-1, 3).Add(40, 30)
	if r.String() != "10-30" {
		t.Errorf("overlaps: %s", r)
	}
	r = r.Add(0, 50)
	if r.String() != "0-50" {
		t.Errorf("swallowed: %s", r)
	}
	if !(Ranges{}).Covers(0) || (Ranges{}).Covers(1) {
		t.Error("an empty file")
	}

	// Round trip through the store, and what it can't read.
	if got := ParseRanges("0-25,50-100"); !slices.Equal(got, Ranges{{0, 25}, {50, 100}}) {
		t.Errorf("parse: %v", got)
	}
	if got := ParseRanges("x,5-2,3-9,"); !slices.Equal(got, Ranges{{3, 9}}) {
		t.Errorf("parse junk: %v", got)
	}
	if got := ParseRanges(""); len(got) != 0 {
		t.Errorf("parse empty: %v", got)
	}

	// Past MaxRanges pieces, a new piece apart is dropped; one that joins others still goes in.
	r = nil
	for i := range MaxRanges {
		r = r.Add(int64(i*10), int64(i*10+5))
	}
	if len(r) != MaxRanges {
		t.Fatalf("pieces: %d", len(r))
	}
	if got := r.Add(100_000, 100_005); len(got) != MaxRanges || got[len(got)-1][0] == 100_000 {
		t.Error("a piece past the cap went in")
	}
	if got := r.Add(5, 10); len(got) != MaxRanges-1 {
		t.Errorf("joining two pieces: %d", len(got))
	}
}
