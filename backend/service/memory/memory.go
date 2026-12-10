package memory

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/jieliapp/jieli/backend/common"
	"github.com/jieliapp/jieli/backend/common/redact"
	"github.com/jieliapp/jieli/backend/model"
)

const (
	MaxMemoryContentBytes = 512 * 1024
	defaultListPageSize   = 20
	maxListPageSize       = 100
)

var (
	ErrUserRequired    = errors.New("user is required")
	ErrInvalidPayload  = errors.New("invalid memory payload")
	ErrEmptyContent    = errors.New("memory content is empty")
	ErrContentTooLarge = errors.New("memory content too large")
	ErrMemoryNotFound  = errors.New("memory not found")
)

type UploadPayload struct {
	Provider               string `json:"provider"`
	Repo                   string `json:"repo"`
	RepoURL                string `json:"repo_url"`
	SourceID               string `json:"source_id"`
	RelativePath           string `json:"relative_path"`
	Kind                   string `json:"kind"`
	MemoryType             string `json:"memory_type"`
	Title                  string `json:"title"`
	Summary                string `json:"summary"`
	Content                string `json:"content"`
	OriginProviderThreadID string `json:"origin_provider_thread_id"`
	SourceUpdatedAtMS      int64  `json:"source_updated_at_ms"`
}

type UpsertResult struct {
	Memory       *model.Memory
	Created      bool
	Unchanged    bool
	StaleIgnored bool
}

type ListOptions struct {
	Search       string
	Repo         string
	Provider     string
	Kind         string
	IncludeIndex bool
	Page         int
	PageSize     int
}

type Summary struct {
	ID                     int64     `json:"id"`
	PublicID               string    `json:"public_id"`
	Repo                   string    `json:"repo"`
	RepoURL                string    `json:"repo_url"`
	Provider               string    `json:"provider"`
	SourceID               string    `json:"source_id"`
	RelativePath           string    `json:"relative_path"`
	Kind                   string    `json:"kind"`
	MemoryType             string    `json:"memory_type,omitempty"`
	Title                  string    `json:"title"`
	Summary                string    `json:"summary"`
	OriginProviderThreadID string    `json:"origin_provider_thread_id,omitempty"`
	Visibility             string    `json:"visibility"`
	ContentUpdatedAt       time.Time `json:"content_updated_at"`
	CreatedAt              time.Time `json:"created_at"`
	UpdatedAt              time.Time `json:"updated_at"`
	URL                    string    `json:"url"`
}

type ResolvedLink struct {
	RelativePath string `json:"relative_path"`
	PublicID     string `json:"public_id"`
	Title        string `json:"title"`
	URL          string `json:"url"`
}

type Detail struct {
	Summary
	Content         string         `json:"content"`
	ContentHash     string         `json:"content_hash"`
	OriginThreadURL string         `json:"origin_thread_url,omitempty"`
	ResolvedLinks   []ResolvedLink `json:"resolved_links,omitempty"`
}

type ListResult struct {
	Memories []Summary `json:"memories"`
	Indexes  []Summary `json:"indexes"`
	Total    int       `json:"total"`
	Page     int       `json:"page"`
	PageSize int       `json:"page_size"`
}

type Facets struct {
	Providers []model.ProviderInfo `json:"providers"`
	Repos     []string             `json:"repos"`
}

type logicalKeyLock struct {
	mu    sync.Mutex
	locks map[string]*keyLockEntry
}

type keyLockEntry struct {
	mu   sync.Mutex
	refs int
}

var upsertKeyLocks = &logicalKeyLock{locks: make(map[string]*keyLockEntry)}

func (l *logicalKeyLock) acquire(key string) func() {
	l.mu.Lock()
	entry := l.locks[key]
	if entry == nil {
		entry = &keyLockEntry{}
		l.locks[key] = entry
	}
	entry.refs++
	l.mu.Unlock()

	entry.mu.Lock()
	var once sync.Once
	return func() {
		once.Do(func() {
			entry.mu.Unlock()
			l.mu.Lock()
			entry.refs--
			if entry.refs == 0 && l.locks[key] == entry {
				delete(l.locks, key)
			}
			l.mu.Unlock()
		})
	}
}

