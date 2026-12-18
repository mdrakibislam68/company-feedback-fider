package postgres_test

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/getfider/fider/app"
	"github.com/getfider/fider/app/models/cmd"
	"github.com/getfider/fider/app/models/enum"
	"github.com/getfider/fider/app/models/query"
	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/pkg/bus"
	"github.com/getfider/fider/app/pkg/errors"
)

func TestInternalComments_VisibilityAndCounts(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	// Ensure Sansa is a regular visitor
	_, err := trx.Execute("UPDATE users SET role = $1 WHERE id = $2", enum.RoleVisitor, sansaStark.ID)
	Expect(err).IsNil()
	sansaStark.Role = enum.RoleVisitor
	sansaStarkCtx = withUser(demoTenantCtx, sansaStark)

	// Arya (visitor) creates a public post
	addPost := &cmd.AddNewPost{Title: "Need better office lighting", Description: "Lights are too dim in bay 3"}
	Expect(bus.Dispatch(aryaStarkCtx, addPost)).IsNil()
	post := addPost.Result

	// Arya adds a public comment
	pubComment := &cmd.AddNewComment{Post: post, Content: "Especially near the window"}
	Expect(bus.Dispatch(aryaStarkCtx, pubComment)).IsNil()

	// Jon (admin) adds an internal staff-only note
	internalNote := &cmd.AddNewComment{Post: post, Content: "Facilities quote is $500, check Q2 budget", IsInternal: true}
	Expect(bus.Dispatch(jonSnowCtx, internalNote)).IsNil()
	Expect(internalNote.Result.IsInternal).IsTrue()

	// Admin sees both comments and commentsCount == 2
	adminPost := &query.GetPostByNumber{Number: post.Number}
	adminComments := &query.GetCommentsByPost{Post: post}
	Expect(bus.Dispatch(jonSnowCtx, adminPost, adminComments)).IsNil()
	Expect(adminComments.Result).HasLen(2)
	Expect(adminPost.Result.CommentsCount).Equals(2)

	// Regular user (author Arya) sees ONLY the public comment and commentsCount == 1
	aryaPost := &query.GetPostByNumber{Number: post.Number}
	aryaComments := &query.GetCommentsByPost{Post: post}
	Expect(bus.Dispatch(aryaStarkCtx, aryaPost, aryaComments)).IsNil()
	Expect(aryaComments.Result).HasLen(1)
	Expect(aryaComments.Result[0].IsInternal).IsFalse()
	Expect(aryaPost.Result.CommentsCount).Equals(1)

	// Another regular user (Sansa) cannot fetch the internal note directly by ID
	sansaGetInternal := &query.GetCommentByID{CommentID: internalNote.Result.ID, PostID: post.ID}
	err = bus.Dispatch(sansaStarkCtx, sansaGetInternal)
	Expect(errors.Cause(err)).Equals(app.ErrNotFound)

	// Guest cannot see the internal note either
	guestComments := &query.GetCommentsByPost{Post: post}
	Expect(bus.Dispatch(demoTenantCtx, guestComments)).IsNil()
	Expect(guestComments.Result).HasLen(1)
}

