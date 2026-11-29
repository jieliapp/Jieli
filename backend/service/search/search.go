package search

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/jieliapp/jieli/backend/common"
	"github.com/jieliapp/jieli/backend/model"
	memoryservice "github.com/jieliapp/jieli/backend/service/memory"
	threadservice "github.com/jieliapp/jieli/backend/service/thread"
)

const (
	ResourceTypeAll    = "all"
	ResourceTypeThread = "thread"
	ResourceTypeMemory = "memory"

	defaultPageSize = 10
	maxPageSize     = 100
)

var (
	ErrUserRequired  = errors.New("user is required")
	ErrInvalidType   = errors.New("invalid resource type")
	ErrInvalidTarget = errors.New("invalid resource target")
	ErrNotFound      = errors.New("resource not found")
	ErrAmbiguousID   = errors.New("ambiguous id matches both thread and memory")
)

type FindOptions struct {
	Query    string
	Repo     string
	Provider string
	Type     string
	Label    string
	Page     int
	PageSize int
}

type Item struct {
	Type         string `json:"type"`
	ID           string `json:"id"`
	Title        string `json:"title"`
	Repo         string `json:"repo"`
	Provider     string `json:"provider"`
	Kind         string `json:"kind,omitempty"`
	RelativePath string `json:"relative_path,omitempty"`
	Branch       string `json:"branch,omitempty"`
	MessageCount int    `json:"message_count,omitempty"`
	UpdatedAt    string `json:"updated_at"`
	Snippet      string `json:"snippet,omitempty"`
	URL          string `json:"url"`
}

type FindResult struct {
	Items    []Item `json:"items"`
	Total    int    `json:"total"`
	Page     int    `json:"page"`
	PageSize int    `json:"page_size"`
	HasMore  bool   `json:"has_more"`
}

type ReadOptions struct {
	Target              string
	Type                string
	Repo                string
	Format              string
	TruncateToolResults bool
}

type ReadResult struct {
	Type     string
	ID       string
	Repo     string
	Format   string
	Markdown string
	JSON     any
}

type parsedQuery struct {
	Terms        []string
	Repo         string
	AfterMillis  int64
	HasAfter     bool
	BeforeMillis int64
	HasBefore    bool
}