func uploadRedactionDisabled() bool {
	disabled, _ := strconv.ParseBool(strings.TrimSpace(os.Getenv("DISABLE_UPLOAD_REDACTION")))
	return disabled
}

func UpsertMemory(user *model.User, payload UploadPayload) (UpsertResult, error) {
	if user == nil || user.ID == 0 {
		return UpsertResult{}, ErrUserRequired
	}
	provider := strings.TrimSpace(payload.Provider)
	if !model.IsSupportedProvider(provider) {
		return UpsertResult{}, fmt.Errorf("%w: unsupported provider", ErrInvalidPayload)
	}
	kind := strings.TrimSpace(payload.Kind)
	if kind == "" {
		kind = model.MemoryKindTopic
	}
	if !model.IsSupportedMemoryKind(kind) {
		return UpsertResult{}, fmt.Errorf("%w: unsupported kind", ErrInvalidPayload)
	}
	sourceID := strings.TrimSpace(payload.SourceID)
	if sourceID == "" || len(sourceID) > 128 {
		return UpsertResult{}, fmt.Errorf("%w: source_id is required", ErrInvalidPayload)
	}
	relPath, ok := CleanRelativePath(payload.RelativePath)
	if !ok || len(relPath) > 512 {
		return UpsertResult{}, fmt.Errorf("%w: invalid relative_path", ErrInvalidPayload)
	}
	if len(payload.Content) > MaxMemoryContentBytes {
		return UpsertResult{}, ErrContentTooLarge
	}

	rawRepo := payload.Repo
	rawRepoURL := payload.RepoURL
	content := payload.Content
	title := strings.TrimSpace(payload.Title)
	summary := strings.TrimSpace(payload.Summary)
	memoryType := truncateRunes(strings.TrimSpace(payload.MemoryType), 64)
	if !uploadRedactionDisabled() {
		rawRepo = redact.RedactText(rawRepo)
		rawRepoURL = redact.RedactText(rawRepoURL)
		content = redact.RedactText(content)
		title = redact.RedactText(title)
		summary = redact.RedactText(summary)
		memoryType = redact.RedactText(memoryType)
	}

	repo, repoURL := common.NormalizeRepoInfo(rawRepo, rawRepoURL)
	if repo == "" || common.ValidRepoPath(repo) == "" {
		return UpsertResult{}, fmt.Errorf("%w: canonical repo is required", ErrInvalidPayload)
	}
	if strings.TrimSpace(content) == "" {
		return UpsertResult{}, ErrEmptyContent
	}

	originThreadID := normalizeOriginThreadID(payload.OriginProviderThreadID)
	bodyText := stripFrontmatter(content)
	if title == "" {
		title = deriveTitle(content, bodyText, relPath)
	}
	title = truncateRunes(normalizeWhitespace(title), 160)
	if summary == "" {
		summary = deriveSummary(content, bodyText, title)
	}
	summary = truncateRunes(normalizeWhitespace(summary), 240)

	contentHash := sha256Hex(content)
	searchText := buildSearchText(title, summary, repo, relPath, content)

	lockKey := fmt.Sprintf("%d\x00%s\x00%s\x00%s\x00%s", user.ID, strings.ToLower(repo), provider, sourceID, relPath)
	release := upsertKeyLocks.acquire(lockKey)
	defer release()

	existing, err := findByLogicalKey(user.ID, repo, provider, sourceID, relPath)
	if err != nil {
		return UpsertResult{}, err
	}

	now := time.Now().UTC()
	if existing != nil {
		if payload.SourceUpdatedAtMS > 0 && existing.SourceUpdatedAtMS > 0 && payload.SourceUpdatedAtMS < existing.SourceUpdatedAtMS {
			return UpsertResult{Memory: existing, Created: false, Unchanged: true, StaleIgnored: true}, nil
		}
		effectiveSourceUpdatedMS := existing.SourceUpdatedAtMS
		if payload.SourceUpdatedAtMS > effectiveSourceUpdatedMS {
			effectiveSourceUpdatedMS = payload.SourceUpdatedAtMS
		}

		if existing.ContentHash == contentHash {
			metaChanged := existing.Title != title ||
				existing.Summary != summary ||
				existing.Kind != kind ||
				existing.MemoryType != memoryType ||
				existing.RepoURL != repoURL ||
				existing.OriginProviderThreadID != originThreadID ||
				existing.SearchText != searchText ||
				existing.SourceUpdatedAtMS != effectiveSourceUpdatedMS
			if metaChanged {
				existing.Title = title
				existing.Summary = summary
				existing.Kind = kind
				existing.MemoryType = memoryType
				existing.RepoURL = repoURL
				existing.OriginProviderThreadID = originThreadID
				existing.SearchText = searchText
				existing.SourceUpdatedAtMS = effectiveSourceUpdatedMS
				if err := model.MemoryDB.Save(existing); err != nil {
					return UpsertResult{}, err
				}
			}
			return UpsertResult{Memory: existing, Created: false, Unchanged: true}, nil
		}

		existing.RepoKey = strings.ToLower(repo)
		existing.RepoURL = repoURL
		existing.Kind = kind
		existing.MemoryType = memoryType
		existing.Title = title
		existing.Summary = summary
		existing.Content = content
		existing.ContentHash = contentHash
		existing.OriginProviderThreadID = originThreadID
		existing.SourceUpdatedAtMS = effectiveSourceUpdatedMS
		existing.ContentUpdatedAt = now
		existing.ContentUpdatedAtMS = now.UnixMilli()
		existing.SearchText = searchText
		if err := model.MemoryDB.Save(existing); err != nil {
			return UpsertResult{}, err
		}
		return UpsertResult{Memory: existing, Created: false, Unchanged: false}, nil
	}

	stored := &model.Memory{
		PublicID:               newMemoryPublicID(),
		UserID:                 user.ID,
		Repo:                   repo,
		RepoKey:                strings.ToLower(repo),
		RepoURL:                repoURL,
		Provider:               provider,
		SourceID:               sourceID,
		RelativePath:           relPath,
		Kind:                   kind,
		MemoryType:             memoryType,
		Title:                  title,
		Summary:                summary,
		Content:                content,
		ContentHash:            contentHash,
		OriginProviderThreadID: originThreadID,
		Visibility:             model.MemoryVisibilityPrivate,
		SourceUpdatedAtMS:      payload.SourceUpdatedAtMS,
		ContentUpdatedAt:       now,
		ContentUpdatedAtMS:     now.UnixMilli(),
		SearchText:             searchText,
	}
	if err := model.MemoryDB.Save(stored); err != nil {
		return UpsertResult{}, err
	}
	return UpsertResult{Memory: stored, Created: true, Unchanged: false}, nil
}