func TestPrivatePosts_AccessControlSearchAndCounts(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	// Make Sansa a regular visitor (not collaborator)
	_, err := trx.Execute("UPDATE users SET role = $1 WHERE id = $2", enum.RoleVisitor, sansaStark.ID)
	Expect(err).IsNil()
	sansaStark.Role = enum.RoleVisitor
	sansaStarkCtx = withUser(demoTenantCtx, sansaStark)

	// Arya creates a public post and a private post
	pubPost := &cmd.AddNewPost{Title: "Add coffee machine to 4th floor", Description: "Public suggestion"}
	privPost := &cmd.AddNewPost{Title: "Confidential HR payroll concern", Description: "My overtime pay was missed", IsPrivate: true}
	Expect(bus.Dispatch(aryaStarkCtx, pubPost, privPost)).IsNil()
	Expect(privPost.Result.IsPrivate).IsTrue()

	// Sansa can also create a private post with the EXACT same title without slug collision
	sansaPrivPost := &cmd.AddNewPost{Title: "Confidential HR payroll concern", Description: "Another confidential issue", IsPrivate: true}
	Expect(bus.Dispatch(sansaStarkCtx, sansaPrivPost)).IsNil()
	Expect(sansaPrivPost.Result.Slug).NotEquals(privPost.Result.Slug)

	// Author (Arya) sees her own private post + public post (total 2), NOT Sansa's private post
	aryaSearch := &query.SearchPosts{View: "all", Limit: "30"}
	aryaCounts := &query.CountPostPerStatus{}
	Expect(bus.Dispatch(aryaStarkCtx, aryaSearch, aryaCounts)).IsNil()
	Expect(aryaSearch.Result).HasLen(2)
	Expect(aryaCounts.Result[enum.PostOpen]).Equals(2)

	// Arya CANNOT access Sansa's private post by number, ID, or slug
	Expect(errors.Cause(bus.Dispatch(aryaStarkCtx, &query.GetPostByNumber{Number: sansaPrivPost.Result.Number}))).Equals(app.ErrNotFound)
	Expect(errors.Cause(bus.Dispatch(aryaStarkCtx, &query.GetPostByID{PostID: sansaPrivPost.Result.ID}))).Equals(app.ErrNotFound)
	Expect(errors.Cause(bus.Dispatch(aryaStarkCtx, &query.GetPostBySlug{Slug: sansaPrivPost.Result.Slug}))).Equals(app.ErrNotFound)

	// Guest sees ONLY the 1 public post in search, status count, and similar posts
	guestSearch := &query.SearchPosts{View: "all", Limit: "30"}
	guestCounts := &query.CountPostPerStatus{}
	guestSimilar := &query.FindSimilarPosts{Query: "payroll confidential"}
	Expect(bus.Dispatch(demoTenantCtx, guestSearch, guestCounts, guestSimilar)).IsNil()
	Expect(guestSearch.Result).HasLen(1)
	Expect(guestSearch.Result[0].ID).Equals(pubPost.Result.ID)
	Expect(guestCounts.Result[enum.PostOpen]).Equals(1)
	Expect(guestSimilar.Result).HasLen(0)

	// Admin (Jon) sees all 3 posts, and can filter visibility="private" to see both private posts
	adminAll := &query.SearchPosts{View: "all", Limit: "30"}
	adminPrivate := &query.SearchPosts{View: "all", Limit: "30", VisibilityFilter: "private"}
	adminCounts := &query.CountPostPerStatus{}
	adminSimilar := &query.FindSimilarPosts{Query: "payroll confidential"}
	Expect(bus.Dispatch(jonSnowCtx, adminAll, adminPrivate, adminCounts, adminSimilar)).IsNil()
	Expect(adminAll.Result).HasLen(3)
	Expect(adminPrivate.Result).HasLen(2)
	Expect(adminCounts.Result[enum.PostOpen]).Equals(3)
	// Similar posts never surface private posts
	Expect(adminSimilar.Result).HasLen(0)
}

