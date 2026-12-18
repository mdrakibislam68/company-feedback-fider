package tasks_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/getfider/fider/app/models/cmd"
	"github.com/getfider/fider/app/models/entity"
	"github.com/getfider/fider/app/models/enum"
	"github.com/getfider/fider/app/models/query"
	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/pkg/bus"
	"github.com/getfider/fider/app/pkg/mock"
	"github.com/getfider/fider/app/services/email/emailmock"
	"github.com/getfider/fider/app/tasks"
)

func TestInternalCommentTask_NotifiesOnlyStaffAndSkipsWebhook(t *testing.T) {
	RegisterT(t)
	bus.Init(emailmock.Service{})

	otherVisitor := &entity.User{ID: 99, Name: "Regular Employee", Email: "emp@got.com", Role: enum.RoleVisitor}
	collaborator := &entity.User{ID: 50, Name: "HR Lead", Email: "hr@got.com", Role: enum.RoleCollaborator}

	notifiedUsers := []*entity.User{}
	bus.AddHandler(func(ctx context.Context, c *cmd.AddNewNotification) error {
		notifiedUsers = append(notifiedUsers, c.User)
		return nil
	})
	bus.AddHandler(func(ctx context.Context, q *query.GetActiveSubscribers) error {
		q.Result = []*entity.User{mock.JonSnow, collaborator, mock.AryaStark, otherVisitor}
		return nil
	})
	webhookTriggered := false
	bus.AddHandler(func(ctx context.Context, c *cmd.TriggerWebhooks) error {
		webhookTriggered = true
		return nil
	})

	post := &entity.Post{ID: 1, Number: 1, Title: "Office Wi-Fi", Slug: "office-wi-fi", User: mock.AryaStark, AuthorID: mock.AryaStark.ID, IsApproved: true}
	note := &entity.Comment{ID: 2, Content: "Checking with IT vendor", User: mock.JonSnow, AuthorID: mock.JonSnow.ID, IsApproved: true, IsInternal: true}

	err := mock.NewWorker().OnTenant(mock.DemoTenant).AsUser(mock.JonSnow).WithBaseURL("http://domain.com").Execute(tasks.NotifyAboutNewComment(note, post))
	Expect(err).IsNil()
	Expect(webhookTriggered).IsFalse()

	// Only collaborator (HR Lead) notified — NEVER post author (Arya) or other regular employee
	Expect(notifiedUsers).HasLen(1)
	Expect(notifiedUsers[0].ID).Equals(collaborator.ID)
	Expect(emailmock.MessageHistory).HasLen(1)
	Expect(emailmock.MessageHistory[0].To).HasLen(1)
	Expect(emailmock.MessageHistory[0].To[0].Address).Equals(collaborator.Email)
}

func TestPrivatePostTasks_NotifiesStaffAndAuthorOnlyAndSkipsWebhooks(t *testing.T) {
	RegisterT(t)
	bus.Init(emailmock.Service{})

	otherVisitor := &entity.User{ID: 99, Name: "Other Employee", Email: "other@got.com", Role: enum.RoleVisitor}
	collaborator := &entity.User{ID: 50, Name: "HR Lead", Email: "hr@got.com", Role: enum.RoleCollaborator}

	notifiedIDs := []int{}
	bus.AddHandler(func(ctx context.Context, c *cmd.AddNewNotification) error {
		notifiedIDs = append(notifiedIDs, c.User.ID)
		return nil
	})
	bus.AddHandler(func(ctx context.Context, q *query.GetActiveSubscribers) error {
		q.Result = []*entity.User{mock.JonSnow, collaborator, mock.AryaStark, otherVisitor}
		return nil
	})
	webhookTriggered := false
	bus.AddHandler(func(ctx context.Context, c *cmd.TriggerWebhooks) error {
		webhookTriggered = true
		return nil
	})

	privPost := &entity.Post{
		ID:          1,
		Number:      1,
		Title:       "Private HR issue",
		Slug:        "private-hr-issue-a1b2c3",
		Description: "Sensitive",
		User:        entity.AnonymousUser(""),
		AuthorID:    mock.AryaStark.ID,
		IsApproved:  true,
		IsPrivate:   true,
		IsAnonymous: true,
		Status:      enum.PostPlanned,
		Response: &entity.PostResponse{
			RespondedAt: time.Now(),
			Text:        "We are looking into this.",
			User:        mock.JonSnow,
		},
	}

	// 1. New private anonymous post -> only staff notified, no webhook, no real name in email
	err := mock.NewWorker().OnTenant(mock.DemoTenant).AsUser(mock.AryaStark).WithBaseURL("http://domain.com").Execute(tasks.NotifyAboutNewPost(privPost))
	Expect(err).IsNil()
	Expect(webhookTriggered).IsFalse()
	Expect(notifiedIDs).HasLen(2) // Jon + collaborator only (NOT otherVisitor, NOT author)
	Expect(emailmock.MessageHistory).HasLen(1)
	Expect(emailmock.MessageHistory[0].From.Name).Equals("Anonymous")
	Expect(emailmock.MessageHistory[0].Props["userName"]).Equals("Anonymous")

	// 2. Status change on private anonymous post -> notifies collaborator AND anonymous real author (Arya), NEVER otherVisitor, NO webhook
	notifiedIDs = nil
	emailmock.MessageHistory = nil
	err = mock.NewWorker().OnTenant(mock.DemoTenant).AsUser(mock.JonSnow).WithBaseURL("http://domain.com").Execute(tasks.NotifyAboutStatusChange(privPost, enum.PostOpen))
	Expect(err).IsNil()
	Expect(webhookTriggered).IsFalse()
	Expect(notifiedIDs).HasLen(2) // collaborator + Arya (the real author)
	for _, id := range notifiedIDs {
		Expect(id).NotEquals(otherVisitor.ID)
	}
}

