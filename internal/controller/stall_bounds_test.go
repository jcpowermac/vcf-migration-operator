package controller

// Boundary tests for the old-worker stall event notes (util.MaxEventNoteBytes).

import (
	"fmt"
	"strings"
	"testing"

	"github.com/openshift/vcf-migration-operator/internal/util"
)

// msA names the MachineSet used by the stall-message table cases.
const msA = "ms-a"

func TestStallOmitSuffix(t *testing.T) {
	if got := stallOmitSuffix(nil); got != "" {
		t.Fatalf("stallOmitSuffix(nil) = %q, want empty", got)
	}
	if got := stallOmitSuffix([]string{"a", "b"}); got != "; ... and 2 more machine(s) omitted: [a, b]" {
		t.Fatalf("stallOmitSuffix([a b]) = %q", got)
	}
}

func TestStallOmitSuffixFit(t *testing.T) {
	t.Run("empty omitted", func(t *testing.T) {
		if got := stallOmitSuffixFit(nil, 100); got != "" {
			t.Fatalf("got %q, want empty", got)
		}
	})
	t.Run("non-positive budget truncates to empty", func(t *testing.T) {
		if got := stallOmitSuffixFit([]string{"a"}, 0); got != "" {
			t.Fatalf("got %q, want empty for maxSuffixBytes=0", got)
		}
		if got := stallOmitSuffixFit([]string{"a"}, -3); got != "" {
			t.Fatalf("got %q, want empty for negative budget", got)
		}
	})
	t.Run("suffix fits returned as-is", func(t *testing.T) {
		omitted := []string{"a", "b"}
		want := stallOmitSuffix(omitted)
		if got := stallOmitSuffixFit(omitted, len(want)+10); got != want {
			t.Fatalf("got %q, want full suffix %q", got, want)
		}
	})
	t.Run("names dropped one by one until it fits", func(t *testing.T) {
		omitted := []string{"alpha", "bravo", "charlie"}
		// A budget that fits the count prefix plus exactly one short name but
		// not all three, so the loop must drop names.
		maxSuffixBytes := len("; ... and 3 more machine(s) omitted: [alpha]")
		got := stallOmitSuffixFit(omitted, maxSuffixBytes)
		if len(got) > maxSuffixBytes {
			t.Fatalf("got %d bytes (%q), want <= %d", len(got), got, maxSuffixBytes)
		}
		if !strings.HasPrefix(got, "; ... and 3 more machine(s) omitted: [") {
			t.Fatalf("got %q, want the 3-more omitted prefix", got)
		}
	})
	t.Run("budget only fits the count", func(t *testing.T) {
		omitted := []string{"a", "b", "c"}
		// countPrefix is 37 bytes; a 10-byte budget leaves no room for names, so
		// the count-only form is truncated to the budget.
		got := stallOmitSuffixFit(omitted, 10)
		if len(got) > 10 {
			t.Fatalf("got %d bytes (%q), want <= 10", len(got), got)
		}
		if !strings.HasPrefix(got, "; ... and") {
			t.Fatalf("got %q, want the count-only truncated form", got)
		}
	})
	t.Run("budget fits prefix but no name (names exhausted fallback)", func(t *testing.T) {
		omitted := []string{"ab"}
		countPrefix := fmt.Sprintf("; ... and %d more machine(s) omitted: [", len(omitted))
		// available > 0 (enter the loop) but even the single name makes the trial
		// exceed the budget, so all names are dropped and the post-loop count-only
		// fallback is returned (distinct from the early available<=0 return).
		maxSuffixBytes := len(countPrefix) + 2
		got := stallOmitSuffixFit(omitted, maxSuffixBytes)
		if got != "; ... and 1 more machine(s) omitted" {
			t.Fatalf("got %q, want the count-only fallback", got)
		}
	})
}

func TestBoundOldWorkerStallEventNote(t *testing.T) {
	t.Run("within limit unchanged", func(t *testing.T) {
		parts := []stallDetailPart{
			{machineSetName: msA, text: "machines [a, b] stalled", machineNames: []string{"a", "b"}},
		}
		want := oldWorkerStallEventPrefix + "machines [a, b] stalled"
		if got := boundOldWorkerStallEventNote(parts); got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
	t.Run("over limit omits trailing machines", func(t *testing.T) {
		parts := []stallDetailPart{
			{machineSetName: msA, text: strings.Repeat("x", 600), machineNames: []string{"m1", "m2"}},
			{machineSetName: "ms-b", text: strings.Repeat("y", 600), machineNames: []string{"m3"}},
		}
		got := boundOldWorkerStallEventNote(parts)
		if len(got) > util.MaxEventNoteBytes {
			t.Fatalf("got %d bytes, want <= %d", len(got), util.MaxEventNoteBytes)
		}
		if !strings.HasPrefix(got, oldWorkerStallEventPrefix) {
			t.Fatalf("got %q, want the stall prefix", got)
		}
		if !strings.HasSuffix(got, "; ... and 1 more machine(s) omitted: [m3]") {
			t.Fatalf("got %q, want m3 summarized as omitted", got)
		}
	})
	t.Run("over limit with no includable part", func(t *testing.T) {
		parts := []stallDetailPart{
			{machineSetName: msA, text: strings.Repeat("z", 1100), machineNames: []string{"m1"}},
		}
		got := boundOldWorkerStallEventNote(parts)
		if len(got) > util.MaxEventNoteBytes {
			t.Fatalf("got %d bytes, want <= %d", len(got), util.MaxEventNoteBytes)
		}
		want := oldWorkerStallEventPrefix + "; ... and 1 more machine(s) omitted: [m1]"
		if got != want {
			t.Fatalf("got %q, want %q", got, want)
		}
	})
}
