package route_test

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/jieliapp/jieli/backend/api/middleware"
	"github.com/jieliapp/jieli/backend/api/route"
	"github.com/jieliapp/jieli/backend/model"
	authservice "github.com/jieliapp/jieli/backend/service/auth"
)

func TestTranscriptCursorIsBoundToOwnerAndUpload(t *testing.T) {
	t.Cleanup(closeModelDB(t))
	if err := model.InitSQLite(filepath.Join(t.TempDir(), "users.db")); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	route.RegisterWithConfig(router, route.Config{SessionSecret: "reader-test"})
	createUser := func(name string) (*http.Cookie, string) {
		t.Helper()
		user := &model.User{Username: name, GitHubID: name, APIKeyHash: name}
		if err := model.UserDB.Save(user); err != nil {
			t.Fatal(err)
		}
		key, err := authservice.RotateAPIKey(user)
		if err != nil {
			t.Fatal(err)
		}
		cookie, err := middleware.NewSessionCookie(user.ID, "reader-test")
		if err != nil {
			t.Fatal(err)
		}
		uploadThread(t, router, key.Plaintext, "T-collision", name, name, "repo", "reader")
		return &http.Cookie{Name: middleware.SessionCookieName, Value: cookie}, key.Plaintext
	}
	alice, key := createUser("alice")
	bob, _ := createUser("bob")
	read := func(path string, cookie *http.Cookie, status int) []byte {
		t.Helper()
		req := httptest.NewRequest("GET", "/web/api/threads/"+path, nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("%s returned %d want %d", path, rec.Code, status)
		}
		return rec.Body.Bytes()
	}
	var first struct {
		Data struct {
			Thread   struct{ ID int64 }
			Revision string
		}
	}
	if err := json.Unmarshal(read("T-collision/messages", alice, 200), &first); err != nil {
		t.Fatal(err)
	}
	query := "?revision=" + url.QueryEscape(first.Data.Revision)
	if !strings.Contains(string(read("T-collision/messages/0"+query, alice, 200)), "alice") {
		t.Fatal("missing owner's message")
	}
	read(strconv.FormatInt(first.Data.Thread.ID, 10)+"/messages", bob, 404)
	read("T-collision/messages/0"+query, bob, 409)
	uploadThread(t, router, key, "T-collision", "changed", "replacement", "repo", "reader")
	read("T-collision/messages/0"+query, alice, 409)
}

func TestTranscriptPageBudgetAppliesAfterJSONEscaping(t *testing.T) {
	t.Cleanup(closeModelDB(t))
	if err := model.InitSQLite(filepath.Join(t.TempDir(), "budget.db")); err != nil {
		t.Fatal(err)
	}
	stored := &model.Thread{UserID: 1, Provider: "codex", ProviderThreadID: "T-budget", Visibility: "unlisted", MessageCount: 3, LinesAdded: 17}
	if err := model.ThreadDB.Save(stored); err != nil {
		t.Fatal(err)
	}
	for position := range 3 {
		row := &model.ThreadMessage{ThreadID: stored.ID, Position: position}
		row.SetRawJSON(`{"role":"user","content":"` + strings.Repeat("<", 100000) + `"}`)
		if position == 2 {
			row.RawZstd = []byte("unreadable outside page")
		}
		if err := model.ThreadMessageDB.Save(row); err != nil {
			t.Fatal(err)
		}
	}
	router := gin.New()
	route.RegisterWithConfig(router, route.Config{})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/web/api/threads/T-budget/messages", nil))
	if rec.Code != 200 || rec.Body.Len() > 1<<20 {
		t.Fatalf("unexpected HTTP %d, %d bytes", rec.Code, rec.Body.Len())
	}
	var page struct {
		Data struct {
			Thread struct {
				LinesAdded int      `json:"lines_added"`
				Context    *float64 `json:"context_percent"`
			}
			Entries []struct{ Position int }
			Next    *int `json:"next_after"`
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Data.Thread.LinesAdded != 17 || page.Data.Thread.Context != nil || len(page.Data.Entries) != 1 || page.Data.Entries[0].Position != 0 || page.Data.Next == nil || *page.Data.Next != 0 {
		t.Fatal("expected a bounded first page using only stored metadata")
	}
}

func TestPagedTranscriptPreservesSparseOversizeMessagesAndAccess(t *testing.T) {
	t.Cleanup(closeModelDB(t))
	if err := model.InitSQLite(filepath.Join(t.TempDir(), "pages.db")); err != nil {
		t.Fatal(err)
	}
	stored := &model.Thread{UserID: 1, Provider: "codex", ProviderThreadID: "T-pages", Visibility: "unlisted", ShareSlug: "sample", MessageCount: 3}
	if err := model.ThreadDB.Save(stored); err != nil {
		t.Fatal(err)
	}
	large := `{"role":"assistant","content":"` + strings.Repeat("x", 1<<20) + `"}`
	for position, raw := range map[int]string{0: `{"role":"user","content":"start"}`, 4: large, 9: `{"role":"user","content":"end"}`} {
		row := &model.ThreadMessage{ThreadID: stored.ID, Position: position}
		row.SetRawJSON(raw)
		if err := model.ThreadMessageDB.Save(row); err != nil {
			t.Fatal(err)
		}
	}
	router := gin.New()
	route.RegisterWithConfig(router, route.Config{})
	get := func(path string, status int) json.RawMessage {
		t.Helper()
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", "/web/api/"+path, nil))
		if rec.Code != status {
			t.Fatalf("%s: got %d want %d", path, rec.Code, status)
		}
		var envelope struct{ Data json.RawMessage }
		if err := json.Unmarshal(rec.Body.Bytes(), &envelope); err != nil {
			t.Fatal(err)
		}
		return envelope.Data
	}
	var page struct {
		Thread  *struct{ Title string }
		Entries []struct {
			Position int
			Message  json.RawMessage
			Size     int
		}
		Revision  string
		NextAfter *int `json:"next_after"`
	}
	if err := json.Unmarshal(get("share/sample/messages?limit=2", 200), &page); err != nil {
		t.Fatal(err)
	}
	if page.Thread == nil || page.Revision == "" || len(page.Entries) != 2 || page.Entries[0].Position != 0 || page.Entries[1].Position != 4 || page.Entries[1].Message != nil || page.Entries[1].Size != len(large) || page.NextAfter == nil || *page.NextAfter != 4 {
		t.Fatalf("wrong initial page: %+v", page)
	}
	rev := "revision=" + url.QueryEscape(page.Revision)
	continuation := "share/sample/messages?after=4&" + rev
	expansion := "share/sample/messages/4?" + rev
	page.Thread = nil
	page.NextAfter = nil
	if err := json.Unmarshal(get(continuation, 200), &page); err != nil || len(page.Entries) != 1 || page.Entries[0].Position != 9 || page.NextAfter != nil || page.Thread != nil {
		t.Fatal("wrong last page", err)
	}
	if string(get(expansion, 200)) != large {
		t.Fatal("expansion lost original payload")
	}
	if err := json.Unmarshal(get("share/sample/messages?after=9&"+rev, 200), &page); err != nil || len(page.Entries) != 0 || page.NextAfter != nil {
		t.Fatal("empty continuation did not terminate", err)
	}
	get("threads/T-pages/messages?after=4", 400)
	get("threads/1/messages", 404)
	stored.Visibility = "private"
	if err := model.ThreadDB.Save(stored); err != nil {
		t.Fatal(err)
	}
	get(continuation, 404)
	get(expansion, 404)
	get("threads/T-pages/messages", 404)
}
