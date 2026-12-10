package memory

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/jieliapp/jieli/backend/model"
)

func TestSiblingMemoriesSelectsOnlyLinkMetadataWithoutBodies(t *testing.T) {
	if err := model.InitSQLite(filepath.Join(t.TempDir(), "jieli.db")); err != nil {
		t.Fatalf("init sqlite: %v", err)
	}
	t.Cleanup(func() {
		if err := model.CloseDB(); err != nil {
			t.Fatalf("close sqlite: %v", err)
		}
	})

	alice := &model.User{Username: "alice", GitHubID: "gh-alice", APIKeyHash: "hash-alice", APIKeyPrefix: "jieli_alice"}
	if err := model.UserDB.Save(alice); err != nil {
		t.Fatalf("save alice: %v", err)
	}

	largeBody := "# Ports\n\n" + strings.Repeat("port-18080 ", 5000)
	topic, err := UpsertMemory(alice, UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "src-1",
		RelativePath: "ports.md",
		Kind:         model.MemoryKindTopic,
		Title:        "Ports",
		Content:      largeBody,
	})
	if err != nil {
		t.Fatalf("upsert topic: %v", err)
	}

	deletedTopic, err := UpsertMemory(alice, UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "src-1",
		RelativePath: "removed.md",
		Kind:         model.MemoryKindTopic,
		Title:        "Removed",
		Content:      "# Removed\n\nShould be excluded.",
	})
	if err != nil {
		t.Fatalf("upsert deleted topic: %v", err)
	}
	deletedTopic.Memory.Deleted = true
	if err := model.MemoryDB.Save(deletedTopic.Memory); err != nil {
		t.Fatalf("mark deleted: %v", err)
	}

	indexRes, err := UpsertMemory(alice, UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "src-1",
		RelativePath: "MEMORY.md",
		Kind:         model.MemoryKindIndex,
		Title:        "Memory Index",
		Content:      "- [Ports](ports.md)\n- [Removed](removed.md)\n",
	})
	if err != nil {
		t.Fatalf("upsert index: %v", err)
	}

	siblings, err := siblingMemories(indexRes.Memory)
	if err != nil {
		t.Fatalf("siblingMemories: %v", err)
	}
	if len(siblings) != 2 {
		t.Fatalf("expected 2 non-deleted siblings (topic + index), got %d", len(siblings))
	}

	foundTopic := false
	for _, s := range siblings {
		if s.Content != "" {
			t.Fatalf("expected sibling %q Content to be empty, got %d bytes", s.RelativePath, len(s.Content))
		}
		if s.SearchText != "" {
			t.Fatalf("expected sibling %q SearchText to be empty, got %d bytes", s.RelativePath, len(s.SearchText))
		}
		if s.RelativePath == "removed.md" {
			t.Fatalf("expected deleted sibling removed.md to be excluded")
		}
		if s.RelativePath == "ports.md" {
			foundTopic = true
			if s.PublicID != topic.Memory.PublicID || s.Title != "Ports" {
				t.Fatalf("unexpected topic metadata: %+v", s)
			}
		}
	}
	if !foundTopic {
		t.Fatalf("expected ports.md sibling to be returned")
	}
}
