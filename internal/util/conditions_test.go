package util

import (
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	migrationv1alpha1 "github.com/openshift/vcf-migration-operator/api/v1alpha1"
)

func TestStatusConditionChanged(t *testing.T) {
	prev := metav1.Condition{
		Status:             metav1.ConditionFalse,
		Reason:             "Planning",
		Message:            "waiting",
		ObservedGeneration: 1,
		LastTransitionTime: metav1.NewTime(time.Unix(1, 0)),
	}
	if StatusConditionChanged(prev, prev) {
		t.Fatal("identical conditions reported as changed")
	}
	for _, tt := range []struct {
		name   string
		change func(*metav1.Condition)
	}{
		{"status", func(c *metav1.Condition) { c.Status = metav1.ConditionTrue }},
		{"reason", func(c *metav1.Condition) { c.Reason = "Blocked" }},
		{"message", func(c *metav1.Condition) { c.Message = "rechecking" }},
		{"observed generation", func(c *metav1.Condition) { c.ObservedGeneration++ }},
		{"transition time", func(c *metav1.Condition) { c.LastTransitionTime = metav1.NewTime(time.Unix(2, 0)) }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			next := prev
			tt.change(&next)
			if !StatusConditionChanged(prev, next) {
				t.Fatal("condition update not detected")
			}
		})
	}
}

func TestSetConditionRefreshesObservedGeneration(t *testing.T) {
	migration := &migrationv1alpha1.VmwareCloudFoundationMigration{ObjectMeta: metav1.ObjectMeta{Generation: 1}}
	const conditionType = migrationv1alpha1.ConditionStoragePlanned
	if !SetCondition(migration, conditionType, metav1.ConditionTrue, migrationv1alpha1.ReasonCompleted, "planned") {
		t.Fatal("initial condition was not reported as changed")
	}
	before := migration.Status.Conditions[0]
	migration.Generation++
	if !SetCondition(migration, conditionType, metav1.ConditionTrue, migrationv1alpha1.ReasonCompleted, "planned") {
		t.Fatal("generation-only update was not reported as changed")
	}
	after := migration.Status.Conditions[0]
	if after.ObservedGeneration != migration.Generation {
		t.Fatalf("observed generation = %d, want %d", after.ObservedGeneration, migration.Generation)
	}
	if !after.LastTransitionTime.Equal(&before.LastTransitionTime) {
		t.Fatal("generation-only update changed the transition time")
	}
	if SetCondition(migration, conditionType, metav1.ConditionTrue, migrationv1alpha1.ReasonCompleted, "planned") {
		t.Fatal("identical condition reported as changed")
	}
}

func TestTruncateToBytes(t *testing.T) {
	const sampleText = "hello"
	for _, tt := range []struct {
		name     string
		in       string
		maxBytes int
		want     string
	}{
		{"zero limit", sampleText, 0, ""},
		{"negative limit", sampleText, -5, ""},
		{"empty input", "", 5, ""},
		{"shorter than limit", sampleText, 6, sampleText},
		{"exact limit", sampleText, 5, sampleText},
		{"over limit", sampleText, 4, "hell"},
		{"cut inside a two-byte rune", "aéz", 2, "a"},
		{"cut on a rune boundary", "aéz", 3, "aé"},
		{"cut inside the first rune", "🐇z", 3, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := TruncateToBytes(tt.in, tt.maxBytes); got != tt.want {
				t.Fatalf("TruncateToBytes(%q, %d) = %q, want %q", tt.in, tt.maxBytes, got, tt.want)
			}
		})
	}
}

func TestBoundConditionMessage(t *testing.T) {
	const suffix = "; ... and 1 more machine(s) omitted"
	limit := strings.Repeat("a", MaxConditionMessageBytes)
	prefix := strings.Repeat("a", MaxConditionMessageBytes-len(suffix))
	commaPrefix := "[" + strings.Repeat("a", len(prefix)-3)
	for _, tt := range []struct {
		name string
		msg  string
		want string
	}{
		{"short message", "Waiting for old worker deletion", "Waiting for old worker deletion"},
		{"exact limit", limit, limit},
		{"no separators", limit + "a", prefix + suffix},
		{"cut inside a rune", prefix[:len(prefix)-1] + "é" + limit, prefix[:len(prefix)-1] + suffix},
		{"semicolon separator", "[a, b]; [" + limit + "]", "[a, b]" + suffix},
		{"comma separator", commaPrefix + ", " + limit + "]", commaPrefix + suffix},
		{"all machines preserved", "[a, b]; " + limit, "[a, b]" + suffix},
		{"omitted machine count", "[a]; [" + limit + ", b, c]", "[a]; ... and 3 more machine(s) omitted"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := BoundConditionMessage(tt.msg); got != tt.want {
				t.Fatalf("BoundConditionMessage() = %d bytes (ends with %q); want %d bytes (ends with %q)",
					len(got), got[max(0, len(got)-60):], len(tt.want), tt.want[max(0, len(tt.want)-60):])
			}
		})
	}
}

func TestCountMachinesInMessage(t *testing.T) {
	for _, tt := range []struct {
		name string
		msg  string
		want int
	}{
		{"no groups", "hello world", 0},
		{"empty groups", "x [] y [ ]", 0},
		{"single group", "failed [a]", 1},
		{"multiple groups", "x [a, b] y [c, d, e]", 5},
		{"parenthesized entries with commas", "[m1 (10s old, Error), m2 (10s old, Error)]", 2},
		{"unclosed group", "x [a, b, c", 3},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := countMachinesInMessage(tt.msg); got != tt.want {
				t.Fatalf("countMachinesInMessage(%q) = %d, want %d", tt.msg, got, tt.want)
			}
		})
	}
}
