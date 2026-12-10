package search_test

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jieliapp/jieli/backend/model"
	memoryservice "github.com/jieliapp/jieli/backend/service/memory"
	searchservice "github.com/jieliapp/jieli/backend/service/search"
	threadservice "github.com/jieliapp/jieli/backend/service/thread"
)

func setupSearchDB(t *testing.T) (*model.User, *model.User) {
	t.Helper()
	if err := model.InitSQLite(filepath.Join(t.TempDir(), "jieli.db")); err != nil {
		t.Fatalf("init sqlite: %v", err)
	}
	t.Cleanup(func() {
		if err := model.CloseDB(); err != nil {
			t.Fatalf("close sqlite: %v", err)
		}
	})
	alice := &model.User{Username: "alice", GitHubID: "gh-alice", APIKeyHash: "h1", APIKeyPrefix: "jieli_a"}
	bob := &model.User{Username: "bob", GitHubID: "gh-bob", APIKeyHash: "h2", APIKeyPrefix: "jieli_b"}
	if err := model.UserDB.Save(alice); err != nil {
		t.Fatalf("save alice: %v", err)
	}
	if err := model.UserDB.Save(bob); err != nil {
		t.Fatalf("save bob: %v", err)
	}
	return alice, bob
}

func TestExplicitRepoHostConstrainsFindAndRead(t *testing.T) {
	user, _ := setupSearchDB(t)
	for _, host := range []string{"github.com", "git.example.org"} {
		url := "https://" + host + "/org/widget"
		stored, err := memoryservice.UpsertMemory(user, memoryservice.UploadPayload{Provider: model.ProviderCodex, RepoURL: url, SourceID: host, RelativePath: "notes.md", Content: "notes"})
		if err != nil {
			t.Fatal(err)
		}
		_, err = searchservice.Read(user, searchservice.ReadOptions{Target: stored.Memory.PublicID, Repo: "git@github.com:org/widget.git"})
		if host == "github.com" && err != nil || host != "github.com" && !errors.Is(err, searchservice.ErrNotFound) {
			t.Fatalf("read %s: %v", host, err)
		}
	}
	got, err := searchservice.Find(user, searchservice.FindOptions{Query: "repo:org/widget", Repo: "git@github.com:org/widget.git"})
	if err != nil || got.Total != 1 {
		t.Fatalf("find: total=%d err=%v", got.Total, err)
	}
}

