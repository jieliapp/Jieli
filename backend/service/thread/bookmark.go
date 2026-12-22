package thread

import (
	"context"
	"strings"

	"github.com/burugo/thing"
	"github.com/jieliapp/jieli/backend/model"
)

type readerPrompt struct {
	promptAnchor
	Bookmarked bool `json:"bookmarked,omitempty"`
}

// The shared prompt index must never contain a reader's personal marks.
func readerPrompts(ctx context.Context, id int64, revision string, userID int64) ([]readerPrompt, error) {
	prompts, err := readPromptIndex(ctx, id, revision)
	if err != nil {
		return nil, err
	}
	marked := make(map[string]bool)
	if userID != 0 {
		rows, err := model.PromptBookmarkDB.WithContext(ctx).Where("thread_id = ? AND user_id = ?", id, userID).All()
		if err != nil {
			return nil, err
		}
		for _, row := range rows {
			marked[row.PromptKey] = true
		}
	}
	result := make([]readerPrompt, len(prompts))
	for i, p := range prompts {
		result[i] = readerPrompt{p.promptAnchor, marked[p.Key]}
	}
	return result, nil
}

func SetPromptBookmark(ctx context.Context, request TranscriptRequest, position int, enabled bool) error {
	if request.UserID == 0 || request.ShareSlug != "" {
		return ErrThreadNotFound
	}
	id, revision, err := request.resolve(ctx)
	if err != nil {
		return err
	}
	if revision != request.Revision {
		return ErrTranscriptChanged
	}
	prompts, err := readPromptIndex(ctx, id, revision)
	if err != nil {
		return err
	}
	_, rev, _ := strings.Cut(revision, ":")
	for _, p := range prompts {
		if p.Position != position {
			continue
		}
		return thing.Transaction(ctx, func(tx *thing.TxSession) error {
			// Check the indexed revision and visibility in the write transaction.
			threads, err := thing.UseTx[*model.Thread](tx)
			if err != nil {
				return err
			}
			count, err := threads.Where(`id = ? AND (user_id = ? OR visibility = ?) AND
                COALESCE((SELECT revision FROM thread_message_revisions WHERE thread_id = threads.id), 0) = CAST(? AS BIGINT)`,
				id, request.UserID, "unlisted", rev).Count()
			if err != nil {
				return err
			}
			if count != 1 {
				return ErrTranscriptChanged
			}
			bookmarks, err := thing.UseTx[*model.PromptBookmark](tx)
			if err != nil {
				return err
			}
			rows, err := bookmarks.Where("thread_id = ? AND user_id = ? AND prompt_key = ?", id, request.UserID, p.Key).Fetch(0, 1)
			if err != nil {
				return err
			}
			if enabled == (len(rows) > 0) {
				return nil
			}
			if enabled {
				return bookmarks.Save(&model.PromptBookmark{ThreadID: id, UserID: request.UserID, PromptKey: p.Key})
			}
			return bookmarks.Delete(rows[0])
		})
	}
	return ErrThreadNotFound
}
