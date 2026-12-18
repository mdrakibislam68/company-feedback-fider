package entity

import (
	"time"
)

type ReactionCounts struct {
	Emoji      string `json:"emoji"`
	Count      int    `json:"count"`
	IncludesMe bool   `json:"includesMe"`
}

// Comment represents an user comment on an post
type Comment struct {
	ID             int              `json:"id"`
	ParentID       *int             `json:"parentId,omitempty"`
	Content        string           `json:"content"`
	CreatedAt      time.Time        `json:"createdAt"`
	User           *User            `json:"user"`
	AuthorID       int              `json:"-"`
	Attachments    []string         `json:"attachments,omitempty"`
	EditedAt       *time.Time       `json:"editedAt,omitempty"`
	EditedBy       *User            `json:"editedBy,omitempty"`
	ReactionCounts []ReactionCounts `json:"reactionCounts,omitempty"`
	IsApproved     bool             `json:"isApproved"`
	IsInternal     bool             `json:"isInternal"`
	IsAnonymous    bool             `json:"isAnonymous"`
	IsMine         bool             `json:"isMine,omitempty"`
}

// EffectiveAuthorID returns the real author's user ID even when User is masked for anonymity
func (c *Comment) EffectiveAuthorID() int {
	if c.AuthorID > 0 {
		return c.AuthorID
	}
	if c.User != nil {
		return c.User.ID
	}
	return 0
}
