package atproto

import (
	"strings"
	"testing"
	"time"
)

func TestEncodeTIDFormatAndMonotonicity(t *testing.T) {
	t1 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 6, 15, 12, 30, 0, 0, time.UTC)

	tid1 := EncodeTID(t1, 0)
	tid2 := EncodeTID(t2, 0)

	if len(tid1) != tidLength || len(tid2) != tidLength {
		t.Fatalf("expected length %d, got %d and %d", tidLength, len(tid1), len(tid2))
	}

	for _, tid := range []string{tid1, tid2} {
		for i := 0; i < len(tid); i++ {
			if !strings.ContainsRune(tidAlphabet, rune(tid[i])) {
				t.Fatalf("TID %q contains invalid char %q", tid, tid[i])
			}
		}
	}

	if !(tid1 < tid2) {
		t.Fatalf("expected %q < %q for chronological ordering", tid1, tid2)
	}
}

func TestSyntheticCursorForTime(t *testing.T) {
	if got := SyntheticCursorForTime(0); got != "" {
		t.Fatalf("expected empty cursor for 0, got %q", got)
	}
	if got := SyntheticCursorForTime(-100); got != "" {
		t.Fatalf("expected empty cursor for negative timestamp, got %q", got)
	}

	target := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	exact := EncodeTID(target, 0)
	buffered := SyntheticCursorForTime(target.Unix())

	if len(buffered) != tidLength {
		t.Fatalf("expected buffered TID length %d, got %d", tidLength, len(buffered))
	}
	if !(buffered > exact) {
		t.Fatalf("expected buffered cursor %q > exact %q", buffered, exact)
	}
}
