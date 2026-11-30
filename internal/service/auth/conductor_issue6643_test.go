package auth

import (
	"context"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/udit19199/relay/internal/registry"
	coreexecutor "github.com/udit19199/relay/internal/service/executor"
)

type issue6643Result struct {
	err error
}

type issue6643Hook struct {
	onResult func(context.Context, Result)
}

func (*issue6643Hook) OnAuthRegistered(context.Context, *Auth) {}

func (*issue6643Hook) OnAuthUpdated(context.Context, *Auth) {}

func (h *issue6643Hook) OnResult(ctx context.Context, result Result) {
	if h.onResult != nil {
		h.onResult(ctx, result)
	}
}

type issue6643ConcurrentExecutor struct {
	exhausted            atomic.Bool
	dispatched           atomic.Int64
	allDispatched        chan struct{}
	quotaResultRecorded  chan struct{}
	callsAfterExhaustion atomic.Int64
	closeDispatchedOnce  sync.Once
}

const issue6643ConcurrentRequests = 6

func (*issue6643ConcurrentExecutor) Identifier() string { return "antigravity" }

func (e *issue6643ConcurrentExecutor) Execute(ctx context.Context, _ *Auth, req coreexecutor.Request, _ coreexecutor.Options) (coreexecutor.Response, error) {
	if e.exhausted.Load() {
		e.callsAfterExhaustion.Add(1)
		return coreexecutor.Response{}, &Error{Code: "quota_exhausted", Message: "QUOTA_EXHAUSTED: Resets in 140h36m", Retryable: true, HTTPStatus: http.StatusTooManyRequests}
	}
	call := e.dispatched.Add(1)
	if call < issue6643ConcurrentRequests {
		select {
		case <-e.quotaResultRecorded:
			return coreexecutor.Response{Payload: []byte("ok")}, nil
		case <-ctx.Done():
			return coreexecutor.Response{}, ctx.Err()
		}
	}
	e.exhausted.Store(true)
	e.closeDispatchedOnce.Do(func() { close(e.allDispatched) })
	return coreexecutor.Response{}, &Error{Code: "quota_exhausted", Message: "QUOTA_EXHAUSTED: Resets in 140h36m", Retryable: true, HTTPStatus: http.StatusTooManyRequests}
}

func (e *issue6643ConcurrentExecutor) ExecuteStream(context.Context, *Auth, coreexecutor.Request, coreexecutor.Options) (*coreexecutor.StreamResult, error) {
	return nil, &Error{HTTPStatus: http.StatusNotImplemented, Message: "not implemented"}
}

func (*issue6643ConcurrentExecutor) Refresh(_ context.Context, auth *Auth) (*Auth, error) {
	return auth, nil
}

func (*issue6643ConcurrentExecutor) CountTokens(context.Context, *Auth, coreexecutor.Request, coreexecutor.Options) (coreexecutor.Response, error) {
	return coreexecutor.Response{}, &Error{HTTPStatus: http.StatusNotImplemented, Message: "not implemented"}
}

func (*issue6643ConcurrentExecutor) HttpRequest(context.Context, *Auth, *http.Request) (*http.Response, error) {
	return nil, &Error{HTTPStatus: http.StatusNotImplemented, Message: "not implemented"}
}

func issue6643SeqTestAuth(t *testing.T, authID string) *Manager {
	t.Helper()
	manager := NewManager(nil, nil, nil)
	if _, errRegister := manager.Register(WithSkipPersist(context.Background()), &Auth{
		ID:       authID,
		Provider: "antigravity",
		Status:   StatusActive,
	}); errRegister != nil {
		t.Fatalf("Register returned error: %v", errRegister)
	}
	return manager
}

func issue6643QuotaFailure(authID, model string, seq uint64) Result {
	return Result{
		AuthID:       authID,
		Provider:     "antigravity",
		Model:        model,
		Success:      false,
		ExecutionSeq: seq,
		Error:        &Error{Code: "quota_exhausted", Message: "QUOTA_EXHAUSTED", Retryable: true, HTTPStatus: http.StatusTooManyRequests},
	}
}

func issue6643ModelState(t *testing.T, manager *Manager, authID, model string) *ModelState {
	t.Helper()
	updated, ok := manager.GetByID(authID)
	if !ok || updated == nil || updated.ModelStates[model] == nil {
		t.Fatalf("expected model state for %q", model)
	}
	return updated.ModelStates[model]
}

