package xai

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/udit19199/relay/internal/misc"
	coreauth "github.com/udit19199/relay/internal/service/auth"
)

func CredentialFileName(email, subject string) string {
	cleanEmail := strings.TrimSpace(email)
	if cleanEmail != "" {
		normalizedEmail := strings.ToLower(cleanEmail)
		sanitized := sanitizeFileSegment(normalizedEmail)
		if sanitized == "" {
			sanitized = "account"
		}
		if len(sanitized) > 120 {
			sanitized = sanitized[:120]
		}
		digest := sha256.Sum256([]byte("email\x00" + normalizedEmail))
		return fmt.Sprintf("xai-%s-%s.json", sanitized, hex.EncodeToString(digest[:8]))
	}
	cleanSubject := strings.TrimSpace(subject)
	if cleanSubject != "" {
		sanitized := sanitizeFileSegment(cleanSubject)
		if sanitized == "" {
			sanitized = "account"
		}
		if len(sanitized) > 120 {
			sanitized = sanitized[:120]
		}
		digest := sha256.Sum256([]byte("subject\x00" + cleanSubject))
		return fmt.Sprintf("xai-%s-%s.json", sanitized, hex.EncodeToString(digest[:8]))
	}
	return fmt.Sprintf("xai-%d.json", time.Now().UnixMilli())
}

func sanitizeFileSegment(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	var b strings.Builder
	for _, r := range value {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r)
		case r >= 'A' && r <= 'Z':
			b.WriteRune(r)
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r == '@' || r == '.' || r == '_' || r == '-':
			b.WriteRune(r)
		default:
			b.WriteRune('-')
		}
	}
	return strings.Trim(b.String(), "-")
}

func legacyCredentialFileName(email, subject string) string {
	if sanitized := sanitizeFileSegment(email); sanitized != "" {
		return fmt.Sprintf("xai-%s.json", sanitized)
	}
	if sanitized := sanitizeFileSegment(subject); sanitized != "" {
		return fmt.Sprintf("xai-%s.json", sanitized)
	}
	return ""
}

func FindMatchingLegacyCredential(ctx context.Context, store coreauth.Store, target *coreauth.Auth) (*coreauth.Auth, error) {
	if store == nil || !isHashedCredentialTarget(target) {
		return nil, nil
	}

	records, errList := store.List(ctx)
	if errList != nil {
		if errors.Is(errList, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("list xAI credentials for legacy migration: %w", errList)
	}

	targetEmail := misc.MetadataString(target.Metadata, "email")
	targetSubject := misc.MetadataString(target.Metadata, "sub")
	targetFileName := strings.TrimSpace(target.FileName)
	if targetFileName == "" {
		targetFileName = strings.TrimSpace(target.ID)
	}
	targetBaseName := filepath.Base(targetFileName)

	for _, candidate := range records {
		if candidate == nil || !strings.EqualFold(strings.TrimSpace(candidate.Provider), "xai") {
			continue
		}
		if !identityMatches(targetEmail, targetSubject, candidate) {
			continue
		}
		candidateFileName := strings.TrimSpace(candidate.FileName)
		if candidateFileName == "" {
			candidateFileName = strings.TrimSpace(candidate.ID)
		}
		candidateBaseName := filepath.Base(candidateFileName)
		if candidateBaseName != candidateFileName {
			continue
		}
		if strings.EqualFold(candidateBaseName, targetBaseName) {
			continue
		}
		candidateEmail := misc.MetadataString(candidate.Metadata, "email")
		candidateSubject := misc.MetadataString(candidate.Metadata, "sub")
		if isRecognizedPredecessor(candidateBaseName, candidateEmail, candidateSubject) {
			return candidate, nil
		}
	}

	return nil, nil
}

func isRecognizedPredecessor(baseName, email, subject string) bool {
	if email == "" && subject == "" {
		return false
	}
	if strings.EqualFold(baseName, CredentialFileName(email, subject)) {
		return true
	}
	if email != "" && strings.EqualFold(baseName, CredentialFileName(email, "")) {
		return true
	}
	if subject != "" && strings.EqualFold(baseName, CredentialFileName("", subject)) {
		return true
	}
	if legacyName := legacyCredentialFileName(email, subject); legacyName != "" && strings.EqualFold(baseName, legacyName) {
		return true
	}
	if subject != "" {
		if legacyName := legacyCredentialFileName("", subject); legacyName != "" && strings.EqualFold(baseName, legacyName) {
			return true
		}
	}
	return false
}

func isHashedCredentialTarget(target *coreauth.Auth) bool {
	if target == nil || !strings.EqualFold(strings.TrimSpace(target.Provider), "xai") {
		return false
	}
	email := misc.MetadataString(target.Metadata, "email")
	subject := misc.MetadataString(target.Metadata, "sub")
	if email == "" && subject == "" {
		return false
	}
	targetFileName := strings.TrimSpace(target.FileName)
	if targetFileName == "" {
		targetFileName = strings.TrimSpace(target.ID)
	}
	return strings.EqualFold(filepath.Base(targetFileName), CredentialFileName(email, subject))
}

func identityMatches(targetEmail, targetSubject string, candidate *coreauth.Auth) bool {
	candidateEmail := misc.MetadataString(candidate.Metadata, "email")
	candidateSubject := misc.MetadataString(candidate.Metadata, "sub")
	emailMatches := targetEmail != "" && candidateEmail != "" && strings.EqualFold(targetEmail, candidateEmail)
	emailConflicts := targetEmail != "" && candidateEmail != "" && !strings.EqualFold(targetEmail, candidateEmail)
	subjectMatches := targetSubject != "" && candidateSubject != "" && targetSubject == candidateSubject
	subjectConflicts := targetSubject != "" && candidateSubject != "" && targetSubject != candidateSubject
	return (emailMatches || subjectMatches) && !emailConflicts && !subjectConflicts
}
