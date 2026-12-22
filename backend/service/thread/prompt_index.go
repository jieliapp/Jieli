package thread

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"
	"unicode"

	"github.com/burugo/thing"
	"github.com/jieliapp/jieli/backend/model"
)

type promptAnchor struct {
	Position int    `json:"position"`
	Preview  string `json:"preview"`
}

type indexedPrompt struct {
	promptAnchor
	Key string `json:"key"`
}

type promptIndex struct {
	anchors []indexedPrompt
	counts  map[string]int
}

func (index *promptIndex) add(position int, messageID string, content json.RawMessage) {
	const limit = 120
	preview := make([]rune, 0, limit)
	space, image := false, false
	addText := func(text string) {
		for _, char := range text {
			if len(preview) >= limit {
				break
			}
			if unicode.IsSpace(char) {
				space = true
				continue
			}
			if space && len(preview) > 0 {
				preview = append(preview, ' ')
				if len(preview) == limit {
					break
				}
			}
			preview = append(preview, char)
			space = false
		}
		space = true
	}
	var text string
	if json.Unmarshal(content, &text) == nil {
		addText(text)
	} else {
		var blocks []json.RawMessage
		if json.Unmarshal(content, &blocks) != nil {
			return
		}
		for _, raw := range blocks {
			if len(preview) == limit {
				break
			}
			if len(raw) > 0 && raw[0] == '"' && json.Unmarshal(raw, &text) == nil {
				addText(text)
				continue
			}
			var block struct {
				Type, Text string
				Source     struct{ URL string }
			}
			if json.Unmarshal(raw, &block) != nil {
				continue
			}
			switch block.Type {
			case "text":
				addText(block.Text)
			case "image":
				image = image || block.Source.URL != ""
			}
		}
	}
	if len(preview) == 0 && !image {
		return
	}
	label := strings.TrimRight(string(preview), " ")
	if label == "[Context automatically compacted]" {
		return
	}
	if label == "" {
		label = "Image attachment"
	}
	// Anonymous messages may repeat verbatim. Count only identical identities,
	// so adding unrelated messages before a prompt does not move its bookmark.
	key := "id:" + messageID
	// Some plugins derive IDs from log line or step numbers, which can move.
	if messageID == "" || strings.HasPrefix(messageID, "line-") || strings.HasPrefix(messageID, "user-event-") || strings.HasPrefix(messageID, "agy-step-") {
		normalized, _ := json.Marshal(content)
		key = "body:" + model.HashRawJSON(string(normalized))
	}
	index.counts[key]++
	index.anchors = append(index.anchors, indexedPrompt{promptAnchor{position, label}, key + ":" + strconv.Itoa(index.counts[key])})
}

func readPromptIndex(ctx context.Context, id int64, revision string) ([]indexedPrompt, error) {
	db := model.ThreadDB.DB()
	var cached string
	_, rev, _ := strings.Cut(revision, ":")
	err := db.QueryRowContext(ctx, `SELECT prompts FROM thread_prompt_indexes WHERE thread_id=? AND revision=?`, id, rev).Scan(&cached)
	if err == nil {
		var prompts []indexedPrompt
		if err := json.Unmarshal([]byte(cached), &prompts); err != nil {
			return nil, err
		}
		// Older indexes only held position and preview. Rebuild once on access.
		if len(prompts) == 0 || prompts[0].Key != "" {
			return prompts, nil
		}
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT position,provider_message_id,raw_zstd FROM thread_messages WHERE thread_id=? AND deleted=0 AND lower(role) IN ('user','human') ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	index := promptIndex{counts: make(map[string]int)}
	for rows.Next() {
		var position int
		var messageID sql.NullString
		var blob []byte
		if err := rows.Scan(&position, &messageID, &blob); err != nil {
			return nil, err
		}
		raw, err := model.DecompressRawJSON(blob)
		if err != nil {
			return nil, err
		}
		var message struct{ Content json.RawMessage }
		if err := json.Unmarshal([]byte(raw), &message); err != nil {
			return nil, err
		}
		index.add(position, messageID.String, message.Content)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(index.anchors)
	if err != nil {
		return nil, err
	}
	err = thing.Transaction(ctx, func(tx *thing.TxSession) error {
		_, err := tx.Exec(`INSERT INTO thread_prompt_indexes(thread_id,revision,prompts) SELECT id,?,? FROM threads WHERE id=? AND deleted=0 AND coalesce((SELECT revision FROM thread_message_revisions WHERE thread_id=threads.id),0)=CAST(? AS INTEGER) ON CONFLICT(thread_id) DO UPDATE SET revision=excluded.revision,prompts=excluded.prompts WHERE thread_prompt_indexes.prompts<>excluded.prompts OR thread_prompt_indexes.revision<>excluded.revision`, rev, string(encoded), id, rev)
		tx.Touch("thread_prompt_indexes")
		return err
	})
	return index.anchors, err
}
