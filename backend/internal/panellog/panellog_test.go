package panellog

import (
	"fmt"
	"strings"
	"testing"
)

func TestAppendTruncatesInPlaceWithoutShiftingBasePointer(t *testing.T) {
	mu.Lock()
	lines = make([]string, 0, maxLines+16)
	mu.Unlock()

	for i := 0; i < maxLines; i++ {
		Append(fmt.Sprintf("line-%04d", i))
	}

	mu.Lock()
	baseBefore := &lines[0]
	capBefore := cap(lines)
	mu.Unlock()

	// Append 10 more lines; in-place copy+clear keeps the slice anchored at the
	// same base pointer instead of advancing the slice header and pinning
	// evicted strings in the unreferenced prefix of the backing array.
	for i := maxLines; i < maxLines+10; i++ {
		Append(fmt.Sprintf("line-%04d", i))
	}

	got := Lines()
	if len(got) != maxLines {
		t.Fatalf("len(Lines()) = %d, want %d", len(got), maxLines)
	}
	if !strings.HasSuffix(got[0], "line-0010") {
		t.Fatalf("first line = %q, want suffix line-0010", got[0])
	}
	if !strings.HasSuffix(got[len(got)-1], fmt.Sprintf("line-%04d", maxLines+9)) {
		t.Fatalf("last line = %q, want suffix line-%04d", got[len(got)-1], maxLines+9)
	}

	mu.Lock()
	baseAfter := &lines[0]
	capAfter := cap(lines)
	backing := lines[:cap(lines)]
	retained := 0
	for i := len(lines); i < len(backing); i++ {
		if backing[i] != "" {
			retained++
		}
	}
	mu.Unlock()

	t.Logf("baseBefore=%p baseAfter=%p capBefore=%d capAfter=%d retainedTail=%d",
		baseBefore, baseAfter, capBefore, capAfter, retained)
	if baseAfter != baseBefore {
		t.Fatalf("slice header shifted (%p -> %p), pinning evicted strings in backing array prefix", baseBefore, baseAfter)
	}
	if retained != 0 {
		t.Fatalf("evicted tail slots still retain %d non-empty strings", retained)
	}
}
