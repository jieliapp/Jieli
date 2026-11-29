package thread

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"unicode"

	"github.com/jieliapp/jieli/backend/model"
)

type promptAnchor struct {
	Position int    `json:"position"`
	Preview  string `json:"preview"`
}

func appendPrompt(anchors []promptAnchor, position int, content json.RawMessage) []promptAnchor {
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
			return anchors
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
		return anchors
	}
	label := strings.TrimRight(string(preview), " ")
	if label == "" {
		label = "Image attachment"
	}
	return append(anchors, promptAnchor{position, label})
}

func readPromptIndex(ctx context.Context, id int64, revision string) (json.RawMessage, error) {
	db := model.ThreadDB.DB()
	var cached string
	_, rev, _ := strings.Cut(revision, ":")
	err := db.QueryRowContext(ctx, `SELECT prompts FROM thread_prompt_indexes WHERE thread_id=? AND revision=?`, id, rev).Scan(&cached)
	if err == nil {
		return json.RawMessage(cached), nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}
	rows, err := db.QueryContext(ctx, `SELECT position,raw_zstd FROM thread_messages WHERE thread_id=? AND deleted=0 AND lower(role) IN ('user','human') ORDER BY position`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	anchors := []promptAnchor{}
	for rows.Next() {
		var position int
		var blob []byte
		if err := rows.Scan(&position, &blob); err != nil {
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
		anchors = appendPrompt(anchors, position, message.Content)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(anchors)
	if err != nil {
		return nil, err
	}
	_, err = db.ExecContext(ctx, `INSERT INTO thread_prompt_indexes(thread_id,revision,prompts) SELECT id,?,? FROM threads WHERE id=? AND deleted=0 AND coalesce((SELECT revision FROM thread_message_revisions WHERE thread_id=threads.id),0)=CAST(? AS INTEGER) ON CONFLICT(thread_id) DO UPDATE SET revision=excluded.revision,prompts=excluded.prompts WHERE revision<>excluded.revision`, rev, string(encoded), id, rev)
	return encoded, err
}
