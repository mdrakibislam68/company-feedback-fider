package apiv1_test

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/getfider/fider/app"
	"github.com/getfider/fider/app/handlers/apiv1"
	"github.com/getfider/fider/app/models/cmd"
	"github.com/getfider/fider/app/models/entity"
	"github.com/getfider/fider/app/models/enum"
	"github.com/getfider/fider/app/models/query"
	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/pkg/bus"
	"github.com/getfider/fider/app/pkg/mock"
)

func TestCreatePostHandler_AnonymousSkipsAutoVote(t *testing.T) {
	RegisterT(t)

	var newPost *cmd.AddNewPost
	voteCalled := false
	bus.AddHandler(func(ctx context.Context, c *cmd.AddNewPost) error {
		newPost = c
		c.Result = &entity.Post{
			ID:          1,
			Number:      1,
			Title:       c.Title,
			Slug:        "anonymous-report-abc123",
			Description: c.Description,
			IsPrivate:   c.IsPrivate,
			IsAnonymous: c.IsAnonymous,
			IsApproved:  true,
		}
		return nil
	})
	bus.AddHandler(func(ctx context.Context, q *query.GetPostBySlug) error { return app.ErrNotFound })
	bus.AddHandler(func(ctx context.Context, c *cmd.SetAttachments) error { return nil })
	bus.AddHandler(func(ctx context.Context, c *cmd.UploadImages) error { return nil })
	bus.AddHandler(func(ctx context.Context, c *cmd.AddVote) error {
		voteCalled = true
		return nil
	})

	code, _ := mock.NewServer().
		OnTenant(mock.DemoTenant).
		AsUser(mock.AryaStark).
		ExecutePost(apiv1.CreatePost(), `{ "title": "Anonymous feedback on workflow", "isPrivate": true, "isAnonymous": true }`)

	Expect(code).Equals(http.StatusOK)
	Expect(newPost.IsPrivate).IsTrue()
	Expect(newPost.IsAnonymous).IsTrue()
	Expect(voteCalled).IsFalse()
}

func TestPostCommentHandler_InternalNotesAuthorizationAndThreading(t *testing.T) {
	RegisterT(t)

	post := &entity.Post{ID: 1, Number: 1, Title: "Office AC broken", IsApproved: true}
	internalParent := &entity.Comment{ID: 10, Content: "Internal triage note", IsApproved: true, IsInternal: true, User: mock.JonSnow}

	var createdComment *cmd.AddNewComment
	bus.AddHandler(func(ctx context.Context, q *query.GetPostByNumber) error {
		q.Result = post
		return nil
	})
	bus.AddHandler(func(ctx context.Context, q *query.GetCommentByID) error {
		if q.CommentID == internalParent.ID {
			q.Result = internalParent
			return nil
		}
		return app.ErrNotFound
	})
	bus.AddHandler(func(ctx context.Context, c *cmd.UploadImages) error { return nil })
	bus.AddHandler(func(ctx context.Context, c *cmd.SetAttachments) error { return nil })
	bus.AddHandler(func(ctx context.Context, c *cmd.AddNewComment) error {
		createdComment = c
		c.Result = &entity.Comment{ID: 11, Content: c.Content, IsInternal: c.IsInternal, IsAnonymous: c.IsAnonymous, IsApproved: true, User: mock.JonSnow}
		return nil
	})

	// Regular visitor CANNOT create an internal note
	code, _ := mock.NewServer().
		OnTenant(mock.DemoTenant).
		AsUser(mock.AryaStark).
		AddParam("number", "1").
		ExecutePost(apiv1.PostComment(), `{ "content": "Trying to post internal note", "isInternal": true }`)
	Expect(code).Equals(http.StatusForbidden)

	// Staff CANNOT post a public reply under an internal note
	code, _ = mock.NewServer().
		OnTenant(mock.DemoTenant).
		AsUser(mock.JonSnow).
		AddParam("number", "1").
		ExecutePost(apiv1.PostComment(), `{ "content": "Public reply to internal", "parentId": 10, "isInternal": false }`)
	Expect(code).Equals(http.StatusBadRequest)

	// Staff CAN post an internal reply under an internal note
	code, _ = mock.NewServer().
		OnTenant(mock.DemoTenant).
		AsUser(mock.JonSnow).
		AddParam("number", "1").
		ExecutePost(apiv1.PostComment(), `{ "content": "Internal reply", "parentId": 10, "isInternal": true }`)
	Expect(code).Equals(http.StatusOK)
	Expect(createdComment.IsInternal).IsTrue()
}

