package claude

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/udit19199/relay/internal/misc"
	coreauth "github.com/udit19199/relay/internal/service/auth"
)

func CredentialFileName(email, organizationUUID, accountUUID string) string {
	email = strings.TrimSpace(email)
	identity := strings.TrimSpace(organizationUUID)
	if identity == "" {
		identity = strings.TrimSpace(accountUUID)
	}
	if identity == "" {
		return fmt.Sprintf("claude-%s.json", email)
	}

	digest := sha256.Sum256([]byte(identity))
	identityHash := hex.EncodeToString(digest[:])[:8]
	return fmt.Sprintf("claude-%s-%s.json", identityHash, email)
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
		return nil, fmt.Errorf("list Claude credentials for legacy migration: %w", errList)
	}

	targetEmail := misc.MetadataString(target.Metadata, "email")
	targetOrganization := misc.MetadataString(target.Metadata, "organization_uuid")
	targetAccount := misc.MetadataString(target.Metadata, "account_uuid")
	legacyFileName := CredentialFileName(targetEmail, "", "")
	accountFileName := ""
	if targetOrganization != "" && targetAccount != "" {
		accountFileName = CredentialFileName(targetEmail, "", targetAccount)
	}

	for _, candidate := range records {
		if candidate == nil || !strings.EqualFold(strings.TrimSpace(candidate.Provider), "claude") {
			continue
		}
		candidateFileName := strings.TrimSpace(candidate.FileName)
		if candidateFileName == "" {
			candidateFileName = strings.TrimSpace(candidate.ID)
		}
		candidateBaseName := filepath.Base(candidateFileName)
		isEmailLegacy := strings.EqualFold(candidateBaseName, legacyFileName)
		isAccountPredecessor := accountFileName != "" && strings.EqualFold(candidateBaseName, accountFileName)
		if !isEmailLegacy && !isAccountPredecessor {
			continue
		}

		candidateOrganization := misc.MetadataString(candidate.Metadata, "organization_uuid")
		candidateAccount := misc.MetadataString(candidate.Metadata, "account_uuid")
		switch {
		case targetOrganization != "":
			if candidateOrganization != "" && strings.EqualFold(candidateOrganization, targetOrganization) {
				return candidate, nil
			}
			if candidateOrganization == "" && isAccountPredecessor && candidateAccount != "" && strings.EqualFold(candidateAccount, targetAccount) {
				return candidate, nil
			}
		case isEmailLegacy && candidateOrganization == "" && targetAccount != "":
			if candidateAccount != "" && strings.EqualFold(candidateAccount, targetAccount) {
				return candidate, nil
			}
		}
	}

	return nil, nil
}

func isHashedCredentialTarget(target *coreauth.Auth) bool {
	if target == nil || !strings.EqualFold(strings.TrimSpace(target.Provider), "claude") {
		return false
	}
	email := misc.MetadataString(target.Metadata, "email")
	organizationUUID := misc.MetadataString(target.Metadata, "organization_uuid")
	accountUUID := misc.MetadataString(target.Metadata, "account_uuid")
	if email == "" || (organizationUUID == "" && accountUUID == "") {
		return false
	}
	targetFileName := strings.TrimSpace(target.FileName)
	if targetFileName == "" {
		targetFileName = strings.TrimSpace(target.ID)
	}
	return strings.EqualFold(filepath.Base(targetFileName), CredentialFileName(email, organizationUUID, accountUUID))
}