func TestUnifiedFindBeyond300ThreadsPaginationAndFilters(t *testing.T) {
	alice, _ := setupSearchDB(t)

	baseMS := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).UnixMilli()
	// Seed 320 threads; thread #0 is the earliest and holds a unique keyword.
	for i := 0; i < 320; i++ {
		title := fmt.Sprintf("Session %03d", i)
		searchText := fmt.Sprintf("session %03d routine work", i)
		repo := "example/widget"
		if i == 0 {
			title = "Ancient Port Discovery"
			searchText = "ancient_unique_marker_42 测试端口 18080"
		} else if i == 319 {
			title = "Recent Port Discussion"
			searchText = "测试端口 latest discussion"
		} else if i%50 == 0 {
			repo = "example/other"
		}
		row := &model.Thread{
			UserID:                 alice.ID,
			Provider:               model.ProviderClaudeCode,
			ProviderThreadID:       fmt.Sprintf("T-thread-%04d", i),
			Title:                  title,
			Visibility:             model.ThreadVisibilityPrivate,
			Repo:                   repo,
			Preview:                title,
			SearchText:             searchText,
			MessageCount:           2,
			UserLastInteractedAtMS: baseMS + int64(i)*1000,
			ProviderUpdatedAt:      time.UnixMilli(baseMS + int64(i)*1000).UTC().Format(time.RFC3339),
		}
		if err := model.ThreadDB.Save(row); err != nil {
			t.Fatalf("save thread %d: %v", i, err)
		}
	}

	// Add a memory matching the shared keyword and an index (excluded from search).
	memTopic, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "dev-1",
		RelativePath: "ports.md",
		Kind:         model.MemoryKindTopic,
		Title:        "Port Convention",
		Content:      "项目测试端口固定为 18080",
	})
	if err != nil {
		t.Fatalf("upsert memory: %v", err)
	}
	if _, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "dev-1",
		RelativePath: "MEMORY.md",
		Kind:         model.MemoryKindIndex,
		Content:      "- [Port Convention](ports.md) 测试端口",
	}); err != nil {
		t.Fatalf("upsert index: %v", err)
	}

	// Early unique hit beyond 300 threads must be found by both unified Find and FindThreads.
	earlyRes, err := searchservice.Find(alice, searchservice.FindOptions{
		Query: "ancient_unique_marker_42",
		Repo:  "example/widget",
	})
	if err != nil {
		t.Fatalf("unified find early hit: %v", err)
	}
	if earlyRes.Total != 1 || len(earlyRes.Items) != 1 || earlyRes.Items[0].ID != "T-thread-0000" {
		t.Fatalf("expected early thread T-thread-0000 beyond 300 rows, got %+v", earlyRes)
	}

	legacyEarly, err := threadservice.FindThreads(alice, threadservice.FindOptions{Query: "ancient_unique_marker_42"})
	if err != nil {
		t.Fatalf("FindThreads early hit: %v", err)
	}
	if len(legacyEarly.Threads) != 1 || legacyEarly.Threads[0].ID != "T-thread-0000" {
		t.Fatalf("expected FindThreads to also find early hit beyond 300 rows, got %+v", legacyEarly)
	}

	// Shared keyword matches both memory and threads (excluding MEMORY.md index).
	mixed, err := searchservice.Find(alice, searchservice.FindOptions{
		Query:    "测试端口",
		Repo:     "example/widget",
		Page:     1,
		PageSize: 2,
	})
	if err != nil {
		t.Fatalf("mixed find page 1: %v", err)
	}
	if mixed.Total != 3 || len(mixed.Items) != 2 || !mixed.HasMore {
		t.Fatalf("expected 3 total hits across memory+threads, page 1 len 2, got %+v", mixed)
	}
	page2, err := searchservice.Find(alice, searchservice.FindOptions{
		Query:    "测试端口",
		Repo:     "example/widget",
		Page:     2,
		PageSize: 2,
	})
	if err != nil {
		t.Fatalf("mixed find page 2: %v", err)
	}
	if len(page2.Items) != 1 || page2.HasMore {
		t.Fatalf("expected page 2 len 1 has_more=false, got %+v", page2)
	}
	seen := map[string]bool{}
	for _, item := range append(mixed.Items, page2.Items...) {
		key := item.Type + ":" + item.ID
		if seen[key] {
			t.Fatalf("duplicate item across pages: %s", key)
		}
		seen[key] = true
	}
	if !seen["memory:"+memTopic.Memory.PublicID] || !seen["thread:T-thread-0319"] || !seen["thread:T-thread-0000"] {
		t.Fatalf("unexpected combined results: %+v", seen)
	}

	// --type memory filters strictly to memories.
	memOnly, err := searchservice.Find(alice, searchservice.FindOptions{
		Query: "测试端口",
		Repo:  "example/widget",
		Type:  searchservice.ResourceTypeMemory,
	})
	if err != nil {
		t.Fatalf("memory only find: %v", err)
	}
	if memOnly.Total != 1 || len(memOnly.Items) != 1 || memOnly.Items[0].Type != "memory" || memOnly.Items[0].URL != "/memories/"+memTopic.Memory.PublicID {
		t.Fatalf("unexpected memory-only result: %+v", memOnly)
	}
}

