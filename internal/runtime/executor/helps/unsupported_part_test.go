package helps

import (
	"context"
	"testing"

	"github.com/MoeForge/moego/ojson"
	"github.com/udit19199/relay/internal/clienterror"
	translatorreg "github.com/udit19199/relay/internal/translator/registry"
)

func TestClaudeContainerUploadReturns400(t *testing.T) {
	payload := []byte(`{"messages":[{"role":"user","content":[{"type":"container_upload","file_id":"file-example"}]}]}`)
	for _, to := range []translatorreg.Format{translatorreg.FormatOpenAI, translatorreg.FormatCodex, translatorreg.FormatInteractions} {
		for _, compat := range []bool{false, true} {
			_, single := TranslateRequestReturningError(context.Background(), nil, nil, translatorreg.FormatClaude, to, "m", payload, false, compat)
			_, _, pair := TranslateRequestPairReturningError(context.Background(), nil, nil, translatorreg.FormatClaude, to, "m", payload, payload, false, compat)
			for name, err := range map[string]error{"single": single, "pair": pair} {
				if err == nil || err.Error() != "unsupported content part: container_upload" || clienterror.HTTPStatusFromError(err) != 400 {
					t.Errorf("to=%s compat=%v %s: err = %v, want a 400 naming container_upload", to, compat, name, err)
				}
			}
		}
	}
}

func TestByteWrappersKeepAJSONBodyForAnUnsendableFile(t *testing.T) {
	payload := []byte(`{"model":"m","messages":[{"role":"user","content":[{"type":"container_upload","file_id":"file-absent"}]}]}`)
	for _, to := range []translatorreg.Format{translatorreg.FormatOpenAI, translatorreg.FormatCodex, translatorreg.FormatInteractions} {
		for _, compat := range []bool{false, true} {
			original, working := TranslateRequestPairWithAPIKeyModelCompatibility(context.Background(), nil, nil, translatorreg.FormatClaude, to, "m", payload, payload, false, compat)
			for _, body := range [][]byte{original, working} {
				if !ojson.ValidBytes(body) || len(body) < 2 {
					t.Fatalf("to=%s compat=%v: body = %q", to, compat, body)
				}
			}
			if _, _, err := TranslateRequestPairReturningError(context.Background(), nil, nil, translatorreg.FormatClaude, to, "m", payload, payload, false, compat); err == nil {
				t.Fatalf("to=%s compat=%v: the checked variant lost the error", to, compat)
			}
		}
	}
}