func ListMemories(user *model.User, options ListOptions) (ListResult, error) {
	if user == nil || user.ID == 0 {
		return ListResult{}, ErrUserRequired
	}
	page := options.Page
	if page < 1 {
		page = 1
	}
	pageSize := options.PageSize
	if pageSize < 1 {
		pageSize = defaultListPageSize
	}
	if pageSize > maxListPageSize {
		pageSize = maxListPageSize
	}

	clauses := []string{"user_id = ?", "deleted = 0"}
	args := []any{user.ID}
	if provider := strings.TrimSpace(options.Provider); provider != "" {
		clauses = append(clauses, "provider = ?")
		args = append(args, provider)
	}
	clauses, args = common.AppendRepoFilter(clauses, args, options.Repo)
	if kind := strings.TrimSpace(options.Kind); kind != "" {
		clauses = append(clauses, "kind = ?")
		args = append(args, kind)
	} else if !options.IncludeIndex {
		clauses = append(clauses, "kind <> ?")
		args = append(args, model.MemoryKindIndex)
	}
	for _, term := range searchTerms(options.Search) {
		clauses = append(clauses, "search_text LIKE ? ESCAPE '\\'")
		args = append(args, "%"+escapeLike(strings.ToLower(term))+"%")
	}

	whereSQL := strings.Join(clauses, " AND ")
	db := model.MemoryDB.DB()
	var total int
	if err := db.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM memories WHERE "+whereSQL, args...).Scan(&total); err != nil {
		return ListResult{}, err
	}
	offset := (page - 1) * pageSize
	pageArgs := append(append([]any(nil), args...), pageSize, offset)
	summaries, err := queryMemorySummaries(
		"SELECT id, public_id, repo, repo_url, provider, source_id, relative_path, kind, memory_type, title, summary, origin_provider_thread_id, visibility, content_updated_at_ms, created_at, updated_at FROM memories WHERE "+whereSQL+" ORDER BY content_updated_at_ms DESC, id DESC LIMIT ? OFFSET ?",
		pageArgs...,
	)
	if err != nil {
		return ListResult{}, err
	}

	indexes, err := listIndexMemories(user.ID, options.Repo, options.Provider)
	if err != nil {
		return ListResult{}, err
	}

	return ListResult{
		Memories: summaries,
		Indexes:  indexes,
		Total:    total,
		Page:     page,
		PageSize: pageSize,
	}, nil
}

