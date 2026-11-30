package auth

import (
	"time"
)

const credentialQuotaProbeInterval = 12 * time.Minute

const credentialQuotaProbeLease = 2 * credentialQuotaProbeInterval

const quotaProbeClaimRetries = 2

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