func TestAnonymousComment_MasksNotificationsAndStillNotifiesOnReply(t *testing.T) {
	RegisterT(t)
	bus.Init(emailmock.Service{})

	notifications := []*cmd.AddNewNotification{}
	bus.AddHandler(func(ctx context.Context, c *cmd.AddNewNotification) error {
		notifications = append(notifications, c)
		return nil
	})
	bus.AddHandler(func(ctx context.Context, q *query.GetActiveSubscribers) error {
		q.Result = []*entity.User{mock.JonSnow, mock.AryaStark}
		return nil
	})
	bus.AddHandler(func(ctx context.Context, q *query.GetMentionNotifications) error {
		q.Result = nil
		return nil
	})
	bus.AddHandler(func(ctx context.Context, c *cmd.AddMentionNotification) error { return nil })

	var capturedWebhook *cmd.TriggerWebhooks
	bus.AddHandler(func(ctx context.Context, c *cmd.TriggerWebhooks) error {
		capturedWebhook = c
		return nil
	})

	post := &entity.Post{ID: 1, Number: 1, Title: "Better coffee", Slug: "better-coffee", User: mock.JonSnow, AuthorID: mock.JonSnow.ID, IsApproved: true}
	anonComment := &entity.Comment{
		ID:          20,
		Content:     "Please add oat milk",
		User:        entity.AnonymousUser(""),
		AuthorID:    mock.AryaStark.ID,
		IsApproved:  true,
		IsAnonymous: true,
	}

	// 1. Arya posts an anonymous comment -> Jon receives masked notification, email, and webhook
	err := mock.NewWorker().OnTenant(mock.DemoTenant).AsUser(mock.AryaStark).WithBaseURL("http://domain.com").Execute(tasks.NotifyAboutNewComment(anonComment, post))
	Expect(err).IsNil()
	Expect(notifications).HasLen(1)
	Expect(notifications[0].IsAnonymous).IsTrue()
	Expect(strings.Contains(notifications[0].Title, "Anonymous")).IsTrue()
	Expect(strings.Contains(notifications[0].Title, mock.AryaStark.Name)).IsFalse()
	Expect(emailmock.MessageHistory).HasLen(1)
	Expect(emailmock.MessageHistory[0].From.Name).Equals("Anonymous")
	Expect(capturedWebhook).IsNotNil()
	Expect(capturedWebhook.Props["author_name"]).Equals("Anonymous")
	Expect(capturedWebhook.Props["author_email"]).Equals("")
	Expect(capturedWebhook.Props["author_id"]).Equals(0)

	// 2. Jon replies to Arya's anonymous comment -> Arya STILL gets notified privately!
	notifications = nil
	emailmock.MessageHistory = nil
	parentID := anonComment.ID
	bus.AddHandler(func(ctx context.Context, q *query.GetCommentByID) error {
		q.Result = anonComment
		return nil
	})
	reply := &entity.Comment{
		ID:         21,
		ParentID:   &parentID,
		Content:    "Great idea, ordered!",
		User:       mock.JonSnow,
		AuthorID:   mock.JonSnow.ID,
		IsApproved: true,
	}
	err = mock.NewWorker().OnTenant(mock.DemoTenant).AsUser(mock.JonSnow).WithBaseURL("http://domain.com").Execute(tasks.NotifyAboutNewComment(reply, post))
	Expect(err).IsNil()
	Expect(notifications).HasLen(1)
	Expect(notifications[0].User.ID).Equals(mock.AryaStark.ID)
	Expect(strings.Contains(notifications[0].Title, "replied to your comment")).IsTrue()
}