func Find(user *model.User, opts FindOptions) (FindResult, error) {
	if user == nil || user.ID == 0 {
		return FindResult{}, ErrUserRequired
	}
	resourceType := strings.ToLower(strings.TrimSpace(opts.Type))
	if resourceType == "" {
		resourceType = ResourceTypeAll
	}
	if resourceType != ResourceTypeAll && resourceType != ResourceTypeThread && resourceType != ResourceTypeMemory {
		return FindResult{}, ErrInvalidType
	}

	page := opts.Page
	if page < 1 {
		page = 1
	}
	pageSize := opts.PageSize
	if pageSize < 1 {
		pageSize = defaultPageSize
	}
	if pageSize > maxPageSize {
		pageSize = maxPageSize
	}

	parsed := parseQuery(opts.Query)
	repoFilter := common.NormalizeRepoFilter(opts.Repo)
	if parsed.Repo != "" {
		if repoFilter != "" && repoFilter != parsed.Repo {
			return FindResult{Items: []Item{}, Total: 0, Page: page, PageSize: pageSize, HasMore: false}, nil
		}
		repoFilter = parsed.Repo
	}
	providerFilter := strings.TrimSpace(opts.Provider)
	labelFilter := strings.TrimSpace(opts.Label)

	includeThreads := resourceType == ResourceTypeAll || resourceType == ResourceTypeThread
	includeMemories := (resourceType == ResourceTypeAll || resourceType == ResourceTypeMemory) && labelFilter == ""

	var branches []string
	var args []any

	if includeThreads {
		threadSortExpr := `CASE
			WHEN user_last_interacted_at_ms > 0 THEN user_last_interacted_at_ms
			WHEN provider_updated_at <> '' AND julianday(provider_updated_at) IS NOT NULL THEN CAST(ROUND((julianday(provider_updated_at) - 2440587.5) * 86400000.0) AS INTEGER)
			WHEN julianday(updated_at) IS NOT NULL THEN CAST(ROUND((julianday(updated_at) - 2440587.5) * 86400000.0) AS INTEGER)
			ELSE CAST(COALESCE(strftime('%s', substr(replace(updated_at, 'T', ' '), 1, 19)), '0') AS INTEGER) * 1000
		END`
		clauses := []string{"user_id = ?", "deleted = 0"}
		branchArgs := []any{user.ID}
		if providerFilter != "" {
			clauses = append(clauses, "provider = ?")
			branchArgs = append(branchArgs, providerFilter)
		}
		if repoFilter != "" {
			clauses = append(clauses, "LOWER(repo) = ?")
			branchArgs = append(branchArgs, repoFilter)
		}
		if labelFilter != "" {
			clauses = append(clauses, "id IN (SELECT thread_id FROM thread_labels WHERE user_id = ? AND deleted = 0 AND label = ?)")
			branchArgs = append(branchArgs, user.ID, labelFilter)
		}
		if parsed.HasAfter {
			clauses = append(clauses, "("+threadSortExpr+") >= ?")
			branchArgs = append(branchArgs, parsed.AfterMillis)
		}
		if parsed.HasBefore {
			clauses = append(clauses, "("+threadSortExpr+") < ?")
			branchArgs = append(branchArgs, parsed.BeforeMillis)
		}
		for _, term := range parsed.Terms {
			pattern := "%" + escapeLike(strings.ToLower(term)) + "%"
			clauses = append(clauses, "LOWER(COALESCE(provider_thread_id,'') || ' ' || COALESCE(title,'') || ' ' || COALESCE(repo,'') || ' ' || COALESCE(branch,'') || ' ' || COALESCE(search_text,'')) LIKE ? ESCAPE '\\'")
			branchArgs = append(branchArgs, pattern)
		}
		branches = append(branches, fmt.Sprintf(
			`SELECT
				'thread' AS resource_type,
				id AS db_id,
				provider_thread_id AS public_id,
				COALESCE(title, '') AS title,
				COALESCE(repo, '') AS repo,
				COALESCE(provider, '') AS provider,
				'' AS kind,
				'' AS relative_path,
				COALESCE(branch, '') AS branch,
				message_count AS message_count,
				COALESCE(preview, '') AS summary_text,
				COALESCE(search_text, '') AS search_text,
				(%s) AS sort_ms,
				COALESCE(provider_updated_at, '') AS provider_updated_at
			FROM threads
			WHERE %s`,
			threadSortExpr,
			strings.Join(clauses, " AND "),
		))
		args = append(args, branchArgs...)
	}

	if includeMemories {
		clauses := []string{"user_id = ?", "deleted = 0", "kind <> ?"}
		branchArgs := []any{user.ID, model.MemoryKindIndex}
		if providerFilter != "" {
			clauses = append(clauses, "provider = ?")
			branchArgs = append(branchArgs, providerFilter)
		}
		if repoFilter != "" {
			clauses = append(clauses, "LOWER(repo) = ?")
			branchArgs = append(branchArgs, repoFilter)
		}
		if parsed.HasAfter {
			clauses = append(clauses, "content_updated_at_ms >= ?")
			branchArgs = append(branchArgs, parsed.AfterMillis)
		}
		if parsed.HasBefore {
			clauses = append(clauses, "content_updated_at_ms < ?")
			branchArgs = append(branchArgs, parsed.BeforeMillis)
		}
		for _, term := range parsed.Terms {
			pattern := "%" + escapeLike(strings.ToLower(term)) + "%"
			clauses = append(clauses, "LOWER(COALESCE(public_id,'') || ' ' || COALESCE(title,'') || ' ' || COALESCE(repo,'') || ' ' || COALESCE(relative_path,'') || ' ' || COALESCE(search_text,'')) LIKE ? ESCAPE '\\'")
			branchArgs = append(branchArgs, pattern)
		}
		branches = append(branches, fmt.Sprintf(
			`SELECT
				'memory' AS resource_type,
				id AS db_id,
				public_id AS public_id,
				COALESCE(title, '') AS title,
				COALESCE(repo, '') AS repo,
				COALESCE(provider, '') AS provider,
				COALESCE(kind, '') AS kind,
				COALESCE(relative_path, '') AS relative_path,
				'' AS branch,
				0 AS message_count,
				COALESCE(summary, '') AS summary_text,
				COALESCE(search_text, '') AS search_text,
				content_updated_at_ms AS sort_ms,
				'' AS provider_updated_at
			FROM memories
			WHERE %s`,
			strings.Join(clauses, " AND "),
		))
		args = append(args, branchArgs...)
	}

	if len(branches) == 0 {
		return FindResult{Items: []Item{}, Total: 0, Page: page, PageSize: pageSize, HasMore: false}, nil
	}

	unionSQL := strings.Join(branches, " UNION ALL ")
	db := model.ThreadDB.DB()

	var total int
	if err := db.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM ("+unionSQL+") AS unified", args...).Scan(&total); err != nil {
		return FindResult{}, err
	}

	offset := (page - 1) * pageSize
	pageArgs := append(append([]any(nil), args...), pageSize, offset)
	rows, err := db.QueryContext(
		context.Background(),
		"SELECT resource_type, db_id, public_id, title, repo, provider, kind, relative_path, branch, message_count, summary_text, search_text, sort_ms, provider_updated_at FROM ("+unionSQL+") AS unified ORDER BY sort_ms DESC, resource_type ASC, public_id DESC, db_id DESC LIMIT ? OFFSET ?",
		pageArgs...,
	)
	if err != nil {
		return FindResult{}, err
	}
	defer rows.Close()

	items := make([]Item, 0, pageSize)
	for rows.Next() {
		var (
			resType           string
			dbID              int64
			publicID          string
			title             string
			repo              string
			provider          string
			kind              string
			relativePath      string
			branch            string
			messageCount      int
			summaryText       string
			searchText        string
			sortMS            int64
			providerUpdatedAt string
		)
		if err := rows.Scan(&resType, &dbID, &publicID, &title, &repo, &provider, &kind, &relativePath, &branch, &messageCount, &summaryText, &searchText, &sortMS, &providerUpdatedAt); err != nil {
			return FindResult{}, err
		}
		updatedAt := formatSortTimestamp(sortMS, providerUpdatedAt)
		snippet := matchedSnippet(searchText, summaryText, parsed.Terms)
		itemURL := "/threads/" + publicID
		if resType == ResourceTypeMemory {
			itemURL = "/memories/" + publicID
		}
		items = append(items, Item{
			Type:         resType,
			ID:           publicID,
			Title:        title,
			Repo:         repo,
			Provider:     provider,
			Kind:         kind,
			RelativePath: relativePath,
			Branch:       branch,
			MessageCount: messageCount,
			UpdatedAt:    updatedAt,
			Snippet:      snippet,
			URL:          itemURL,
		})
	}
	if err := rows.Err(); err != nil {
		return FindResult{}, err
	}

	return FindResult{
		Items:    items,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
		HasMore:  offset+len(items) < total,
	}, nil
}

