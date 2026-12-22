package route_test

import (
	"encoding/json"
	"fmt"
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
	"github.com/jieliapp/jieli/backend/service/thread"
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
	if !strings.Contains(string(read("T-collision/messages/prompts"+query, alice, 200)), `"preview":"alice"`) {
		t.Fatal("missing uploaded prompt")
	}
	bookmark := func(cookie *http.Cookie, position int, enabled bool, status int) {
		t.Helper()
		body := fmt.Sprintf(`{"position":%d,"revision":%q,"bookmarked":%t}`, position, first.Data.Revision, enabled)
		req := httptest.NewRequest("PUT", "/web/api/threads/T-collision/bookmark", strings.NewReader(body))
		if cookie != nil {
			req.AddCookie(cookie)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("bookmark returned %d want %d", rec.Code, status)
		}
	}
	checkBookmark := func(want bool) {
		t.Helper()
		data := read("T-collision/messages/prompts"+query, alice, 200)
		if strings.Contains(string(data), `"bookmarked":true`) != want {
			t.Fatalf("unexpected bookmarks: %s", data)
		}
	}
	bookmark(nil, 0, true, 401)
	bookmark(bob, 0, true, 409)
	bookmark(alice, 1, true, 404)
	bookmark(alice, 0, true, 200)
	bookmark(alice, 0, true, 200)
	checkBookmark(true)
	bookmark(alice, 0, false, 200)
	checkBookmark(false)
	bookmark(alice, 0, true, 200)
	read("T-collision/messages/prompts"+query, bob, 409)
	if !strings.Contains(string(read("T-collision/messages/0"+query, alice, 200)), "alice") {
		t.Fatal("missing owner's message")
	}
	read(strconv.FormatInt(first.Data.Thread.ID, 10)+"/messages", bob, 404)
	read("T-collision/messages/0"+query, bob, 409)
	uploadThread(t, router, key, "T-collision", "changed", "replacement", "repo", "reader")
	bookmark(alice, 0, false, 409)
	read("T-collision/messages/0"+query, alice, 409)
	read("T-collision/messages/prompts"+query, alice, 409)
	read("T-collision/messages"+query+"&from=0", alice, 409)
	read("T-collision/messages"+query+"&before=1", alice, 409)
	if err := json.Unmarshal(read("T-collision/messages", alice, 200), &first); err != nil {
		t.Fatal(err)
	}
	query = "?revision=" + url.QueryEscape(first.Data.Revision)
	checkBookmark(false)
	if !strings.Contains(string(read("T-collision/messages/prompts?revision="+url.QueryEscape(first.Data.Revision), alice, 200)), `"preview":"replacement"`) {
		t.Fatal("index retained replaced prompt")
	}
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
		row := &model.ThreadMessage{ThreadID: stored.ID, Position: position, Role: "user"}
		row.SetRawJSON(`{"role":"user","content":"` + strings.Repeat("<", 100000) + `"}`)
		if position == 2 {
			row.Role = "assistant"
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
			Entries  []struct{ Position int }
			Next     *int `json:"next_after"`
			Revision string
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if page.Data.Thread.LinesAdded != 17 || page.Data.Thread.Context != nil || len(page.Data.Entries) != 1 || page.Data.Entries[0].Position != 0 || page.Data.Next == nil || *page.Data.Next != 0 {
		t.Fatal("expected a bounded first page using only stored metadata")
	}
	nav := httptest.NewRecorder()
	router.ServeHTTP(nav, httptest.NewRequest("GET", "/web/api/threads/T-budget/messages/prompts?revision="+url.QueryEscape(page.Data.Revision), nil))
	var prompts struct{ Data []struct{ Preview string } }
	if err := json.Unmarshal(nav.Body.Bytes(), &prompts); err != nil || nav.Code != 200 || len(prompts.Data) != 2 || prompts.Data[0].Preview != strings.Repeat("<", 120) {
		t.Fatal("prompt index failed to skip corrupt assistant or bound preview", err)
	}
	for _, position := range []int{4, 9, 17} {
		row := &model.ThreadMessage{ThreadID: stored.ID, Position: position}
		text := "last"
		if position != 17 {
			text = strings.Repeat("<", 100000)
		}
		row.SetRawJSON(`{"role":"assistant","content":"` + text + `"}`)
		if err := model.ThreadMessageDB.Save(row); err != nil {
			t.Fatal(err)
		}
	}
	var reverse struct {
		Data struct {
			Entries []struct{ Position int }
			Before  int `json:"prev_before"`
		}
	}
	for _, cursor := range []string{"20", "end"} {
		rec = httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", "/web/api/threads/T-budget/messages?before="+cursor+"&revision="+url.QueryEscape(page.Data.Revision), nil))
		if err := json.Unmarshal(rec.Body.Bytes(), &reverse); err != nil || rec.Code != 200 || rec.Body.Len() > 1<<20 || len(reverse.Data.Entries) != 2 || reverse.Data.Entries[0].Position != 9 || reverse.Data.Entries[1].Position != 17 || reverse.Data.Before != 9 {
			t.Fatalf("wrong byte-limited reverse page before %s: %+v (%v)", cursor, reverse, err)
		}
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
	for position, raw := range map[int]string{0: `{"role":"user","content":"start"}`, 4: large, 9: `{"role":"human","content":[{"type":"image","source":{"url":"photo"}}]}`} {
		var message struct{ Role string }
		if err := json.Unmarshal([]byte(raw), &message); err != nil {
			t.Fatal(err)
		}
		row := &model.ThreadMessage{ThreadID: stored.ID, Position: position, Role: message.Role}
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
	var detail struct {
		Positions []int `json:"message_positions"`
	}
	if err := json.Unmarshal(get("threads/T-pages", 200), &detail); err != nil || len(detail.Positions) != 3 || detail.Positions[2] != 9 {
		t.Fatalf("tool link lost sparse positions: %v, %v", detail, err)
	}
	rev := "revision=" + url.QueryEscape(page.Revision)
	if got := string(get("share/sample/messages/prompts?"+rev, 200)); got != `[{"position":0,"preview":"start"},{"position":9,"preview":"Image attachment"}]` {
		t.Fatal("historical prompt index", got)
	}
	var window struct {
		Entries []struct{ Position int }
		Before  *int `json:"prev_before"`
		After   *int `json:"next_after"`
	}
	for _, step := range []struct {
		cursor        string
		position      int
		before, after bool
	}{
		{"before=end", 9, true, false}, {"from=9", 9, true, false}, {"before=9", 4, true, true}, {"before=4", 0, false, true}, {"after=0", 4, true, true},
	} {
		if err := json.Unmarshal(get("share/sample/messages?limit=1&"+step.cursor+"&"+rev, 200), &window); err != nil || len(window.Entries) != 1 || window.Entries[0].Position != step.position || (window.Before != nil) != step.before || (window.After != nil) != step.after {
			t.Fatalf("discontinuous window at %s: %+v", step.cursor, window)
		}
	}
	get("share/sample/messages?before=4&after=0&"+rev, 400)
	get("share/sample/messages?before=end&from=0&"+rev, 400)
	get("share/sample/messages?before=end", 400)
	get("share/sample/messages?before=end&revision=stale", 409)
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
	get("share/sample/messages?before=end&"+rev, 404)
	get("share/sample/messages?before=4&"+rev, 404)
	get("share/sample/messages?from=4&"+rev, 404)
	get("share/sample/messages/prompts?"+rev, 404)
	get(expansion, 404)
	get("threads/T-pages/messages", 404)
}

func TestPromptBookmarksFollowResyncedQuestionsAndStayPersonal(t *testing.T) {
	t.Cleanup(closeModelDB(t))
	if err := model.InitSQLite(filepath.Join(t.TempDir(), "bookmarks.db")); err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	route.RegisterWithConfig(router, route.Config{SessionSecret: "bookmark-test"})
	create := func(name string) (*model.User, *http.Cookie) {
		t.Helper()
		user := &model.User{Username: name, GitHubID: name, APIKeyHash: name}
		if err := model.UserDB.Save(user); err != nil {
			t.Fatal(err)
		}
		token, err := middleware.NewSessionCookie(user.ID, "bookmark-test")
		if err != nil {
			t.Fatal(err)
		}
		return user, &http.Cookie{Name: middleware.SessionCookieName, Value: token}
	}
	owner, alice := create("alice")
	_, bob := create("bob")
	upload := func(messages string) string {
		t.Helper()
		raw := json.RawMessage(`{"id":"T-move","title":"questions","messages":[` + messages + `]}`)
		stored, err := thread.UploadThreadSnapshot(owner, thread.UploadPayload{Provider: model.ProviderCodex, Thread: raw})
		if err != nil {
			t.Fatal(err)
		}
		stored.Visibility = "unlisted"
		stored.ShareSlug = "shared-questions"
		if err := model.ThreadDB.Save(stored); err != nil {
			t.Fatal(err)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest("GET", "/web/api/threads/T-move/messages", nil))
		var result struct{ Data struct{ Revision string } }
		if err := json.Unmarshal(rec.Body.Bytes(), &result); err != nil || result.Data.Revision == "" {
			t.Fatal(rec.Body.String())
		}
		return result.Data.Revision
	}
	revision := upload(`{"role":"user","message_id":"line-1","content":"same"},{"role":"assistant","content":"answer"},{"role":"user","message_id":"line-3","content":"same"}`)
	for pos, status := range map[int]int{1: 404, 2: 200} {
		body := fmt.Sprintf(`{"position":%d,"bookmarked":true,"revision":%q}`, pos, revision)
		req := httptest.NewRequest("PUT", "/web/api/threads/T-move/bookmark", strings.NewReader(body))
		req.AddCookie(bob)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != status {
			t.Fatalf("position %d: %d %s", pos, rec.Code, rec.Body.String())
		}
	}
	revision = upload(`{"role":"user","content":"inserted"},{"role":"user","message_id":"line-2","content":"same"},{"role":"user","content":"[Context automatically compacted]"},{"role":"user","message_id":"line-4","content":"same","timestamp_ms":123456789}`)
	check := func(path string, cookie *http.Cookie, want int) {
		t.Helper()
		req := httptest.NewRequest("GET", "/web/api/"+path+"/messages/prompts?revision="+url.QueryEscape(revision), nil)
		req.AddCookie(cookie)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		var data struct {
			Data []struct {
				Position   int
				Bookmarked bool
			}
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &data); err != nil || len(data.Data) != 3 {
			t.Fatal(rec.Body.String())
		}
		for _, p := range data.Data {
			if p.Bookmarked != (p.Position == want) {
				t.Fatalf("%s expected mark at %d, got %s", path, want, rec.Body.String())
			}
		}
	}
	check("threads/T-move", bob, 3)
	check("threads/T-move", alice, -1)
	check("share/shared-questions", bob, -1)
}
