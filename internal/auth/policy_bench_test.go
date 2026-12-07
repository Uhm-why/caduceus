package auth

import (
	"fmt"
	"testing"
	"time"
)

var (
	benchActionSink PolicyAction
	benchAuthSink   *PendingAuth
	benchErrSink    error
)

func BenchmarkPolicy_Evaluate(b *testing.B) {
	// Construct a policy table with 50 rules to test linear pattern scanning.
	var rules []PolicyRule
	for i := 0; i < 50; i++ {
		rules = append(rules, PolicyRule{
			Pattern: fmt.Sprintf("service-%d/*", i),
			Action:  PolicyAllow,
		})
	}
	policy := NewPolicy(PolicyGreylist, rules)

	b.Run("FirstMatch", func(b *testing.B) {
		var a PolicyAction
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			a = policy.Evaluate("service-0/deploy")
		}
		benchActionSink = a
	})

	b.Run("LastMatch", func(b *testing.B) {
		var a PolicyAction
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			a = policy.Evaluate("service-49/restart")
		}
		benchActionSink = a
	})

	b.Run("FallbackDefault", func(b *testing.B) {
		var a PolicyAction
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			a = policy.Evaluate("unmatched/action")
		}
		benchActionSink = a
	})
}

func BenchmarkAuthManager_Lifecycle(b *testing.B) {
	policy := NewDefaultPolicy()

	b.Run("CreatePending", func(b *testing.B) {
		mgr := NewAuthManager(policy, 5*time.Minute)
		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			taskID := fmt.Sprintf("task-create-%d", i)
			p, err := mgr.CreatePending(taskID, "peer.local", "run-build", time.Minute)
			if err != nil {
				b.Fatalf("CreatePending failed: %v", err)
			}
			benchAuthSink = p
		}
	})

	b.Run("VerifyConstantTime", func(b *testing.B) {
		mgr := NewAuthManager(policy, 5*time.Minute)
		taskIDs := make([]string, b.N)
		tokens := make([]string, b.N)
		for i := 0; i < b.N; i++ {
			taskID := fmt.Sprintf("task-verify-%d", i)
			p, err := mgr.CreatePending(taskID, "peer.local", "run-audit", time.Minute)
			if err != nil {
				b.Fatalf("CreatePending setup failed: %v", err)
			}
			taskIDs[i] = taskID
			tokens[i] = p.Token
		}

		b.ReportAllocs()
		b.ResetTimer()
		for i := 0; i < b.N; i++ {
			err := mgr.Verify(taskIDs[i], tokens[i])
			if err != nil {
				b.Fatalf("Verify failed: %v", err)
			}
			benchErrSink = err
		}
	})
}
