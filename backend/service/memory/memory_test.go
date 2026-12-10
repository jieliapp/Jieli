package memory_test

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jieliapp/jieli/backend/model"
	memoryservice "github.com/jieliapp/jieli/backend/service/memory"
)

func setupMemoryDB(t *testing.T) (*model.User, *model.User) {
	t.Helper()
	if err := model.InitSQLite(filepath.Join(t.TempDir(), "jieli.db")); err != nil {
		t.Fatalf("init sqlite: %v", err)
	}
	t.Cleanup(func() {
		if err := model.CloseDB(); err != nil {
			t.Fatalf("close sqlite: %v", err)
		}
	})
	alice := &model.User{Username: "alice", GitHubID: "gh-alice", APIKeyHash: "hash-alice", APIKeyPrefix: "jieli_alice"}
	bob := &model.User{Username: "bob", GitHubID: "gh-bob", APIKeyHash: "hash-bob", APIKeyPrefix: "jieli_bob"}
	if err := model.UserDB.Save(alice); err != nil {
		t.Fatalf("save alice: %v", err)
	}
	if err := model.UserDB.Save(bob); err != nil {
		t.Fatalf("save bob: %v", err)
	}
	return alice, bob
}

func TestUpsertMemoryIdempotencyStableURLAndNoSortBump(t *testing.T) {
	alice, _ := setupMemoryDB(t)

	first, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		RepoURL:      "git@github.com:example/widget.git",
		SourceID:     "device-a-root-1",
		RelativePath: "testing.md",
		Kind:         model.MemoryKindTopic,
		Title:        "Test port convention",
		Summary:      "Use port 18080 for local integration tests.",
		Content:      "# Test port convention\n\nUse port 18080. Never embed sk-ant-secret12345678901234567890.",
	})
	if err != nil {
		t.Fatalf("first upsert: %v", err)
	}
	if !first.Created || first.Unchanged {
		t.Fatalf("expected Created=true Unchanged=false, got %+v", first)
	}
	if !strings.HasPrefix(first.Memory.PublicID, "T-") {
		t.Fatalf("expected T-<uuid> public id, got %q", first.Memory.PublicID)
	}
	if strings.Contains(first.Memory.Content, "sk-ant-secret") {
		t.Fatalf("expected secret redaction in stored content, got %q", first.Memory.Content)
	}
	originalUpdatedAt := first.Memory.ContentUpdatedAtMS

	time.Sleep(15 * time.Millisecond)

	// Identical content must not create a duplicate or bump content_updated_at.
	replay, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		RepoURL:      "https://github.com/example/widget.git",
		SourceID:     "device-a-root-1",
		RelativePath: "./testing.md",
		Kind:         model.MemoryKindTopic,
		Title:        "Test port convention",
		Summary:      "Use port 18080 for local integration tests.",
		Content:      "# Test port convention\n\nUse port 18080. Never embed sk-ant-secret12345678901234567890.",
	})
	if err != nil {
		t.Fatalf("replay upsert: %v", err)
	}
	if replay.Created || !replay.Unchanged {
		t.Fatalf("expected Created=false Unchanged=true, got %+v", replay)
	}
	if replay.Memory.PublicID != first.Memory.PublicID {
		t.Fatalf("expected stable public id %q, got %q", first.Memory.PublicID, replay.Memory.PublicID)
	}
	if replay.Memory.ContentUpdatedAtMS != originalUpdatedAt {
		t.Fatalf("expected unchanged content_updated_at_ms %d, got %d", originalUpdatedAt, replay.Memory.ContentUpdatedAtMS)
	}

	// Updating content keeps the exact same PublicID and updates ContentUpdatedAtMS.
	updated, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:          model.ProviderClaudeCode,
		Repo:              "example/widget",
		SourceID:          "device-a-root-1",
		RelativePath:      "testing.md",
		Kind:              model.MemoryKindTopic,
		Content:           "# Test port convention\n\nUpdated: use port 19090.",
		SourceUpdatedAtMS: 2000,
	})
	if err != nil {
		t.Fatalf("update upsert: %v", err)
	}
	if updated.Created || updated.Unchanged {
		t.Fatalf("expected update to persist new content, got %+v", updated)
	}
	if updated.Memory.PublicID != first.Memory.PublicID {
		t.Fatalf("expected stable public id %q after content update, got %q", first.Memory.PublicID, updated.Memory.PublicID)
	}
	if updated.Memory.ContentUpdatedAtMS <= originalUpdatedAt {
		t.Fatalf("expected updated timestamp > %d, got %d", originalUpdatedAt, updated.Memory.ContentUpdatedAtMS)
	}

	// Stale source_updated_at_ms must not overwrite newer content.
	stale, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:          model.ProviderClaudeCode,
		Repo:              "example/widget",
		SourceID:          "device-a-root-1",
		RelativePath:      "testing.md",
		Kind:              model.MemoryKindTopic,
		Content:           "# Stale older version\n\nUse port 17070.",
		SourceUpdatedAtMS: 1000,
	})
	if err != nil {
		t.Fatalf("stale upsert: %v", err)
	}
	if !stale.StaleIgnored {
		t.Fatalf("expected stale write to be ignored, got %+v", stale)
	}
	detail, err := memoryservice.GetMemoryDetail(alice, first.Memory.PublicID, "")
	if err != nil {
		t.Fatalf("get detail: %v", err)
	}
	if !strings.Contains(detail.Content, "19090") {
		t.Fatalf("expected newer content preserved, got %q", detail.Content)
	}
}

