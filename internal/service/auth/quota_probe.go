package auth

import (
	"time"
)

// credentialQuotaProbeInterval is how often a Claude credential held by
// a credential-wide quota cooldown may carry one real request. The request is
// the only way Relay learns that Anthropic reset the quota before the
// advertised deadline, because Claude has no active quota provider.
const credentialQuotaProbeInterval = 12 * time.Minute

// credentialQuotaProbeLease bounds how long one admitted probe blocks the next
// one when its result never arrives. Probing must recover on its own; a lost
// stream cannot leave the credential unprobeable for the whole cooldown.
const credentialQuotaProbeLease = 2 * credentialQuotaProbeInterval

// quotaProbeClaimRetries bounds how many extra picks a request performs when a
// concurrent request claims the same probe first.
const quotaProbeClaimRetries = 2

// credentialQuotaProbeDue reports whether auth may carry one probe request at
// now. Only Claude credentials are probed: Codex and Devin already refresh
// their own quota state.
func credentialQuotaProbeDue(auth *Auth, now time.Time) bool {
	if !authProviderIs(auth, "claude") {
		return false
	}
	quota := auth.Quota
	if !quota.Exceeded || quota.Reason != "credential_quota" || !quota.NextRecoverAt.After(now) {
		return false
	}
	if quota.ProbeAfter.IsZero() || now.Before(quota.ProbeAfter) {
		return false
	}
	return !quota.ProbeLeaseUntil.After(now)
}

// stampCredentialQuotaProbe restarts the probe clock for a credential that is
// still under a credential-wide quota block. It is called whenever that block
// is recorded or restored, so the first probe waits one full interval.
func stampCredentialQuotaProbe(auth *Auth, now time.Time) {
	if !authProviderIs(auth, "claude") {
		return
	}
	if !auth.Quota.Exceeded || auth.Quota.Reason != "credential_quota" {
		return
	}
	auth.Quota.ProbeAfter = now.Add(credentialQuotaProbeInterval)
	auth.Quota.ProbeLeaseUntil = time.Time{}
}

// claimCredentialQuotaProbe admits the selected auth as the single probe for
// its credential and returns retry=true when another request claimed it first.
// Claiming updates the canonical auth under the manager lock and withdraws the
// credential from the scheduler so concurrent picks stop offering it.
func (m *Manager) claimCredentialQuotaProbe(selected *Auth) bool {
	if m == nil || selected == nil {
		return false
	}
	now := time.Now()
	if !credentialQuotaProbeDue(selected, now) {
		return false
	}
	m.mu.Lock()
	current := m.auths[selected.ID]
	if current == nil {
		m.mu.Unlock()
		return false
	}
	if !credentialQuotaProbeDue(current, now) {
		m.mu.Unlock()
		return true
	}
	current.Quota.ProbeAfter = now.Add(credentialQuotaProbeInterval)
	current.Quota.ProbeLeaseUntil = now.Add(credentialQuotaProbeLease)
	snapshot := current.Clone()
	m.mu.Unlock()
	if m.scheduler != nil {
		m.scheduler.upsertAuthResult(snapshot, nil, true)
	}
	return false
}