func TestUpdateAndEdit_AnonymousAuthorStillAuthorized(t *testing.T) {
	RegisterT(t)

	anonPost := &entity.Post{
		ID:          1,
		Number:      1,
		Title:       "Anonymous suggestion title",
		Slug:        "anonymous-suggestion-title",
		CreatedAt:   time.Now().UTC(),
		User:        entity.AnonymousUser(""),
		AuthorID:    mock.AryaStark.ID,
		IsAnonymous: true,
		IsApproved:  true,
	}
	anonComment := &entity.Comment{
		ID:          5,
		Content:     "Anonymous comment",
		User:        entity.AnonymousUser(""),
		AuthorID:    mock.AryaStark.ID,
		IsAnonymous: true,
		IsApproved:  true,
	}

	bus.AddHandler(func(ctx context.Context, q *query.GetPostByNumber) error {
		q.Result = anonPost
		return nil
	})
	bus.AddHandler(func(ctx context.Context, q *query.GetPostByID) error {
		q.Result = anonPost
		return nil
	})
	bus.AddHandler(func(ctx context.Context, q *query.GetPostBySlug) error { return app.ErrNotFound })
	bus.AddHandler(func(ctx context.Context, q *query.GetCommentByID) error {
		q.Result = anonComment
		return nil
	})
	bus.AddHandler(func(ctx context.Context, c *cmd.UploadImages) error { return nil })
	bus.AddHandler(func(ctx context.Context, c *cmd.SetAttachments) error { return nil })
	bus.AddHandler(func(ctx context.Context, c *cmd.UpdatePost) error {
		c.Result = anonPost
		return nil
	})
	bus.AddHandler(func(ctx context.Context, c *cmd.UpdateComment) error { return nil })
	bus.AddHandler(func(ctx context.Context, c *cmd.DeleteComment) error { return nil })

	// Real author (Arya) can edit her anonymous post
	code, _ := mock.NewServer().
		OnTenant(mock.DemoTenant).
		AsUser(mock.AryaStark).
		AddParam("number", "1").
		ExecutePost(apiv1.UpdatePost(), `{ "title": "Updated anonymous title", "description": "Updated" }`)
	Expect(code).Equals(http.StatusOK)

	// Real author (Arya) can edit & delete her anonymous comment
	code, _ = mock.NewServer().
		OnTenant(mock.DemoTenant).
		AsUser(mock.AryaStark).
		AddParam("number", "1").
		AddParam("id", "5").
		ExecutePost(apiv1.UpdateComment(), `{ "content": "Updated anonymous comment" }`)
	Expect(code).Equals(http.StatusOK)

	code, _ = mock.NewServer().
		OnTenant(mock.DemoTenant).
		AsUser(mock.AryaStark).
		AddParam("number", "1").
		AddParam("id", "5").
		ExecutePost(apiv1.DeleteComment(), `{}`)
	Expect(code).Equals(http.StatusOK)
}

func TestSetResponse_BlocksCrossVisibilityDuplicateMerge(t *testing.T) {
	RegisterT(t)

	privatePost := &entity.Post{ID: 1, Number: 1, Title: "Private HR issue", IsPrivate: true, Status: enum.PostOpen}
	publicPost := &entity.Post{ID: 2, Number: 2, Title: "Public suggestion", IsPrivate: false, Status: enum.PostOpen}

	bus.AddHandler(func(ctx context.Context, q *query.GetPostByNumber) error {
		if q.Number == 1 {
			q.Result = privatePost
			return nil
		}
		if q.Number == 2 {
			q.Result = publicPost
			return nil
		}
		return app.ErrNotFound
	})

	// Merging private post #1 into public post #2 MUST fail
	code, _ := mock.NewServer().
		OnTenant(mock.DemoTenant).
		AsUser(mock.JonSnow).
		AddParam("number", "1").
		ExecutePost(apiv1.SetResponse(), `{ "status": "duplicate", "originalNumber": 2 }`)
	Expect(code).Equals(http.StatusBadRequest)
}