func TestIndexLinkResolutionEarlyArrivalAndDefaultListExclusion(t *testing.T) {
	alice, _ := setupMemoryDB(t)

	// Index arrives before topic file.
	indexRes, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "dev-1",
		RelativePath: "MEMORY.md",
		Kind:         model.MemoryKindIndex,
		Content:      "# Memory Index\n\n- [Testing Notes](./testing.md)\n- [Outside Secret](../secret.md)\n- [Abs Path](/etc/passwd)\n",
	})
	if err != nil {
		t.Fatalf("upsert index: %v", err)
	}

	earlyDetail, err := memoryservice.GetMemoryDetail(alice, indexRes.Memory.PublicID, "")
	if err != nil {
		t.Fatalf("get early index: %v", err)
	}
	if !strings.Contains(earlyDetail.Content, "- Testing Notes") {
		t.Fatalf("expected unresolved relative link preserved as plain text, got %q", earlyDetail.Content)
	}
	if strings.Contains(earlyDetail.Content, "../secret.md") || strings.Contains(earlyDetail.Content, "/etc/passwd") {
		t.Fatalf("expected escaping links stripped, got %q", earlyDetail.Content)
	}

	// Now topic arrives.
	topicRes, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "dev-1",
		RelativePath: "testing.md",
		Kind:         model.MemoryKindTopic,
		Content:      "# Testing Notes\n\nAlways run go test.",
	})
	if err != nil {
		t.Fatalf("upsert topic: %v", err)
	}

	resolvedDetail, err := memoryservice.GetMemoryDetail(alice, indexRes.Memory.PublicID, "")
	if err != nil {
		t.Fatalf("get resolved index: %v", err)
	}
	wantLink := "[Testing Notes](/memories/" + topicRes.Memory.PublicID + ")"
	if !strings.Contains(resolvedDetail.Content, wantLink) {
		t.Fatalf("expected index link %q, got %q", wantLink, resolvedDetail.Content)
	}
	if len(resolvedDetail.ResolvedLinks) != 1 || resolvedDetail.ResolvedLinks[0].PublicID != topicRes.Memory.PublicID {
		t.Fatalf("expected 1 resolved link, got %+v", resolvedDetail.ResolvedLinks)
	}

	// Default list shows only the single topic, while exposing index separately.
	listRes, err := memoryservice.ListMemories(alice, memoryservice.ListOptions{Repo: "example/widget"})
	if err != nil {
		t.Fatalf("list memories: %v", err)
	}
	if listRes.Total != 1 || len(listRes.Memories) != 1 || listRes.Memories[0].PublicID != topicRes.Memory.PublicID {
		t.Fatalf("expected only 1 topic in default list, got %+v", listRes)
	}
	if len(listRes.Indexes) != 1 || listRes.Indexes[0].PublicID != indexRes.Memory.PublicID {
		t.Fatalf("expected 1 index entry in Indexes, got %+v", listRes.Indexes)
	}
}

func TestMemoryIsolationByOwnerDeviceAndRepoConstraint(t *testing.T) {
	alice, bob := setupMemoryDB(t)

	devA, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		RepoURL:      "https://github.com/example/widget",
		SourceID:     "device-a",
		RelativePath: "notes.md",
		Kind:         model.MemoryKindTopic,
		Content:      "Device A notes",
	})
	if err != nil {
		t.Fatalf("device A upsert: %v", err)
	}
	devB, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "device-b",
		RelativePath: "notes.md",
		Kind:         model.MemoryKindTopic,
		Content:      "Device B notes",
	})
	if err != nil {
		t.Fatalf("device B upsert: %v", err)
	}
	if devA.Memory.PublicID == devB.Memory.PublicID {
		t.Fatalf("expected different devices with same filename to stay isolated, got same id %q", devA.Memory.PublicID)
	}

	// Bob cannot read Alice's private memory.
	if _, err := memoryservice.GetMemoryDetail(bob, devA.Memory.PublicID, ""); !errors.Is(err, memoryservice.ErrMemoryNotFound) {
		t.Fatalf("expected ErrMemoryNotFound for other user, got %v", err)
	}
	// Wrong repo constraint must not leak content.
	if _, err := memoryservice.GetMemoryDetail(alice, devA.Memory.PublicID, "example/other"); !errors.Is(err, memoryservice.ErrMemoryNotFound) {
		t.Fatalf("expected ErrMemoryNotFound for mismatched repo, got %v", err)
	}
	// Matching repo constraint succeeds.
	detail, err := memoryservice.GetMemoryDetail(alice, devA.Memory.PublicID, "https://github.com/example/widget.git")
	if err != nil {
		t.Fatalf("expected matching repo constraint to succeed, got %v", err)
	}
	if detail.Content != "Device A notes" {
		t.Fatalf("unexpected content %q", detail.Content)
	}
}