func TestManager_Issue6643_SuccessDispatchedAfterCooldownClearsIt(t *testing.T) {
	const (
		authID = "issue6643-after-auth"
		model  = "gemini-4-argon-high"
	)
	manager := issue6643SeqTestAuth(t, authID)

	staleSeq := manager.nextExecutionSeq()
	manager.MarkResult(context.Background(), issue6643QuotaFailure(authID, model, manager.nextExecutionSeq()))
	if state := issue6643ModelState(t, manager, authID, model); !state.Quota.Exceeded {
		t.Fatalf("expected quota cooldown after failure, got %+v", state)
	}

	manager.MarkResult(context.Background(), Result{AuthID: authID, Provider: "antigravity", Model: model, Success: true, ExecutionSeq: staleSeq})
	if state := issue6643ModelState(t, manager, authID, model); !state.Unavailable || !state.Quota.Exceeded || !state.NextRetryAfter.After(time.Now()) {
		t.Fatalf("stale success cleared the quota cooldown: state = %+v", state)
	}

	manager.MarkResult(context.Background(), Result{AuthID: authID, Provider: "antigravity", Model: model, Success: true, ExecutionSeq: manager.nextExecutionSeq()})
	if state := issue6643ModelState(t, manager, authID, model); state.Unavailable || state.Quota.Exceeded || !state.NextRetryAfter.IsZero() {
		t.Fatalf("post-cooldown success did not clear the cooldown: state = %+v", state)
	}
}

func TestManager_Issue6643_UnstampedSuccessKeepsLegacyClearBehavior(t *testing.T) {
	const (
		authID = "issue6643-unstamped-auth"
		model  = "gemini-4-argon-high"
	)
	manager := issue6643SeqTestAuth(t, authID)

	manager.MarkResult(context.Background(), issue6643QuotaFailure(authID, model, manager.nextExecutionSeq()))
	if state := issue6643ModelState(t, manager, authID, model); !state.Quota.Exceeded {
		t.Fatalf("expected quota cooldown after failure, got %+v", state)
	}

	manager.MarkResult(context.Background(), Result{AuthID: authID, Provider: "antigravity", Model: model, Success: true})
	if state := issue6643ModelState(t, manager, authID, model); state.Unavailable || state.Quota.Exceeded {
		t.Fatalf("unstamped success should clear the cooldown: state = %+v", state)
	}
}

func TestManager_Issue6643_StaleAuthLevelSuccessKeepsCooldown(t *testing.T) {
	const authID = "issue6643-auth-level-auth"
	manager := issue6643SeqTestAuth(t, authID)

	staleSeq := manager.nextExecutionSeq()
	manager.MarkResult(context.Background(), Result{
		AuthID:       authID,
		Provider:     "antigravity",
		Success:      false,
		ExecutionSeq: manager.nextExecutionSeq(),
		Error:        &Error{Code: "quota_exhausted", Message: "QUOTA_EXHAUSTED", Retryable: true, HTTPStatus: http.StatusTooManyRequests},
	})
	updated, ok := manager.GetByID(authID)
	if !ok || updated == nil || !updated.Quota.Exceeded || !updated.NextRetryAfter.After(time.Now()) {
		t.Fatalf("expected auth-level quota cooldown after failure, got %+v", updated)
	}

	manager.MarkResult(context.Background(), Result{AuthID: authID, Provider: "antigravity", Success: true, ExecutionSeq: staleSeq})
	updated, ok = manager.GetByID(authID)
	if !ok || updated == nil || !updated.Quota.Exceeded || !updated.NextRetryAfter.After(time.Now()) {
		t.Fatalf("stale auth-level success cleared the cooldown: auth = %+v", updated)
	}

	manager.MarkResult(context.Background(), Result{AuthID: authID, Provider: "antigravity", Success: true, ExecutionSeq: manager.nextExecutionSeq()})
	updated, ok = manager.GetByID(authID)
	if !ok || updated == nil || updated.Quota.Exceeded || !updated.NextRetryAfter.IsZero() {
		t.Fatalf("post-cooldown auth-level success did not clear the cooldown: auth = %+v", updated)
	}
}

