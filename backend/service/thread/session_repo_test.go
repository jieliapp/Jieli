package thread_test

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/jieliapp/jieli/backend/model"
	"github.com/jieliapp/jieli/backend/service/thread"
)

func TestSessionRepoIsNotReassignedOnReupload(t *testing.T) {
	t.Cleanup(closeModelDB(t))
	if err := model.InitSQLite(filepath.Join(t.TempDir(), "jieli.db")); err != nil {
		t.Fatal(err)
	}
	user := &model.User{Username: "alice", GitHubID: "github-alice", APIKeyHash: "hash", APIKeyPrefix: "prefix"}
	if err := model.UserDB.Save(user); err != nil {
		t.Fatal(err)
	}
	for _, provider := range []string{model.ProviderCodex, model.ProviderClaudeCode} {
		payload := thread.UploadPayload{Provider: provider, RepoURL: "https://private.example/org/private", Thread: json.RawMessage(`{"id":"source-session","messages":[{"role":"user","message_id":"m-1","content":"hello"}]}`)}
		before, err := thread.UploadThreadSnapshot(user, payload)
		if err != nil {
			t.Fatal(err)
		}
		payload.RepoURL = "https://github.com/org/public"
		payload.RepoFromSession = true
		payload.Thread = json.RawMessage(`{"id":"source-session","title":"New message","messages":[{"role":"user","message_id":"m-1","content":"hello"}]}`)
		after, err := thread.UploadThreadSnapshot(user, payload)
		if err != nil {
			t.Fatal(err)
		}
		if after.ID != before.ID || after.Repo != "org/private" || after.RepoURL != "https://private.example/org/private" || after.Title != "New message" {
			t.Fatalf("%s: updated session = %#v", provider, after)
		}
	}
}
