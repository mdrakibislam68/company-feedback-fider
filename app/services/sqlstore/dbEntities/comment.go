package dbEntities

import (
	"context"
	"encoding/json"
	"time"

	"github.com/getfider/fider/app"
	"github.com/getfider/fider/app/models/entity"
	"github.com/getfider/fider/app/models/enum"
	"github.com/getfider/fider/app/pkg/dbx"
)

type Comment struct {
	ID             int            `db:"id"`
	ParentID       dbx.NullInt    `db:"parent_id"`
	Content        string         `db:"content"`
	CreatedAt      time.Time      `db:"created_at"`
	User           *User          `db:"user"`
	Attachments    []string       `db:"attachment_bkeys"`
	EditedAt       dbx.NullTime   `db:"edited_at"`
	EditedBy       *User          `db:"edited_by"`
	ReactionCounts dbx.NullString `db:"reaction_counts"`
	IsApproved     bool           `db:"is_approved"`
	IsInternal     bool           `db:"is_internal"`
	IsAnonymous    bool           `db:"is_anonymous"`
}

func (c *Comment) ToModel(ctx context.Context) *entity.Comment {
	rawUser := c.User.ToModel(ctx)
	authorID := 0
	if rawUser != nil {
		authorID = rawUser.ID
	}

	viewer, _ := ctx.Value(app.UserCtxKey).(*entity.User)
	isMine := viewer != nil && authorID > 0 && viewer.ID == authorID

	anonAvatarURL := buildAvatarURL(ctx, enum.AvatarTypeLetter, 0, "Anonymous", "")
	displayUser := rawUser
	if c.IsAnonymous {
		displayUser = entity.AnonymousUser(anonAvatarURL)
	}

	comment := &entity.Comment{
		ID:          c.ID,
		Content:     c.Content,
		CreatedAt:   c.CreatedAt,
		User:        displayUser,
		AuthorID:    authorID,
		Attachments: c.Attachments,
		IsApproved:  c.IsApproved,
		IsInternal:  c.IsInternal,
		IsAnonymous: c.IsAnonymous,
		IsMine:      isMine,
	}
	if c.ParentID.Valid {
		parentID := int(c.ParentID.Int64)
		comment.ParentID = &parentID
	}
	if c.EditedAt.Valid {
		editedBy := c.EditedBy.ToModel(ctx)
		if c.IsAnonymous && editedBy != nil && editedBy.ID == authorID {
			editedBy = entity.AnonymousUser(anonAvatarURL)
		}
		comment.EditedBy = editedBy
		comment.EditedAt = &c.EditedAt.Time
	}

	if c.ReactionCounts.Valid {
		_ = json.Unmarshal([]byte(c.ReactionCounts.String), &comment.ReactionCounts)
	}
	return comment
}
