package model

import (
	"time"

	"github.com/burugo/thing"
)

const (
	MemoryKindTopic          = "topic"
	MemoryKindIndex          = "index"
	MemoryKindSessionSummary = "session_summary"
	MemoryVisibilityPrivate  = "private"
)

func IsSupportedMemoryKind(kind string) bool {
	switch kind {
	case MemoryKindTopic, MemoryKindIndex, MemoryKindSessionSummary:
		return true
	default:
		return false
	}
}

type Memory struct {
	thing.BaseModel
	PublicID               string    `json:"public_id" db:"public_id,unique:uniq_memories_public_id"`
	UserID                 int64     `json:"user_id" db:"user_id,index"`
	Repo                   string    `json:"repo" db:"repo,index"`
	RepoKey                string    `json:"-" db:"repo_key,index,default:''"`
	RepoURL                string    `json:"repo_url" db:"repo_url"`
	Provider               string    `json:"provider" db:"provider,index"`
	SourceID               string    `json:"source_id" db:"source_id,index"`
	RelativePath           string    `json:"relative_path" db:"relative_path"`
	Kind                   string    `json:"kind" db:"kind,index,default:'topic'"`
	MemoryType             string    `json:"memory_type" db:"memory_type,default:''"`
	Title                  string    `json:"title" db:"title"`
	Summary                string    `json:"summary" db:"summary,default:''"`
	Content                string    `json:"content" db:"content"`
	ContentHash            string    `json:"content_hash" db:"content_hash"`
	OriginProviderThreadID string    `json:"origin_provider_thread_id" db:"origin_provider_thread_id,index,default:''"`
	Visibility             string    `json:"visibility" db:"visibility,index,default:'private'"`
	SourceUpdatedAtMS      int64     `json:"source_updated_at_ms" db:"source_updated_at_ms,default:0"`
	ContentUpdatedAt       time.Time `json:"content_updated_at" db:"content_updated_at,index"`
	ContentUpdatedAtMS     int64     `json:"content_updated_at_ms" db:"content_updated_at_ms,index,default:0"`
	SearchText             string    `json:"-" db:"search_text,default:''"`
}

var MemoryDB *thing.Thing[*Memory]

func (Memory) TableName() string {
	return "memories"
}
