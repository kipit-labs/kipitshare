package domain

import (
	"slices"
	"strconv"
	"strings"
	"time"
)

// MaxRanges is the most separate pieces of a file a session's progress keeps: past it, a new piece apart from the
// others is dropped (a recipient may only slow down the counting of its own download).
const MaxRanges = 512

// Ranges are the byte ranges of a file a download session received, sorted, apart and not empty: [start, end).
type Ranges [][2]int64

// Add is r with [start, end) merged in; r itself when that is empty or when it would hold more than MaxRanges pieces.
func (r Ranges) Add(start, end int64) Ranges {
	if start < 0 || end <= start {
		return r
	}
	out := make(Ranges, 0, len(r)+1)
	i := 0
	for ; i < len(r) && r[i][1] < start; i++ {
		out = append(out, r[i])
	}
	for ; i < len(r) && r[i][0] <= end; i++ {
		start, end = min(start, r[i][0]), max(end, r[i][1])
	}
	out = append(append(out, [2]int64{start, end}), r[i:]...)
	if len(out) > MaxRanges {
		return r
	}
	return out
}

// Covers is whether r holds every byte of a file of size.
func (r Ranges) Covers(size int64) bool {
	if size == 0 {
		return true
	}
	return len(r) == 1 && r[0][0] == 0 && r[0][1] >= size
}

// String is r as the store keeps it: "0-100,200-300", ends excluded.
func (r Ranges) String() string {
	parts := make([]string, len(r))
	for i, p := range r {
		parts[i] = strconv.FormatInt(p[0], 10) + "-" + strconv.FormatInt(p[1], 10)
	}
	return strings.Join(parts, ",")
}

// ParseRanges reads what String wrote; a piece it can't read is left out.
func ParseRanges(s string) Ranges {
	var r Ranges
	for p := range strings.SplitSeq(s, ",") {
		a, b, ok := strings.Cut(p, "-")
		start, err1 := strconv.ParseInt(a, 10, 64)
		end, err2 := strconv.ParseInt(b, 10, 64)
		if ok && err1 == nil && err2 == nil {
			r = r.Add(start, end)
		}
	}
	return slices.Clip(r)
}

// Archive is the position of a share's archive of all its files, next to its files' positions 0, 1, …
const Archive = -1

// Sent is what one response sent of a share to a download session.
type Sent struct {
	SessionID string
	ShareID   string
	IP        string
	At        time.Time
	// Position is the file of the share (Archive for the archive of them all), Size its size, Files how many files the
	// share has. [Start, End) is the part of it the response sent; End == Start when it sent none of the file (a
	// multipart answer, an error).
	Position   int
	Size       int64
	Files      int
	Start, End int64
	// Bytes is what the response sent, headers left out; Sending how long the session's requests ran, when this one
	// was its last running (0 otherwise).
	Bytes   int64
	Sending time.Duration
}