func TestModeration_BlocksTrustOrBlockOnAnonymousSubmissions(t *testing.T) {
	RegisterT(t)

	anonPost := &entity.Post{ID: 1, Number: 1, IsAnonymous: true, IsApproved: false, User: entity.AnonymousUser(""), AuthorID: mock.AryaStark.ID}
	anonComment := &entity.Comment{ID: 2, IsAnonymous: true, IsApproved: false, User: entity.AnonymousUser(""), AuthorID: mock.AryaStark.ID}

	bus.AddHandler(func(ctx context.Context, q *query.GetPostByID) error {
		q.Result = anonPost
		return nil
	})
	bus.AddHandler(func(ctx context.Context, q *query.GetCommentByID) error {
		q.Result = anonComment
		return nil
	})

	code, _ := mock.NewServer().OnTenant(mock.DemoTenant).AsUser(mock.JonSnow).AddParam("id", "1").ExecutePost(apiv1.DeclinePostAndBlock(), `{}`)
	Expect(code).Equals(http.StatusBadRequest)

	code, _ = mock.NewServer().OnTenant(mock.DemoTenant).AsUser(mock.JonSnow).AddParam("id", "1").ExecutePost(apiv1.ApprovePostAndVerify(), `{}`)
	Expect(code).Equals(http.StatusBadRequest)

	code, _ = mock.NewServer().OnTenant(mock.DemoTenant).AsUser(mock.JonSnow).AddParam("id", "2").ExecutePost(apiv1.DeclineCommentAndBlock(), `{}`)
	Expect(code).Equals(http.StatusBadRequest)

	code, _ = mock.NewServer().OnTenant(mock.DemoTenant).AsUser(mock.JonSnow).AddParam("id", "2").ExecutePost(apiv1.ApproveCommentAndVerify(), `{}`)
	Expect(code).Equals(http.StatusBadRequest)
}

func TestGuestNoLoginHandlers_CreatePostAndComment(t *testing.T) {
	RegisterT(t)

	var newPost *cmd.AddNewPost
	var newComment *cmd.AddNewComment
	voteCalled := false
	bus.AddHandler(func(ctx context.Context, c *cmd.AddNewPost) error {
		newPost = c
		c.Result = &entity.Post{ID: 1, Number: 1, Title: c.Title, Slug: "guest-post", IsPrivate: c.IsPrivate, IsAnonymous: c.IsAnonymous, IsApproved: true}
		return nil
	})
	bus.AddHandler(func(ctx context.Context, q *query.GetPostBySlug) error { return app.ErrNotFound })
	bus.AddHandler(func(ctx context.Context, q *query.GetPostByNumber) error {
		q.Result = &entity.Post{ID: 1, Number: 1, Title: "Guest post", IsApproved: true}
		return nil
	})
	bus.AddHandler(func(ctx context.Context, c *cmd.UploadImages) error { return nil })
	bus.AddHandler(func(ctx context.Context, c *cmd.SetAttachments) error { return nil })
	bus.AddHandler(func(ctx context.Context, c *cmd.AddVote) error {
		voteCalled = true
		return nil
	})
	bus.AddHandler(func(ctx context.Context, c *cmd.AddNewComment) error {
		newComment = c
		c.Result = &entity.Comment{ID: 2, Content: c.Content, IsAnonymous: c.IsAnonymous, IsInternal: c.IsInternal, IsApproved: true}
		return nil
	})

	// Unauthenticated guest creates post -> forced anonymous, skips auto-vote
	code, _ := mock.NewServer().
		OnTenant(mock.DemoTenant).
		ExecutePost(apiv1.CreatePost(), `{ "title": "Guest no-login submission", "isPrivate": true }`)
	Expect(code).Equals(http.StatusOK)
	Expect(newPost.IsPrivate).IsTrue()
	Expect(newPost.IsAnonymous).IsTrue()
	Expect(voteCalled).IsFalse()

	// Unauthenticated guest posts public comment -> forced anonymous, not internal
	code, _ = mock.NewServer().
		OnTenant(mock.DemoTenant).
		AddParam("number", "1").
		ExecutePost(apiv1.PostComment(), `{ "content": "Guest anonymous comment" }`)
	Expect(code).Equals(http.StatusOK)
	Expect(newComment.IsAnonymous).IsTrue()
	Expect(newComment.IsInternal).IsFalse()

	// Unauthenticated guest CANNOT post internal note
	code, _ = mock.NewServer().
		OnTenant(mock.DemoTenant).
		AddParam("number", "1").
		ExecutePost(apiv1.PostComment(), `{ "content": "Trying internal as guest", "isInternal": true }`)
	Expect(code).Equals(http.StatusForbidden)
}
