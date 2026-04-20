package targeting_test

import (
	"testing"

	"github.com/ignat/pumble-cli/internal/core/targeting"
)

func TestParserParseTargetCanonicalInputs(t *testing.T) {
	t.Parallel()

	parser := targeting.Parser{}
	tests := []struct {
		name      string
		input     string
		inputKind string
		kind      targeting.TargetKind
	}{
		{name: "email", input: "Ann@example.com", inputKind: "email", kind: targeting.TargetUser},
		{name: "user id", input: "u_123", inputKind: "userId", kind: targeting.TargetUser},
		{name: "opaque short user id", input: "u_self", inputKind: "userId", kind: targeting.TargetUser},
		{name: "opaque user id", input: "user_owner", inputKind: "userId", kind: targeting.TargetUser},
		{name: "channel id", input: "c_123", inputKind: "channelId", kind: targeting.TargetChannel},
		{name: "opaque channel id", input: "channel_bot", inputKind: "channelId", kind: targeting.TargetChannel},
		{name: "opaque channel id", input: "68e65fd5b94c5e5900e302b5", inputKind: "channelId", kind: targeting.TargetChannel},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			got := parser.ParseTarget(testCase.input)
			if got.Status != targeting.StatusResolved {
				t.Fatalf("ParseTarget() status = %q, want %q", got.Status, targeting.StatusResolved)
			}
			if got.InputKind != testCase.inputKind {
				t.Fatalf("ParseTarget() inputKind = %q, want %q", got.InputKind, testCase.inputKind)
			}
			if got.Selected.Kind != testCase.kind {
				t.Fatalf("ParseTarget() kind = %q, want %q", got.Selected.Kind, testCase.kind)
			}
		})
	}
}

func TestParserParseTargetInvalidPrefixedStringsFallThrough(t *testing.T) {
	t.Parallel()

	parser := targeting.Parser{}
	tests := []string{"c_release", "c_abc123", "abcde", "abcdef", "user", "channel"}
	for _, input := range tests {
		t.Run(input, func(t *testing.T) {
			t.Parallel()

			got := parser.ParseTarget(input)
			if got.Status != targeting.StatusNotFound {
				t.Fatalf("ParseTarget() status = %q, want %q", got.Status, targeting.StatusNotFound)
			}
			if got.InputKind != "" {
				t.Fatalf("ParseTarget() inputKind = %q, want empty", got.InputKind)
			}
		})
	}
}

func TestParserParseMessageReferenceRequiresChannelContext(t *testing.T) {
	t.Parallel()

	parser := targeting.Parser{}
	got := parser.ParseMessageReference("m_1", "", "")
	if got.Status != targeting.StatusInvalid {
		t.Fatalf("ParseMessageReference() status = %q, want %q", got.Status, targeting.StatusInvalid)
	}
}

func TestParserParseMessageReferencePopulatesTypedMessageReference(t *testing.T) {
	t.Parallel()

	parser := targeting.Parser{}
	got := parser.ParseMessageReference("m_1", "c_123", "bot")
	if got.Status != targeting.StatusResolved {
		t.Fatalf("ParseMessageReference() status = %q, want %q", got.Status, targeting.StatusResolved)
	}
	if got.MessageRef == nil {
		t.Fatal("ParseMessageReference() messageRef = nil, want populated reference")
	}
	if got.MessageRef.MessageID != "m_1" {
		t.Fatalf("messageRef.messageId = %q, want %q", got.MessageRef.MessageID, "m_1")
	}
	if got.MessageRef.ChannelID != "c_123" {
		t.Fatalf("messageRef.channelId = %q, want %q", got.MessageRef.ChannelID, "c_123")
	}
	if got.MessageRef.ChannelName != "bot" {
		t.Fatalf("messageRef.channelName = %q, want %q", got.MessageRef.ChannelName, "bot")
	}
	if got.Selected.DisplayLabel != "" || got.Selected.ChannelID != "" {
		t.Fatalf("selected = %#v, want zero-value selected target for message ref path", got.Selected)
	}
}
