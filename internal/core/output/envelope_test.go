package output_test

import (
	"encoding/json"
	"testing"

	coreerrors "github.com/ignat/pumble-cli/internal/core/errors"
	"github.com/ignat/pumble-cli/internal/core/output"
)

func TestSuccessEnvelopeJSONContract(t *testing.T) {
	t.Parallel()

	envelope := output.SuccessEnvelope("message send-channel", output.ModeLive, output.CredentialSourceValue("saved"), nil, map[string]any{
		"preview": false,
	})
	raw, err := output.MarshalJSONBytes(envelope)
	if err != nil {
		t.Fatalf("MarshalJSONBytes() error = %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	if decoded["ok"] != true {
		t.Fatalf("ok = %v, want true", decoded["ok"])
	}
	if decoded["command"] != "message send-channel" {
		t.Fatalf("command = %v, want %q", decoded["command"], "message send-channel")
	}
	if decoded["credentialSource"] != "saved" {
		t.Fatalf("credentialSource = %v, want %q", decoded["credentialSource"], "saved")
	}
	if _, ok := decoded["error"]; ok {
		t.Fatalf("error = %v, want omitted on success", decoded["error"])
	}
}

func TestFailureEnvelopeCarriesStableErrorFields(t *testing.T) {
	t.Parallel()

	err := coreerrors.WithDetails(
		coreerrors.New(coreerrors.CodeTargetAmbiguous, coreerrors.StageResolution, "target input matched multiple aliases"),
		map[string]any{"input": "ann"},
	)

	envelope := output.FailureEnvelope("message send-dm", output.ModePreview, output.CredentialSourceValue("saved"), nil, err)
	if envelope.OK {
		t.Fatal("FailureEnvelope() OK = true, want false")
	}
	if envelope.Error == nil {
		t.Fatal("FailureEnvelope() error = nil, want payload")
	}
	if envelope.Error.Code != string(coreerrors.CodeTargetAmbiguous) {
		t.Fatalf("error.code = %q, want %q", envelope.Error.Code, coreerrors.CodeTargetAmbiguous)
	}
	if envelope.Error.Stage != string(coreerrors.StageResolution) {
		t.Fatalf("error.stage = %q, want %q", envelope.Error.Stage, coreerrors.StageResolution)
	}
}

func TestSuccessEnvelopeKeepsNullCredentialSource(t *testing.T) {
	t.Parallel()

	envelope := output.SuccessEnvelope("user", output.ModeInspect, nil, nil, map[string]any{
		"status": "placeholder",
	})
	raw, err := output.MarshalJSONBytes(envelope)
	if err != nil {
		t.Fatalf("MarshalJSONBytes() error = %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}

	value, ok := decoded["credentialSource"]
	if !ok {
		t.Fatal("credentialSource field missing, want explicit null")
	}
	if value != nil {
		t.Fatalf("credentialSource = %v, want nil", value)
	}
	if _, ok := decoded["error"]; ok {
		t.Fatalf("error = %v, want omitted on success", decoded["error"])
	}
}