func Read(user *model.User, opts ReadOptions) (ReadResult, error) {
	if user == nil || user.ID == 0 {
		return ReadResult{}, ErrUserRequired
	}
	format := strings.ToLower(strings.TrimSpace(opts.Format))
	if format == "" {
		format = "md"
	}
	if format != "md" && format != "json" {
		return ReadResult{}, ErrInvalidTarget
	}

	inferredType, cleanID, err := parseReadTarget(opts.Target)
	if err != nil {
		return ReadResult{}, err
	}
	explicitType := strings.ToLower(strings.TrimSpace(opts.Type))
	if explicitType != "" && explicitType != ResourceTypeThread && explicitType != ResourceTypeMemory {
		return ReadResult{}, ErrInvalidType
	}
	if inferredType != "" && explicitType != "" && inferredType != explicitType {
		return ReadResult{}, ErrNotFound
	}
	targetType := inferredType
	if targetType == "" {
		targetType = explicitType
	}

	repoConstraint := common.NormalizeRepoFilter(opts.Repo)

	switch targetType {
	case ResourceTypeMemory:
		return readMemory(user, cleanID, repoConstraint, format)
	case ResourceTypeThread:
		return readThread(user, cleanID, repoConstraint, format, opts.TruncateToolResults)
	default:
		// Bare ID: apply visibility AND repoConstraint to both candidates before
		// reporting ambiguity so mismatched --repo never leaks existence across repos.
		memDetail, memErr := memoryservice.GetMemoryDetail(user, cleanID, repoConstraint)
		memFound := memErr == nil

		threadDetail, threadErr := lookupVisibleThread(user, cleanID)
		threadFound := threadErr == nil
		if threadFound && repoConstraint != "" && common.NormalizeRepoFilter(threadDetail.Repo) != repoConstraint {
			threadFound = false
		}

		if memFound && threadFound {
			return ReadResult{}, fmt.Errorf("%w: %s; pass /threads/%s or /memories/%s", ErrAmbiguousID, cleanID, cleanID, cleanID)
		}
		if memFound {
			return memoryReadResult(memDetail, format), nil
		}
		if threadFound {
			return threadReadResult(threadDetail, format, opts.TruncateToolResults), nil
		}
		return ReadResult{}, ErrNotFound
	}
}