func listIndexMemories(userID int64, repo string, provider string) ([]Summary, error) {
	clauses := []string{"user_id = ?", "deleted = 0", "kind = ?"}
	args := []any{userID, model.MemoryKindIndex}
	if trimmedProvider := strings.TrimSpace(provider); trimmedProvider != "" {
		clauses = append(clauses, "provider = ?")
		args = append(args, trimmedProvider)
	}
	clauses, args = common.AppendRepoFilter(clauses, args, repo)
	return queryMemorySummaries(
		"SELECT id, public_id, repo, repo_url, provider, source_id, relative_path, kind, memory_type, title, summary, origin_provider_thread_id, visibility, content_updated_at_ms, created_at, updated_at FROM memories WHERE "+strings.Join(clauses, " AND ")+" ORDER BY repo ASC, content_updated_at_ms DESC, id DESC",
		args...,
	)
}

func queryMemorySummaries(query string, args ...any) ([]Summary, error) {
	rows, err := model.MemoryDB.DB().QueryContext(context.Background(), query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	summaries := []Summary{}
	for rows.Next() {
		var (
			item              Summary
			contentUpdatedMS  int64
			createdRaw        string
			updatedRaw        string
		)
		if err := rows.Scan(
			&item.ID,
			&item.PublicID,
			&item.Repo,
			&item.RepoURL,
			&item.Provider,
			&item.SourceID,
			&item.RelativePath,
			&item.Kind,
			&item.MemoryType,
			&item.Title,
			&item.Summary,
			&item.OriginProviderThreadID,
			&item.Visibility,
			&contentUpdatedMS,
			&createdRaw,
			&updatedRaw,
		); err != nil {
			return nil, err
		}
		item.CreatedAt = parseSQLiteTime(createdRaw)
		item.UpdatedAt = parseSQLiteTime(updatedRaw)
		if contentUpdatedMS > 0 {
			item.ContentUpdatedAt = time.UnixMilli(contentUpdatedMS).UTC()
		} else {
			item.ContentUpdatedAt = item.UpdatedAt
		}
		item.URL = "/memories/" + item.PublicID
		summaries = append(summaries, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return summaries, nil
}

func parseSQLiteTime(raw string) time.Time {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}
	}
	for _, layout := range []string{
		time.RFC3339Nano,
		time.RFC3339,
		"2006-01-02 15:04:05.999999999-07:00",
		"2006-01-02 15:04:05.999999999+00:00",
		"2006-01-02 15:04:05-07:00",
		"2006-01-02 15:04:05",
	} {
		if parsed, err := time.Parse(layout, trimmed); err == nil {
			return parsed.UTC()
		}
	}
	return time.Time{}
}

func MemoryFacets(user *model.User) (Facets, error) {
	if user == nil || user.ID == 0 {
		return Facets{}, ErrUserRequired
	}
	repos, err := scanDistinctStrings(
		"SELECT DISTINCT repo FROM memories WHERE user_id = ? AND deleted = ? AND repo <> '' ORDER BY repo ASC",
		user.ID, false,
	)
	if err != nil {
		return Facets{}, err
	}
	providerIDs, err := scanDistinctStrings(
		"SELECT DISTINCT provider FROM memories WHERE user_id = ? AND deleted = ? AND provider <> '' ORDER BY provider ASC",
		user.ID, false,
	)
	if err != nil {
		return Facets{}, err
	}
	providerSet := make(map[string]struct{}, len(providerIDs))
	for _, id := range providerIDs {
		providerSet[id] = struct{}{}
	}
	providers := make([]model.ProviderInfo, 0, len(providerIDs))
	for _, info := range model.SupportedProviders() {
		if _, ok := providerSet[info.ID]; ok {
			providers = append(providers, info)
		}
	}
	return Facets{
		Providers: providers,
		Repos:     repos,
	}, nil
}

func GetMemoryDetail(user *model.User, rawID string, repoConstraint string) (Detail, error) {
	if user == nil || user.ID == 0 {
		return Detail{}, ErrUserRequired
	}
	trimmedID := strings.TrimSpace(rawID)
	if trimmedID == "" {
		return Detail{}, ErrMemoryNotFound
	}
	var stored *model.Memory
	if numericID, err := strconv.ParseInt(trimmedID, 10, 64); err == nil && numericID > 0 {
		row, err := model.MemoryDB.ByID(numericID)
		if err != nil || row == nil || row.Deleted || row.UserID != user.ID {
			return Detail{}, ErrMemoryNotFound
		}
		stored = row
	} else {
		rows, err := model.MemoryDB.Where("user_id = ? AND public_id = ?", user.ID, trimmedID).Fetch(0, 1)
		if err != nil {
			return Detail{}, err
		}
		if len(rows) == 0 || rows[0].Deleted {
			return Detail{}, ErrMemoryNotFound
		}
		stored = rows[0]
	}

	if !common.RepoMatches(repoConstraint, stored.Repo, stored.RepoURL) {
		return Detail{}, ErrMemoryNotFound
	}

	content := stored.Content
	var resolvedLinks []ResolvedLink
	if stored.Kind == model.MemoryKindIndex {
		siblings, err := siblingMemories(stored)
		if err != nil {
			return Detail{}, err
		}
		content, resolvedLinks = ResolveIndexMarkdownLinks(stored.RelativePath, stored.Content, siblings)
	}

	detail := Detail{
		Summary:       summaryForMemory(stored),
		Content:       content,
		ContentHash:   stored.ContentHash,
		ResolvedLinks: resolvedLinks,
	}
	if stored.OriginProviderThreadID != "" && hasVisibleOriginThread(user.ID, stored.OriginProviderThreadID) {
		detail.OriginThreadURL = "/threads/" + stored.OriginProviderThreadID
	}
	return detail, nil
}

func hasVisibleOriginThread(userID int64, providerThreadID string) bool {
	if model.ThreadDB == nil || strings.TrimSpace(providerThreadID) == "" {
		return false
	}
	var count int
	err := model.ThreadDB.DB().QueryRowContext(
		context.Background(),
		"SELECT COUNT(1) FROM threads WHERE deleted = 0 AND provider_thread_id = ? AND (user_id = ? OR visibility = ?)",
		providerThreadID, userID, model.ThreadVisibilityUnlisted,
	).Scan(&count)
	return err == nil && count > 0
}

func ExportMarkdown(detail Detail) string {
	lines := []string{
		"# " + firstNonEmpty(detail.Title, detail.PublicID),
		"",
		"- Type: memory (" + firstNonEmpty(detail.Kind, model.MemoryKindTopic) + ")",
		"- Memory ID: " + detail.PublicID,
		"- Provider: " + detail.Provider,
	}
	if detail.Repo != "" {
		lines = append(lines, "- Repo: "+detail.Repo)
	}
	if detail.RelativePath != "" {
		lines = append(lines, "- Path: "+detail.RelativePath)
	}
	if detail.MemoryType != "" {
		lines = append(lines, "- Memory Type: "+detail.MemoryType)
	}
	if !detail.ContentUpdatedAt.IsZero() {
		lines = append(lines, "- Updated: "+detail.ContentUpdatedAt.UTC().Format(time.RFC3339))
	}
	if detail.OriginThreadURL != "" {
		lines = append(lines, "- Origin Thread: "+detail.OriginThreadURL)
	}
	lines = append(lines, "", "---", "", strings.TrimSpace(detail.Content))
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n"
}

func siblingMemories(stored *model.Memory) ([]*model.Memory, error) {
	if stored == nil {
		return nil, nil
	}
	repoKey := stored.RepoKey
	if repoKey == "" {
		repoKey = strings.ToLower(stored.Repo)
	}
	rows, err := model.MemoryDB.DB().QueryContext(
		context.Background(),
		"SELECT public_id, relative_path, title FROM memories WHERE user_id = ? AND repo_key = ? AND provider = ? AND source_id = ? AND deleted = 0",
		stored.UserID, repoKey, stored.Provider, stored.SourceID,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	siblings := []*model.Memory{}
	for rows.Next() {
		item := &model.Memory{}
		if err := rows.Scan(&item.PublicID, &item.RelativePath, &item.Title); err != nil {
			return nil, err
		}
		siblings = append(siblings, item)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return siblings, nil
}

var markdownLinkRE = regexp.MustCompile(`(!?)\[([^\]]*)\]\(([^)\r\n]+)\)`)

// ResolveIndexMarkdownLinks rewrites relative Markdown links in an index file
// to stable /memories/T-<uuid> URLs when the target sibling exists, while
// keeping unresolved or out-of-root links as plain text so early-arriving
// indexes preserve text and external paths never become clickable traversal URLs.
func ResolveIndexMarkdownLinks(indexRelPath string, markdown string, siblings []*model.Memory) (string, []ResolvedLink) {
	byPath := make(map[string]*model.Memory, len(siblings))
	for _, sibling := range siblings {
		if sibling == nil || sibling.Deleted {
			continue
		}
		byPath[sibling.RelativePath] = sibling
	}

	indexDir := path.Dir(indexRelPath)
	if indexDir == "." {
		indexDir = ""
	}
	resolvedByID := make(map[string]ResolvedLink)
	lines := strings.Split(markdown, "\n")
	inFence := false
	fenceChar := byte(0)

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			ch := trimmed[0]
			if !inFence {
				inFence = true
				fenceChar = ch
			} else if ch == fenceChar {
				inFence = false
				fenceChar = 0
			}
			continue
		}
		if inFence {
			continue
		}
		lines[i] = rewriteLinksOutsideInlineCode(line, func(segment string) string {
			return markdownLinkRE.ReplaceAllStringFunc(segment, func(match string) string {
				parts := markdownLinkRE.FindStringSubmatch(match)
				if len(parts) < 4 {
					return match
				}
				bang, label, rawTarget := parts[1], parts[2], strings.TrimSpace(parts[3])
				if bang == "!" {
					return match
				}
				target, titleSuffix := splitLinkTargetAndTitle(rawTarget)
				if isExternalOrInternalAllowedLink(target) {
					return match
				}
				if isDangerousOrAbsoluteTarget(target) {
					return label
				}
				targetPath, fragment := splitTargetFragment(target)
				if unescaped, err := url.PathUnescape(targetPath); err == nil {
					targetPath = unescaped
				}
				joined := targetPath
				if indexDir != "" {
					joined = path.Join(indexDir, targetPath)
				}
				cleanTarget, ok := CleanRelativePath(joined)
				if !ok {
					return label
				}
				sibling, found := byPath[cleanTarget]
				if !found {
					return label
				}
				url := "/memories/" + sibling.PublicID
				resolvedByID[sibling.PublicID] = ResolvedLink{
					RelativePath: sibling.RelativePath,
					PublicID:     sibling.PublicID,
					Title:        sibling.Title,
					URL:          url,
				}
				if titleSuffix != "" {
					return fmt.Sprintf("[%s](%s%s %s)", label, url, fragment, titleSuffix)
				}
				return fmt.Sprintf("[%s](%s%s)", label, url, fragment)
			})
		})
	}

	resolved := make([]ResolvedLink, 0, len(resolvedByID))
	for _, item := range resolvedByID {
		resolved = append(resolved, item)
	}
	sort.Slice(resolved, func(i, j int) bool {
		return resolved[i].RelativePath < resolved[j].RelativePath
	})
	return strings.Join(lines, "\n"), resolved
}

func rewriteLinksOutsideInlineCode(line string, transform func(string) string) string {
	if !strings.Contains(line, "`") {
		return transform(line)
	}
	var out strings.Builder
	i := 0
	for i < len(line) {
		tickIdx := strings.IndexByte(line[i:], '`')
		if tickIdx < 0 {
			out.WriteString(transform(line[i:]))
			break
		}
		out.WriteString(transform(line[i : i+tickIdx]))
		start := i + tickIdx
		ticks := 0
		for start+ticks < len(line) && line[start+ticks] == '`' {
			ticks++
		}
		delim := strings.Repeat("`", ticks)
		closeRel := strings.Index(line[start+ticks:], delim)
		if closeRel < 0 {
			out.WriteString(line[start:])
			break
		}
		end := start + ticks + closeRel + ticks
		out.WriteString(line[start:end])
		i = end
	}
	return out.String()
}

func splitLinkTargetAndTitle(raw string) (string, string) {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(trimmed, "<") {
		if end := strings.Index(trimmed, ">"); end > 0 {
			return strings.TrimSpace(trimmed[1:end]), strings.TrimSpace(trimmed[end+1:])
		}
	}
	if idx := strings.IndexAny(trimmed, " \t"); idx > 0 {
		return trimmed[:idx], strings.TrimSpace(trimmed[idx+1:])
	}
	return trimmed, ""
}

func splitTargetFragment(target string) (string, string) {
	beforeQuery, _, _ := strings.Cut(target, "?")
	cleanPath, fragment, hasFragment := strings.Cut(beforeQuery, "#")
	if hasFragment {
		return cleanPath, "#" + fragment
	}
	return cleanPath, ""
}

var (
	safeInternalResourceLinkRE = regexp.MustCompile(`^/(?:memories|threads)/[A-Za-z0-9_.-]+(?:#[^\s]*)?$`)
	validOriginThreadIDRE      = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,128}$`)
)

func isExternalOrInternalAllowedLink(target string) bool {
	trimmed := strings.TrimSpace(target)
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "http://") ||
		strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") ||
		strings.HasPrefix(lower, "#") {
		return true
	}
	if safeInternalResourceLinkRE.MatchString(trimmed) {
		base, _, _ := strings.Cut(trimmed, "#")
		seg := path.Base(base)
		return seg != "." && seg != ".."
	}
	return false
}

func isDangerousOrAbsoluteTarget(target string) bool {
	lower := strings.ToLower(strings.TrimSpace(target))
	if strings.HasPrefix(lower, "/") || strings.HasPrefix(lower, "\\") || strings.HasPrefix(lower, "~") {
		return true
	}
	if strings.Contains(lower, ":") {
		return true
	}
	return false
}

// CleanRelativePath validates and normalizes a relative Markdown path within a
// memory root. It rejects empty paths, absolute paths, traversal segments, and
// non-Markdown files.
func CleanRelativePath(raw string) (string, bool) {
	trimmed := strings.TrimSpace(strings.ReplaceAll(raw, "\\", "/"))
	if trimmed == "" || strings.HasPrefix(trimmed, "/") || strings.ContainsRune(trimmed, 0) {
		return "", false
	}
	for _, seg := range strings.Split(trimmed, "/") {
		if seg == ".." {
			return "", false
		}
	}
	cleaned := path.Clean(trimmed)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") || strings.HasPrefix(cleaned, "/") {
		return "", false
	}
	if !strings.HasSuffix(strings.ToLower(cleaned), ".md") {
		return "", false
	}
	return cleaned, true
}

func findByLogicalKey(userID int64, repo string, provider string, sourceID string, relPath string) (*model.Memory, error) {
	var id int64
	err := model.MemoryDB.DB().QueryRowContext(
		context.Background(),
		"SELECT id FROM memories WHERE user_id = ? AND deleted = 0 AND repo_key = ? AND provider = ? AND source_id = ? AND relative_path = ? LIMIT 1",
		userID, strings.ToLower(repo), provider, sourceID, relPath,
	).Scan(&id)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			return nil, nil
		}
		return nil, err
	}
	return model.MemoryDB.ByID(id)
}

func summaryForMemory(stored *model.Memory) Summary {
	updatedAt := stored.ContentUpdatedAt
	if updatedAt.IsZero() {
		updatedAt = stored.UpdatedAt
	}
	return Summary{
		ID:                     stored.ID,
		PublicID:               stored.PublicID,
		Repo:                   stored.Repo,
		RepoURL:                stored.RepoURL,
		Provider:               stored.Provider,
		SourceID:               stored.SourceID,
		RelativePath:           stored.RelativePath,
		Kind:                   stored.Kind,
		MemoryType:             stored.MemoryType,
		Title:                  stored.Title,
		Summary:                stored.Summary,
		OriginProviderThreadID: stored.OriginProviderThreadID,
		Visibility:             stored.Visibility,
		ContentUpdatedAt:       updatedAt,
		CreatedAt:              stored.CreatedAt,
		UpdatedAt:              stored.UpdatedAt,
		URL:                    "/memories/" + stored.PublicID,
	}
}

func normalizeOriginThreadID(raw string) string {
	value := strings.TrimSpace(raw)
	if value == "" {
		return ""
	}
	if !strings.HasPrefix(value, "T-") {
		value = "T-" + value
	}
	if !validOriginThreadIDRE.MatchString(value) || value == "T-." || value == "T-.." {
		return ""
	}
	return value
}

func newMemoryPublicID() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("T-%d", time.Now().UnixNano())
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("T-%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

func sha256Hex(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func stripFrontmatter(content string) string {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return normalized
	}
	rest := normalized[4:]
	idx := strings.Index(rest, "\n---\n")
	if idx >= 0 {
		return rest[idx+5:]
	}
	if strings.HasSuffix(rest, "\n---") {
		return ""
	}
	return normalized
}

func frontmatterField(content string, key string) string {
	normalized := strings.ReplaceAll(content, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return ""
	}
	rest := normalized[4:]
	endIdx := strings.Index(rest, "\n---")
	if endIdx < 0 {
		return ""
	}
	prefix := strings.ToLower(key) + ":"
	for _, line := range strings.Split(rest[:endIdx], "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(strings.ToLower(trimmed), prefix) {
			value := strings.TrimSpace(trimmed[len(prefix):])
			return strings.Trim(value, `"'`)
		}
	}
	return ""
}

