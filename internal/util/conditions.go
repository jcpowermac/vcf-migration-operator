package util

import (
	"fmt"
	"strings"
	"unicode/utf8"

	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/tools/events"

	migrationv1alpha1 "github.com/openshift/vcf-migration-operator/api/v1alpha1"
)

const (
	// MaxConditionMessageBytes is the Kubernetes API character limit on condition messages.
	MaxConditionMessageBytes = 32768
	// MaxEventNoteBytes is the Kubernetes API byte limit on event notes.
	MaxEventNoteBytes = 1024
)

// SetCondition is a convenience wrapper around apimeta.SetStatusCondition. It
// reports whether the condition's status, reason, message, or observed
// generation changed, so callers can emit an event only on a transition.
func SetCondition(migration *migrationv1alpha1.VmwareCloudFoundationMigration, conditionType string, status metav1.ConditionStatus, reason, message string) bool {
	return apimeta.SetStatusCondition(&migration.Status.Conditions, metav1.Condition{
		Type:               conditionType,
		Status:             status,
		ObservedGeneration: migration.Generation,
		Reason:             reason,
		Message:            message,
	})
}

// SetReadyRunning marks Ready as progressing and records an event when that
// changes the condition.
func SetReadyRunning(migration *migrationv1alpha1.VmwareCloudFoundationMigration, recorder events.EventRecorder) {
	msg := "Migration is running"
	changed := SetCondition(migration, migrationv1alpha1.ConditionReady, metav1.ConditionFalse, migrationv1alpha1.ReasonProgressing, msg)
	if changed && recorder != nil {
		recorder.Eventf(migration, nil, "Normal", migrationv1alpha1.ReasonProgressing, migrationv1alpha1.ReasonProgressing, "%s", msg)
	}
}

// StatusConditionChanged reports whether two conditions of the same type
// differ in any field this operator writes. It identifies which conditions a
// reconcile actually changed relative to the status it started from.
func StatusConditionChanged(prev, next metav1.Condition) bool {
	return prev.Status != next.Status ||
		prev.Reason != next.Reason ||
		prev.Message != next.Message ||
		prev.ObservedGeneration != next.ObservedGeneration ||
		!prev.LastTransitionTime.Equal(&next.LastTransitionTime)
}

// BoundConditionMessage preserves messages within MaxConditionMessageBytes and
// truncates longer messages with the existing omitted-machine count suffix.
func BoundConditionMessage(msg string) string {
	if len(msg) <= MaxConditionMessageBytes {
		return msg
	}

	totalMachines := countMachinesInMessage(msg)
	const countPrefix = "; ... and "
	const countSuffix = " more machine(s) omitted"
	suffixEst := fmt.Sprintf("%s%d%s", countPrefix, totalMachines, countSuffix)
	maxPrefixLen := MaxConditionMessageBytes - len(suffixEst)
	if maxPrefixLen <= 0 {
		return TruncateToBytes(suffixEst, MaxConditionMessageBytes)
	}

	prefix := TruncateToBytes(msg, maxPrefixLen)
	if lastSemi := strings.LastIndex(prefix, "; "); lastSemi > 0 {
		prefix = prefix[:lastSemi]
	} else if lastComma := strings.LastIndex(prefix, ", "); lastComma > 0 {
		prefix = prefix[:lastComma]
	}

	preservedMachines := countMachinesInMessage(prefix)
	omitted := totalMachines - preservedMachines
	if omitted <= 0 {
		omitted = 1
	}

	suffix := fmt.Sprintf("%s%d%s", countPrefix, omitted, countSuffix)
	if len(prefix)+len(suffix) > MaxConditionMessageBytes {
		prefix = TruncateToBytes(prefix, MaxConditionMessageBytes-len(suffix))
	}

	return prefix + suffix
}

func countMachinesInMessage(msg string) int {
	count := 0
	start := 0
	for {
		open := strings.Index(msg[start:], "[")
		if open == -1 {
			break
		}
		openIdx := start + open + 1
		close := strings.Index(msg[openIdx:], "]")
		if close == -1 {
			count += countMachineEntries(msg[openIdx:])
			break
		}
		closeIdx := openIdx + close
		count += countMachineEntries(msg[openIdx:closeIdx])
		start = closeIdx + 1
	}
	return count
}

func countMachineEntries(s string) int {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	c := strings.Count(s, ")")
	if c > 0 {
		return c
	}
	return strings.Count(s, ",") + 1
}

// TruncateToBytes truncates s to at most maxBytes bytes without splitting a UTF-8 rune.
func TruncateToBytes(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut]
}
