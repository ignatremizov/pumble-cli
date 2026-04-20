package files_test

import (
	"testing"

	"github.com/ignat/pumble-cli/internal/core/files"
)

func TestInspectVisibleReferencesMarksDuplicateWeakReferencesAmbiguous(t *testing.T) {
	t.Parallel()

	references := files.InspectVisibleReferences(nil, []map[string]any{
		{"title": "notes.txt"},
		{"title": "notes.txt"},
	})
	if len(references) != 2 {
		t.Fatalf("InspectVisibleReferences() references = %d, want 2", len(references))
	}
	for index, reference := range references {
		if reference.LocatorState != "ambiguous" {
			t.Fatalf("references[%d].locatorState = %q, want ambiguous", index, reference.LocatorState)
		}
	}
}

func TestInspectVisibleReferencesMarksCaseOnlyWeakNameDifferencesAmbiguous(t *testing.T) {
	t.Parallel()

	references := files.InspectVisibleReferences(nil, []map[string]any{
		{"title": "Notes.txt"},
		{"title": "notes.txt"},
	})
	if len(references) != 2 {
		t.Fatalf("InspectVisibleReferences() references = %d, want 2", len(references))
	}
	for index, reference := range references {
		if reference.LocatorState != "ambiguous" {
			t.Fatalf("references[%d].locatorState = %q, want ambiguous", index, reference.LocatorState)
		}
	}
}

func TestInspectVisibleReferencesKeepsStableLocatorsActionable(t *testing.T) {
	t.Parallel()

	references := files.InspectVisibleReferences([]map[string]any{
		{"id": "f_1", "name": "design.pdf", "path": "https://files.example/design.pdf"},
		{"id": "f_1", "name": "design.pdf", "path": "https://files.example/design.pdf"},
	}, []map[string]any{
		{"title": "notes.txt"},
	})
	if len(references) != 3 {
		t.Fatalf("InspectVisibleReferences() references = %d, want 3", len(references))
	}
	if references[0].LocatorState != "present" || references[1].LocatorState != "present" {
		t.Fatalf("stable locator states = %#v, want present/present", []string{references[0].LocatorState, references[1].LocatorState})
	}
	if references[2].LocatorState != "missing" {
		t.Fatalf("weak unique locator state = %q, want missing", references[2].LocatorState)
	}
}

func TestInspectVisibleReferencesTreatsIDOnlyReferencesAsMissing(t *testing.T) {
	t.Parallel()

	references := files.InspectVisibleReferences([]map[string]any{
		{"id": "f_1", "name": "design.pdf"},
		{"fileId": "f_2", "title": "notes.txt"},
	}, nil)
	if len(references) != 2 {
		t.Fatalf("InspectVisibleReferences() references = %d, want 2", len(references))
	}
	for index, reference := range references {
		if reference.LocatorState != "missing" {
			t.Fatalf("references[%d].locatorState = %q, want missing", index, reference.LocatorState)
		}
	}
}

func TestInspectVisibleReferencesDoesNotMarkDistinctIDOnlyReferencesAmbiguous(t *testing.T) {
	t.Parallel()

	references := files.InspectVisibleReferences([]map[string]any{
		{"id": "f_1", "name": "design.pdf"},
		{"id": "f_2", "name": "design.pdf"},
	}, nil)
	if len(references) != 2 {
		t.Fatalf("InspectVisibleReferences() references = %d, want 2", len(references))
	}
	for index, reference := range references {
		if reference.LocatorState != "missing" {
			t.Fatalf("references[%d].locatorState = %q, want missing", index, reference.LocatorState)
		}
	}
}