func deriveTitle(content string, body string, relPath string) string {
	if name := frontmatterField(content, "name"); name != "" {
		return name
	}
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			heading := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
			if heading != "" {
				return heading
			}
		}
	}
	base := path.Base(relPath)
	return strings.TrimSuffix(base, path.Ext(base))
}

func deriveSummary(content string, body string, title string) string {
	if desc := frontmatterField(content, "description"); desc != "" {
		return desc
	}
	lines := make([]string, 0, 3)
	for _, line := range strings.Split(body, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") || trimmed == "---" {
			continue
		}
		lines = append(lines, trimmed)
		if len(lines) == 3 {
			break
		}
	}
	if len(lines) == 0 {
		return title
	}
	return strings.Join(lines, " ")
}

func buildSearchText(title, summary, repo, relPath, content string) string {
	parts := []string{title, summary, repo, relPath, content}
	return strings.ToLower(strings.Join(parts, "\n"))
}

func normalizeWhitespace(text string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(text)), " ")
}

func truncateRunes(text string, limit int) string {
	if limit <= 0 {
		return ""
	}
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit])
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if trimmed := strings.TrimSpace(value); trimmed != "" {
			return trimmed
		}
	}
	return ""
}

func searchTerms(raw string) []string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	terms := []string{}
	var current strings.Builder
	inQuote := false
	for _, r := range trimmed {
		switch {
		case r == '"':
			inQuote = !inQuote
		case !inQuote && r <= ' ':
			if current.Len() > 0 {
				terms = append(terms, current.String())
				current.Reset()
			}
		default:
			current.WriteRune(r)
		}
	}
	if current.Len() > 0 {
		terms = append(terms, current.String())
	}
	return terms
}

func escapeLike(value string) string {
	replacer := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`)
	return replacer.Replace(value)
}

func scanDistinctStrings(query string, args ...any) ([]string, error) {
	rows, err := model.MemoryDB.DB().QueryContext(context.Background(), query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	values := []string{}
	for rows.Next() {
		var value string
		if err := rows.Scan(&value); err != nil {
			return nil, err
		}
		values = append(values, value)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return values, nil
}
