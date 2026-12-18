package cmd

import (
	"github.com/getfider/fider/app/models/entity"
)

type AddNewComment struct {
	Post        *entity.Post
	ParentID    *int
	Content     string
	IsInternal  bool
	IsAnonymous bool

	Result *entity.Comment
}

type UpdateComment struct {
	CommentID int
	Content   string
}

type DeleteComment struct {
	CommentID int
}