func TestStrictAnonymous_ZeroIdentityLeakAcrossAllQueries(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	// Arya creates an anonymous private post
	addPost := &cmd.AddNewPost{
		Title:       "Manager favoritism in quarterly reviews",
		Description: "Detailed anonymous report",
		IsPrivate:   true,
		IsAnonymous: true,
	}
	Expect(bus.Dispatch(aryaStarkCtx, addPost)).IsNil()
	post := addPost.Result

	// 1. Even Admin (Jon) receives fully masked User (strict anonymity)
	adminFetch := &query.GetPostByNumber{Number: post.Number}
	Expect(bus.Dispatch(jonSnowCtx, adminFetch)).IsNil()
	Expect(adminFetch.Result.IsAnonymous).IsTrue()
	Expect(adminFetch.Result.IsMine).IsFalse()
	Expect(adminFetch.Result.User.ID).Equals(0)
	Expect(adminFetch.Result.User.Name).Equals("Anonymous")
	Expect(adminFetch.Result.User.Email).Equals("")
	Expect(strings.Contains(adminFetch.Result.User.AvatarURL, "/static/avatars/letter/0/Anonymous")).IsTrue()

	// JSON serialization MUST NOT leak real user ID, name, or email
	rawJSON, err := json.Marshal(adminFetch.Result)
	Expect(err).IsNil()
	jsonStr := string(rawJSON)
	Expect(strings.Contains(jsonStr, aryaStark.Name)).IsFalse()
	Expect(strings.Contains(jsonStr, aryaStark.Email)).IsFalse()

	// 2. Real author (Arya) sees IsMine=true, EffectiveAuthorID=aryaStark.ID, and MyPostsOnly finds it
	aryaFetch := &query.GetPostByNumber{Number: post.Number}
	aryaMyPosts := &query.SearchPosts{View: "all", Limit: "30", MyPostsOnly: true}
	Expect(bus.Dispatch(aryaStarkCtx, aryaFetch, aryaMyPosts)).IsNil()
	Expect(aryaFetch.Result.IsMine).IsTrue()
	Expect(aryaFetch.Result.EffectiveAuthorID()).Equals(aryaStark.ID)
	Expect(aryaFetch.Result.User.Name).Equals("Anonymous")
	Expect(aryaMyPosts.Result).HasLen(1)
	Expect(aryaMyPosts.Result[0].ID).Equals(post.ID)

	// 3. If anonymous author votes on their own post, ListPostVotes masks them even with IncludeEmail=true
	Expect(bus.Dispatch(aryaStarkCtx, &cmd.AddVote{Post: post, User: aryaStark})).IsNil()
	Expect(bus.Dispatch(jonSnowCtx, &cmd.AddVote{Post: post, User: jonSnow})).IsNil()

	votes := &query.ListPostVotes{PostID: post.ID, IncludeEmail: true}
	Expect(bus.Dispatch(jonSnowCtx, votes)).IsNil()
	Expect(votes.Result).HasLen(2)
	// First vote is Arya (masked), second is Jon (visible)
	Expect(votes.Result[0].User.ID).Equals(0)
	Expect(votes.Result[0].User.Name).Equals("Anonymous")
	Expect(votes.Result[0].User.Email).Equals("")
	Expect(votes.Result[1].User.ID).Equals(jonSnow.ID)
	Expect(votes.Result[1].User.Name).Equals(jonSnow.Name)

	// 4. Anonymous comment edited by its anonymous author masks BOTH User and EditedBy
	addComment := &cmd.AddNewComment{Post: post, Content: "Follow-up anonymous details", IsAnonymous: true}
	Expect(bus.Dispatch(aryaStarkCtx, addComment)).IsNil()
	Expect(bus.Dispatch(aryaStarkCtx, &cmd.UpdateComment{CommentID: addComment.Result.ID, Content: "Updated anonymous details"})).IsNil()

	adminComments := &query.GetCommentsByPost{Post: post}
	Expect(bus.Dispatch(jonSnowCtx, adminComments)).IsNil()
	Expect(adminComments.Result).HasLen(1)
	c := adminComments.Result[0]
	Expect(c.IsAnonymous).IsTrue()
	Expect(c.User.ID).Equals(0)
	Expect(c.User.Name).Equals("Anonymous")
	Expect(c.EditedBy).IsNotNil()
	Expect(c.EditedBy.ID).Equals(0)
	Expect(c.EditedBy.Name).Equals("Anonymous")

	// 5. Web notifications for anonymous actions mask AuthorID, AuthorName, and AvatarURL
	Expect(bus.Dispatch(aryaStarkCtx, &cmd.AddNewNotification{
		User:        jonSnow,
		Title:       "**Anonymous** left a comment",
		Link:        "/posts/1/test",
		PostID:      post.ID,
		IsAnonymous: true,
	})).IsNil()
	notifs := &query.GetActiveNotifications{}
	Expect(bus.Dispatch(jonSnowCtx, notifs)).IsNil()
	Expect(notifs.Result).HasLen(1)
	Expect(notifs.Result[0].AuthorID).Equals(0)
	Expect(notifs.Result[0].AuthorName).Equals("Anonymous")
	Expect(strings.Contains(notifs.Result[0].AvatarURL, "/static/avatars/letter/0/Anonymous")).IsTrue()

	// 6. Moderation queue masks anonymous unapproved posts & comments (even email)
	_, err = trx.Execute("UPDATE posts SET is_approved = false WHERE id = $1", post.ID)
	Expect(err).IsNil()
	_, err = trx.Execute("UPDATE comments SET is_approved = false WHERE id = $1", addComment.Result.ID)
	Expect(err).IsNil()

	modItems := &query.GetModerationItems{}
	Expect(bus.Dispatch(jonSnowCtx, modItems)).IsNil()
	Expect(modItems.Result).HasLen(2)
	for _, item := range modItems.Result {
		Expect(item.IsAnonymous).IsTrue()
		Expect(item.User.ID).Equals(0)
		Expect(item.User.Name).Equals("Anonymous")
		Expect(item.User.Email).Equals("")
	}
}