func readMemory(user *model.User, id string, repoConstraint string, format string) (ReadResult, error) {
	detail, err := memoryservice.GetMemoryDetail(user, id, repoConstraint)
	if err != nil {
		return ReadResult{}, ErrNotFound
	}
	return memoryReadResult(detail, format), nil
}

func readThread(user *model.User, id string, repoConstraint string, format string, truncateToolResults bool) (ReadResult, error) {
	detail, err := lookupVisibleThread(user, id)
	if err != nil {
		return ReadResult{}, ErrNotFound
	}
	if repoConstraint != "" && common.NormalizeRepoFilter(detail.Repo) != repoConstraint {
		return ReadResult{}, ErrNotFound
	}
	return threadReadResult(detail, format, truncateToolResults), nil
}

func lookupVisibleThread(user *model.User, id string) (threadservice.Detail, error) {
	if user != nil {
		if detail, err := threadservice.GetThreadDetailByProviderID(user, id); err == nil {
			return detail, nil
		}
	}
	return threadservice.GetPublicThreadDetailByProviderID(id)
}

func memoryReadResult(detail memoryservice.Detail, format string) ReadResult {
	res := ReadResult{
		Type:   ResourceTypeMemory,
		ID:     detail.PublicID,
		Repo:   detail.Repo,
		Format: format,
		JSON:   detail,
	}
	if format == "md" {
		res.Markdown = memoryservice.ExportMarkdown(detail)
	}
	return res
}

func threadReadResult(detail threadservice.Detail, format string, truncateToolResults bool) ReadResult {
	res := ReadResult{
		Type:   ResourceTypeThread,
		ID:     detail.ProviderThreadID,
		Repo:   detail.Repo,
		Format: format,
		JSON:   detail,
	}
	if format == "md" {
		res.Markdown = threadservice.ExportMarkdownWithOptions(detail, threadservice.ExportMarkdownOptions{
			TruncateToolResults: truncateToolResults,
		})
	}
	return res
}

func parseReadTarget(raw string) (string, string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.ContainsAny(trimmed, " \t\r\n\\") {
		return "", "", ErrInvalidTarget
	}
	rawPath := trimmed
	if strings.Contains(trimmed, "://") {
		parsed, err := url.Parse(trimmed)
		if err != nil || parsed.Path == "" {
			return "", "", ErrInvalidTarget
		}
		rawPath = parsed.Path
	}
	rawPath, _, _ = strings.Cut(rawPath, "?")
	rawPath, _, _ = strings.Cut(rawPath, "#")

	stripExt := func(id string) string {
		if v, ok := strings.CutSuffix(id, ".md"); ok {
			return v
		}
		if v, ok := strings.CutSuffix(id, ".json"); ok {
			return v
		}
		return id
	}

	if strings.HasPrefix(rawPath, "/threads/") || strings.HasPrefix(rawPath, "threads/") {
		id := strings.TrimPrefix(strings.TrimPrefix(rawPath, "/"), "threads/")
		id = stripExt(id)
		if id == "" || strings.Contains(id, "/") {
			return "", "", ErrInvalidTarget
		}
		return ResourceTypeThread, id, nil
	}
	if strings.HasPrefix(rawPath, "/memories/") || strings.HasPrefix(rawPath, "memories/") {
		id := strings.TrimPrefix(strings.TrimPrefix(rawPath, "/"), "memories/")
		id = stripExt(id)
		if id == "" || strings.Contains(id, "/") {
			return "", "", ErrInvalidTarget
		}
		return ResourceTypeMemory, id, nil
	}
	if strings.Contains(rawPath, "/") {
		return "", "", ErrInvalidTarget
	}
	id := stripExt(rawPath)
	if id == "" {
		return "", "", ErrInvalidTarget
	}
	return "", id, nil
}

