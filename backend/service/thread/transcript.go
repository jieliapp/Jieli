package thread

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"

	"github.com/jieliapp/jieli/backend/model"
	"github.com/klauspost/compress/zstd"
)

const TranscriptPageLimit = 100
const transcriptByteLimit = 1 << 20

var ErrTranscriptChanged = errors.New("thread messages changed")

type TranscriptRequest struct {
	ThreadKey string
	ShareSlug string
	UserID    int64
	After     int
	Limit     int
	Revision  string
	Position  *int
}

type transcriptEntry struct {
	Position   int             `json:"position"`
	Size       uint64          `json:"size,omitempty"`
	Compressed bool            `json:"compressed,omitempty"`
	Message    json.RawMessage `json:"message,omitempty"`
}

type transcriptPage struct {
	Thread    *Detail           `json:"thread,omitempty"`
	Entries   []transcriptEntry `json:"entries"`
	Revision  string            `json:"revision"`
	NextAfter *int              `json:"next_after"`
}

func (request TranscriptRequest) resolve(ctx context.Context) (int64, string, error) {
	db := model.ThreadDB.DB()
	var id int64
	var err error
	switch {
	case request.ShareSlug != "":
		err = db.QueryRowContext(ctx, `SELECT id FROM threads WHERE share_slug=? AND visibility='unlisted' AND deleted=0`, request.ShareSlug).Scan(&id)
	default:
		if numeric, parseErr := strconv.ParseInt(request.ThreadKey, 10, 64); parseErr == nil && numeric > 0 {
			if request.UserID == 0 {
				return 0, "", ErrThreadNotFound
			}
			err = db.QueryRowContext(ctx, `SELECT id FROM threads WHERE id=? AND user_id=? AND deleted=0`, numeric, request.UserID).Scan(&id)
		} else {
			err = sql.ErrNoRows
			if request.UserID != 0 {
				err = db.QueryRowContext(ctx, `SELECT id FROM threads WHERE user_id=? AND provider_thread_id=? AND deleted=0 ORDER BY id LIMIT 1`, request.UserID, request.ThreadKey).Scan(&id)
			}
			if errors.Is(err, sql.ErrNoRows) {
				err = db.QueryRowContext(ctx, `SELECT min(id) FROM (SELECT id FROM threads WHERE provider_thread_id=? AND visibility='unlisted' AND deleted=0 LIMIT 2) HAVING count(*)=1`, request.ThreadKey).Scan(&id)
			}
		}
	}
	if errors.Is(err, sql.ErrNoRows) {
		return 0, "", ErrThreadNotFound
	}
	if err != nil {
		return 0, "", err
	}
	var revision int64
	err = db.QueryRowContext(ctx, `SELECT coalesce((SELECT revision FROM thread_message_revisions WHERE thread_id=?),0)`, id).Scan(&revision)
	return id, fmt.Sprintf("%d:%d", id, revision), err
}

func ReadTranscript(ctx context.Context, request TranscriptRequest) (any, error) {
	id, revision, err := request.resolve(ctx)
	if err != nil {
		return nil, err
	}
	if request.Revision != "" && request.Revision != revision {
		return nil, ErrTranscriptChanged
	}
	var result any
	if request.Position != nil {
		var blob []byte
		err = model.ThreadDB.DB().QueryRowContext(ctx, `SELECT raw_zstd FROM thread_messages WHERE thread_id=? AND position=? AND deleted=0`, id, *request.Position).Scan(&blob)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return nil, err
		}
		if err == nil {
			raw, err := model.DecompressRawJSON(blob)
			if err != nil {
				return nil, err
			}
			if !json.Valid([]byte(raw)) {
				return nil, errors.New("invalid stored message")
			}
			result = json.RawMessage(raw)
		}
	} else {
		page, err := readTranscriptPage(ctx, id, request.After, request.Limit)
		if err != nil {
			return nil, err
		}
		page.Revision = revision
		if request.After < 0 {
			detail, err := transcriptMetadata(ctx, id)
			if err != nil {
				return nil, err
			}
			page.Thread = &detail
		}
		result = page
	}
	_, current, err := request.resolve(ctx)
	if err != nil {
		return nil, err
	}
	if current != revision {
		return nil, ErrTranscriptChanged
	}
	if result == nil {
		return nil, ErrThreadNotFound
	}
	return result, nil
}