func TestMemoryValidationAndConcurrentUpserts(t *testing.T) {
	alice, _ := setupMemoryDB(t)

	if _, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "dev-1",
		RelativePath: "../escape.md",
		Content:      "bad",
	}); !errors.Is(err, memoryservice.ErrInvalidPayload) {
		t.Fatalf("expected ErrInvalidPayload for path traversal, got %v", err)
	}
	if _, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "dev-1",
		RelativePath: "empty.md",
		Content:      "   \n\t  ",
	}); !errors.Is(err, memoryservice.ErrEmptyContent) {
		t.Fatalf("expected ErrEmptyContent for empty file, got %v", err)
	}

	var wg sync.WaitGroup
	ids := make([]string, 8)
	errs := make([]error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			res, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
				Provider:          model.ProviderClaudeCode,
				Repo:              "example/widget",
				SourceID:          "dev-concurrent",
				RelativePath:      "shared.md",
				Kind:              model.MemoryKindTopic,
				Content:           "Version " + string(rune('A'+idx)),
				SourceUpdatedAtMS: int64(1000 + idx),
			})
			errs[idx] = err
			if res.Memory != nil {
				ids[idx] = res.Memory.PublicID
			}
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Fatalf("concurrent upsert %d failed: %v", i, err)
		}
		if ids[i] == "" || ids[i] != ids[0] {
			t.Fatalf("expected single stable PublicID across concurrent writes, got %v", ids)
		}
	}
}

func TestMemoryReviewRegressions(t *testing.T) {
	alice, _ := setupMemoryDB(t)

	// Case-insensitive repo logical key deduplication.
	m1, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:               model.ProviderClaudeCode,
		Repo:                   "Example/Widget",
		SourceID:               "dev-ci",
		RelativePath:           "my notes.md",
		Kind:                   model.MemoryKindTopic,
		Content:                "Version 1",
		OriginProviderThreadID: "bad/../inject\n- Evil: true",
	})
	if err != nil {
		t.Fatalf("m1 upsert: %v", err)
	}
	if m1.Memory.OriginProviderThreadID != "" {
		t.Fatalf("expected invalid origin thread id rejected, got %q", m1.Memory.OriginProviderThreadID)
	}
	m2, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "dev-ci",
		RelativePath: "my notes.md",
		Kind:         model.MemoryKindTopic,
		Content:      "Version 2",
	})
	if err != nil {
		t.Fatalf("m2 upsert: %v", err)
	}
	if m1.Memory.PublicID != m2.Memory.PublicID {
		t.Fatalf("expected case-insensitive repo match to reuse PublicID %q, got %q", m1.Memory.PublicID, m2.Memory.PublicID)
	}

	// URL-encoded relative link resolves; traversal internal link stripped.
	idxRes, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "dev-ci",
		RelativePath: "MEMORY.md",
		Kind:         model.MemoryKindIndex,
		Content:      "- [Spaced Notes](my%20notes.md)\n- [Traversal](/memories/../web/settings)\n",
	})
	if err != nil {
		t.Fatalf("index upsert: %v", err)
	}
	detail, err := memoryservice.GetMemoryDetail(alice, idxRes.Memory.PublicID, "")
	if err != nil {
		t.Fatalf("get index detail: %v", err)
	}
	if !strings.Contains(detail.Content, "[Spaced Notes](/memories/"+m1.Memory.PublicID+")") {
		t.Fatalf("expected URL-encoded relative link resolved, got %q", detail.Content)
	}
	if strings.Contains(detail.Content, "/memories/../web/settings") {
		t.Fatalf("expected traversal internal link stripped, got %q", detail.Content)
	}

	// Missing origin thread should not emit a guaranteed-404 OriginThreadURL.
	noOrigin, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:               model.ProviderClaudeCode,
		Repo:                   "example/widget",
		SourceID:               "dev-ci",
		RelativePath:           "origin-check.md",
		Kind:                   model.MemoryKindTopic,
		Content:                "Body",
		OriginProviderThreadID: "T-nonexistent-thread",
	})
	if err != nil {
		t.Fatalf("upsert origin-check: %v", err)
	}
	noOriginDetail, err := memoryservice.GetMemoryDetail(alice, noOrigin.Memory.PublicID, "")
	if err != nil {
		t.Fatalf("get origin-check: %v", err)
	}
	if noOriginDetail.OriginThreadURL != "" {
		t.Fatalf("expected empty OriginThreadURL when thread does not exist, got %q", noOriginDetail.OriginThreadURL)
	}
}