func TestManager_Issue6643_RestoreKeepsCooldownWatermark(t *testing.T) {
	const (
		authID = "issue6643-restore-auth"
		model  = "gemini-4-argon-high"
	)
	manager := issue6643SeqTestAuth(t, authID)
	store := &recordingCooldownStateStore{}
	manager.SetCooldownStateStore(store)

	staleSeq := manager.nextExecutionSeq()
	manager.MarkResult(context.Background(), issue6643QuotaFailure(authID, model, manager.nextExecutionSeq()))
	before := issue6643ModelState(t, manager, authID, model)
	if !before.Quota.Exceeded {
		t.Fatalf("expected quota cooldown after failure, got %+v", before)
	}
	store.load = store.savedRecords()
	if len(store.load) == 0 {
		t.Fatal("expected the quota cooldown to be persisted for restore")
	}

	if errRestore := manager.RestoreCooldownStates(context.Background()); errRestore != nil {
		t.Fatalf("RestoreCooldownStates returned error: %v", errRestore)
	}

	manager.MarkResult(context.Background(), Result{AuthID: authID, Provider: "antigravity", Model: model, Success: true, ExecutionSeq: staleSeq})
	if state := issue6643ModelState(t, manager, authID, model); !state.Unavailable || !state.Quota.Exceeded || !state.NextRetryAfter.After(time.Now()) {
		t.Fatalf("stale success cleared the cooldown after runtime restore: state = %+v", state)
	}
}

func TestManager_Issue6643_InFlightSuccessesKeepFreshQuotaCooldown(t *testing.T) {

	const (
		authID = "issue6643-auth"
		model  = "gemini-4-argon-high"
	)
	registry.GetGlobalRegistry().RegisterClient(authID, "antigravity", []*registry.ModelInfo{{ID: model}})
	t.Cleanup(func() { registry.GetGlobalRegistry().UnregisterClient(authID) })

	executor := &issue6643ConcurrentExecutor{
		allDispatched:       make(chan struct{}),
		quotaResultRecorded: make(chan struct{}),
	}
	var recordedOnce sync.Once
	hook := &issue6643Hook{onResult: func(_ context.Context, result Result) {
		if !result.Success && result.Error != nil && result.Error.HTTPStatus == http.StatusTooManyRequests {
			recordedOnce.Do(func() { close(executor.quotaResultRecorded) })
		}
	}}
	manager := NewManager(nil, &RoundRobinSelector{}, hook)
	manager.RegisterExecutor(executor)
	if _, errRegister := manager.Register(WithSkipPersist(context.Background()), &Auth{
		ID:       authID,
		Provider: "antigravity",
		Status:   StatusActive,
	}); errRegister != nil {
		t.Fatalf("Register returned error: %v", errRegister)
	}

	execCtx, cancelExec := context.WithCancel(context.Background())
	t.Cleanup(cancelExec)
	results := make(chan issue6643Result, issue6643ConcurrentRequests)
	for i := 0; i < issue6643ConcurrentRequests; i++ {
		go func() {
			_, errExecute := manager.Execute(execCtx, []string{"antigravity"}, coreexecutor.Request{Model: model, Payload: []byte("ping")}, coreexecutor.Options{})
			results <- issue6643Result{err: errExecute}
		}()
	}

	failures := 0
	for i := 0; i < issue6643ConcurrentRequests; i++ {
		select {
		case outcome := <-results:
			if outcome.err != nil {
				failures++
			}
		case <-time.After(30 * time.Second):
			cancelExec()
			t.Fatalf("timed out waiting for concurrent result %d of %d", i+1, issue6643ConcurrentRequests)
		}
	}
	if failures != 1 {
		t.Fatalf("concurrent failures = %d, want 1", failures)
	}
	if got := executor.callsAfterExhaustion.Load(); got != 0 {
		t.Fatalf("upstream calls after quota exhaustion = %d, want 0", got)
	}

	updated, ok := manager.GetByID(authID)
	if !ok || updated == nil {
		t.Fatal("expected auth after concurrent run")
	}
	state := updated.ModelStates[model]
	if state == nil {
		t.Fatalf("expected model state for %q", model)
	}
	if !state.Unavailable || !state.Quota.Exceeded || !state.NextRetryAfter.After(time.Now()) {
		t.Fatalf("quota cooldown was cleared by in-flight successes: state = %+v", state)
	}
	if blocked, _, _ := isAuthBlockedForModel(updated, model, time.Now()); !blocked {
		t.Fatal("exhausted credential is selectable again during its quota cooldown")
	}
}