func TestGuestNoLoginSubmission_PostCommentAndSystemUserHidden(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	// Unauthenticated guest (demoTenantCtx has no user) submits a public post and a private post
	guestPub := &cmd.AddNewPost{Title: "Guest suggestion without login", Description: "More bike racks please"}
	guestPriv := &cmd.AddNewPost{Title: "Guest private anonymous issue", Description: "Confidential workplace report", IsPrivate: true}
	Expect(bus.Dispatch(demoTenantCtx, guestPub, guestPriv)).IsNil()

	Expect(guestPub.Result.IsAnonymous).IsTrue()
	Expect(guestPub.Result.User.ID).Equals(0)
	Expect(guestPub.Result.User.Name).Equals("Anonymous")
	Expect(guestPub.Result.IsMine).IsFalse()

	Expect(guestPriv.Result.IsPrivate).IsTrue()
	Expect(guestPriv.Result.IsAnonymous).IsTrue()

	// Guest submits a comment on the public post without login
	guestComment := &cmd.AddNewComment{Post: guestPub.Result, Content: "Agree with this idea!"}
	Expect(bus.Dispatch(demoTenantCtx, guestComment)).IsNil()
	Expect(guestComment.Result.IsAnonymous).IsTrue()
	Expect(guestComment.Result.User.ID).Equals(0)
	Expect(guestComment.Result.User.Name).Equals("Anonymous")

	// Guest web notification (no user in ctx) succeeds without panic and masks author
	Expect(bus.Dispatch(demoTenantCtx, &cmd.AddNewNotification{
		User:        jonSnow,
		Title:       "New post: **Guest private anonymous issue**",
		Link:        "/posts/2/guest",
		PostID:      guestPriv.Result.ID,
		IsAnonymous: true,
	})).IsNil()
	notifs := &query.GetActiveNotifications{}
	Expect(bus.Dispatch(jonSnowCtx, notifs)).IsNil()
	Expect(notifs.Result).HasLen(1)
	Expect(notifs.Result[0].AuthorID).Equals(0)
	Expect(notifs.Result[0].AuthorName).Equals("Anonymous")

	// Admin sees the guest private post (anonymously), while regular user (Arya) gets ErrNotFound
	adminGet := &query.GetPostByNumber{Number: guestPriv.Result.Number}
	Expect(bus.Dispatch(jonSnowCtx, adminGet)).IsNil()
	Expect(adminGet.Result.User.Name).Equals("Anonymous")
	Expect(errors.Cause(bus.Dispatch(aryaStarkCtx, &query.GetPostByNumber{Number: guestPriv.Result.Number}))).Equals(app.ErrNotFound)

	// System guest user MUST NOT pollute Manage Members or Mention Autocomplete
	allUsers := &query.GetAllUsers{}
	allNames := &query.GetAllUsersNames{}
	Expect(bus.Dispatch(jonSnowCtx, allUsers, allNames)).IsNil()
	for _, u := range allUsers.Result {
		Expect(u.Email).NotEquals("__anonymous_guest__")
	}
	for _, n := range allNames.Result {
		Expect(n.Name).NotEquals("Anonymous")
	}
}