func transcriptMetadata(ctx context.Context, id int64) (Detail, error) {
	var stored model.Thread
	err := model.ThreadDB.DB().QueryRowContext(ctx, `SELECT id, user_id, provider, provider_thread_id,
		creator_user_id, title, visibility, share_slug, repo, repo_url, branch, env_json, source_url,
		agent_mode, meta_json, reasoning_effort, summary_stats_json, message_count, lines_added,
		lines_removed, files_changed, archived, created_at, updated_at FROM threads WHERE id=? AND deleted=0`, id).Scan(
		&stored.ID, &stored.UserID, &stored.Provider, &stored.ProviderThreadID, &stored.CreatorUserID,
		&stored.Title, &stored.Visibility, &stored.ShareSlug, &stored.Repo, &stored.RepoURL, &stored.Branch,
		&stored.EnvJSON, &stored.SourceURL, &stored.AgentMode, &stored.MetaJSON, &stored.ReasoningEffort,
		&stored.SummaryStatsJSON, &stored.MessageCount, &stored.LinesAdded, &stored.LinesRemoved,
		&stored.FilesChanged, &stored.Archived, &stored.CreatedAt, &stored.UpdatedAt)
	if err != nil {
		return Detail{}, err
	}
	labels, err := labelsForThread(id)
	if err != nil {
		return Detail{}, err
	}
	stats := changeStatsForStoredThread(&stored, nil)
	stored.SummaryStatsJSON = ""
	return detailWithPayload(&stored, labels, threadMessagePayload{Messages: json.RawMessage(`[]`), Stats: stats}), nil
}

func readTranscriptPage(ctx context.Context, id int64, after, limit int) (transcriptPage, error) {
	page := transcriptPage{Entries: []transcriptEntry{}}
	rows, err := model.ThreadDB.DB().QueryContext(ctx, `SELECT position, length(raw_zstd), CASE WHEN length(raw_zstd)<=? THEN raw_zstd END FROM thread_messages WHERE thread_id=? AND position>? AND deleted=0 ORDER BY position LIMIT ?`, transcriptByteLimit+4096, id, after, limit+1)
	if err != nil {
		return page, err
	}
	defer rows.Close()
	used := 0
	for rows.Next() {
		if len(page.Entries) == limit {
			page.NextAfter = &page.Entries[len(page.Entries)-1].Position
			break
		}
		var entry transcriptEntry
		var compressedBytes uint64
		var blob []byte
		if err := rows.Scan(&entry.Position, &compressedBytes, &blob); err != nil {
			return page, err
		}
		var header zstd.Header
		if blob == nil && compressedBytes > 0 {
			entry.Size = compressedBytes
			entry.Compressed = true
		} else if err := header.Decode(blob); err != nil {
			return page, err
		} else if header.HasFCS && header.FrameContentSize > transcriptByteLimit {
			entry.Size = header.FrameContentSize
		} else {
			raw, err := model.DecompressRawJSON(blob)
			if err != nil {
				return page, err
			}
			encoded, err := json.Marshal(json.RawMessage(raw))
			if err != nil {
				return page, err
			}
			if len(encoded) > transcriptByteLimit {
				entry.Size = uint64(len(raw))
			} else {
				entry.Message = encoded
			}
		}
		cost := len(entry.Message) + 64
		if len(page.Entries) > 0 && used+cost > transcriptByteLimit {
			page.NextAfter = &page.Entries[len(page.Entries)-1].Position
			break
		}
		page.Entries = append(page.Entries, entry)
		used += cost
	}
	return page, rows.Err()
}