func TestUnifiedReadAmbiguityRepoConstraintAndIsolation(t *testing.T) {
	alice, bob := setupSearchDB(t)

	memRes, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "dev-1",
		RelativePath: "rules.md",
		Kind:         model.MemoryKindTopic,
		Title:        "Rules",
		Content:      "Memory body content",
	})
	if err != nil {
		t.Fatalf("upsert memory: %v", err)
	}

	// Create a thread with the exact same T-... ID to test bare-ID ambiguity.
	sameID := memRes.Memory.PublicID
	threadRow := &model.Thread{
		UserID:           alice.ID,
		Provider:         model.ProviderClaudeCode,
		ProviderThreadID: sameID,
		Title:            "Colliding Thread",
		Visibility:       model.ThreadVisibilityPrivate,
		Repo:             "example/widget",
		SearchText:       "thread body",
		MessageCount:     1,
	}
	if err := model.ThreadDB.Save(threadRow); err != nil {
		t.Fatalf("save colliding thread: %v", err)
	}

	// Bare ID collision must fail with ErrAmbiguousID rather than guessing.
	if _, err := searchservice.Read(alice, searchservice.ReadOptions{Target: sameID}); !errors.Is(err, searchservice.ErrAmbiguousID) {
		t.Fatalf("expected ErrAmbiguousID for colliding bare id, got %v", err)
	}

	// Full route path resolves unambiguously.
	memRead, err := searchservice.Read(alice, searchservice.ReadOptions{
		Target: "https://jieli.app/memories/" + sameID,
		Repo:   "example/widget",
	})
	if err != nil {
		t.Fatalf("read memory by URL: %v", err)
	}
	if memRead.Type != "memory" || !strings.Contains(memRead.Markdown, "Memory body content") {
		t.Fatalf("unexpected memory read result: %+v", memRead)
	}

	threadRead, err := searchservice.Read(alice, searchservice.ReadOptions{
		Target: "/threads/" + sameID,
		Repo:   "example/widget",
	})
	if err != nil {
		t.Fatalf("read thread by route: %v", err)
	}
	if threadRead.Type != "thread" || !strings.Contains(threadRead.Markdown, "Colliding Thread") {
		t.Fatalf("unexpected thread read result: %+v", threadRead)
	}

	// Repo mismatch must fail without leaking content.
	if _, err := searchservice.Read(alice, searchservice.ReadOptions{
		Target: "/memories/" + sameID,
		Repo:   "example/wrong",
	}); !errors.Is(err, searchservice.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for repo mismatch on memory, got %v", err)
	}
	if _, err := searchservice.Read(alice, searchservice.ReadOptions{
		Target: "/threads/" + sameID,
		Repo:   "example/wrong",
	}); !errors.Is(err, searchservice.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for repo mismatch on thread, got %v", err)
	}

	// Other user cannot read private memory or private thread.
	if _, err := searchservice.Read(bob, searchservice.ReadOptions{Target: "/memories/" + sameID}); !errors.Is(err, searchservice.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for bob reading alice memory, got %v", err)
	}
}

func TestSearchReviewRegressionsUnicodeSnippetAndRepoScopedAmbiguity(t *testing.T) {
	alice, _ := setupSearchDB(t)

	// Unicode case-folding length expansion ('İ' U+0130 -> "i\u0307") must not panic.
	mem, err := memoryservice.UpsertMemory(alice, memoryservice.UploadPayload{
		Provider:     model.ProviderClaudeCode,
		Repo:         "example/widget",
		SourceID:     "dev-u",
		RelativePath: "unicode.md",
		Kind:         model.MemoryKindTopic,
		Title:        "İstanbul Notes",
		Content:      "İİİİİİİİİİİİİİİİİİİİ match_target_end",
	})
	if err != nil {
		t.Fatalf("upsert unicode memory: %v", err)
	}
	found, err := searchservice.Find(alice, searchservice.FindOptions{Query: "match_target_end"})
	if err != nil {
		t.Fatalf("find unicode: %v", err)
	}
	if found.Total != 1 || !strings.Contains(found.Items[0].Snippet, "match_target_end") {
		t.Fatalf("unexpected unicode find result: %+v", found)
	}

	// Colliding bare ID with --repo for wrong repo must return ErrNotFound (not 409 leak).
	sameID := mem.Memory.PublicID
	if err := model.ThreadDB.Save(&model.Thread{
		UserID:            alice.ID,
		Provider:          model.ProviderClaudeCode,
		ProviderThreadID:  sameID,
		Title:             "Other Repo Colliding Thread",
		Visibility:        model.ThreadVisibilityPrivate,
		Repo:              "example/other",
		SearchText:        "other",
		MessageCount:      1,
		ProviderUpdatedAt: "2026-11-26T12:00:00Z",
	}); err != nil {
		t.Fatalf("save thread: %v", err)
	}

	if _, err := searchservice.Read(alice, searchservice.ReadOptions{
		Target: sameID,
		Repo:   "example/unrelated",
	}); !errors.Is(err, searchservice.ErrNotFound) {
		t.Fatalf("expected ErrNotFound for wrong repo on colliding bare ID, got %v", err)
	}

	// When --repo uniquely selects the memory, bare ID resolves without ambiguity.
	res, err := searchservice.Read(alice, searchservice.ReadOptions{
		Target: sameID,
		Repo:   "example/widget",
	})
	if err != nil || res.Type != "memory" {
		t.Fatalf("expected repo-constrained bare ID to resolve uniquely to memory, got res=%+v err=%v", res, err)
	}
}