func parseQuery(raw string) parsedQuery {
	result := parsedQuery{}
	for _, token := range tokenizeQuery(strings.TrimSpace(raw)) {
		key, value, ok := strings.Cut(token, ":")
		if !ok || value == "" {
			result.Terms = append(result.Terms, token)
			continue
		}
		switch strings.ToLower(key) {
		case "repo":
			result.Repo = common.NormalizeRepoFilter(value)
		case "file":
			result.Terms = append(result.Terms, value)
		case "after":
			if ms, ok := parseTimeMillis(value); ok {
				result.AfterMillis = ms
				result.HasAfter = true
			}
		case "before":
			if ms, ok := parseTimeMillis(value); ok {
				result.BeforeMillis = ms
				result.HasBefore = true
			}
		default:
			result.Terms = append(result.Terms, token)
		}
	}
	return result
}

func tokenizeQuery(input string) []string {
	tokens := []string{}
	var current strings.Builder
	inQuote := false
	for _, r := range input {
		switch {
		case r == '"':
			inQuote = !inQuote
		case !inQuote && r <= ' ':
			if current.Len() > 0 {
				tokens = append(tokens, current.String())
				current.Reset()
			}
		default:
			current.WriteRune(r)
		}
	}
	if current.Len() > 0 {
		tokens = append(tokens, current.String())
	}
	return tokens
}

func parseTimeMillis(value string) (int64, bool) {
	if len(value) > 1 {
		unit := value[len(value)-1]
		amount, err := strconv.Atoi(value[:len(value)-1])
		if err == nil && amount >= 0 {
			switch unit {
			case 'd':
				return time.Now().Add(-time.Duration(amount) * 24 * time.Hour).UnixMilli(), true
			case 'w':
				return time.Now().Add(-time.Duration(amount) * 7 * 24 * time.Hour).UnixMilli(), true
			}
		}
	}
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02"} {
		if parsed, err := time.Parse(layout, value); err == nil {
			return parsed.UnixMilli(), true
		}
	}
	return 0, false
}

func escapeLike(value string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(value)
}

func formatSortTimestamp(sortMS int64, providerUpdatedAt string) string {
	if sortMS > 0 {
		return time.UnixMilli(sortMS).UTC().Format(time.RFC3339)
	}
	if providerUpdatedAt != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, providerUpdatedAt); err == nil {
			return parsed.UTC().Format(time.RFC3339)
		}
	}
	return ""
}

func matchedSnippet(searchText string, fallback string, terms []string) string {
	text := strings.TrimSpace(searchText)
	if text == "" {
		return truncateRunes(strings.TrimSpace(fallback), 160)
	}
	if len(terms) == 0 {
		if strings.TrimSpace(fallback) != "" {
			return truncateRunes(strings.TrimSpace(fallback), 160)
		}
		return truncateRunes(strings.Join(strings.Fields(text), " "), 160)
	}
	lower := strings.ToLower(text)
	for _, term := range terms {
		needle := strings.ToLower(strings.TrimSpace(term))
		if needle == "" {
			continue
		}
		idx := strings.Index(lower, needle)
		if idx < 0 {
			continue
		}
		// Compute rune offset on the lowercased string to avoid panicking when
		// Unicode case-folding expands byte length (e.g. 'İ' -> "i\u0307").
		runes := []rune(text)
		runeIdx := len([]rune(lower[:idx]))
		if runeIdx > len(runes) {
			runeIdx = len(runes)
		}
		needleRunes := len([]rune(needle))
		start := runeIdx - 50
		if start < 0 {
			start = 0
		}
		end := runeIdx + needleRunes + 80
		if end > len(runes) {
			end = len(runes)
		}
		return strings.Join(strings.Fields(string(runes[start:end])), " ")
	}
	if strings.TrimSpace(fallback) != "" {
		return truncateRunes(strings.TrimSpace(fallback), 160)
	}
	return truncateRunes(strings.Join(strings.Fields(text), " "), 160)
}

func truncateRunes(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}
