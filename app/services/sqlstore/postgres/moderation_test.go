package postgres_test

import (
	"testing"

	"github.com/getfider/fider/app"
	"github.com/getfider/fider/app/models/cmd"
	"github.com/getfider/fider/app/models/enum"
	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/pkg/bus"
	"github.com/getfider/fider/app/pkg/errors"
)

func TestModerationStorage_ApproveOnlyReportsPendingItems(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	bus.MustDispatch(aryaStarkCtx, newPost)
	newComment := &cmd.AddNewComment{Post: newPost.Result, Content: "Comment #1"}
	bus.MustDispatch(aryaStarkCtx, newComment)

	_, err := trx.Execute("UPDATE posts SET is_approved = false WHERE id = $1", newPost.Result.ID)
	Expect(err).IsNil()
	_, err = trx.Execute("UPDATE comments SET is_approved = false WHERE id = $1", newComment.Result.ID)
	Expect(err).IsNil()

	approvePost := &cmd.ApprovePost{PostID: newPost.Result.ID}
	bus.MustDispatch(jonSnowCtx, approvePost)
	Expect(approvePost.Result).IsTrue()

	approvePost = &cmd.ApprovePost{PostID: newPost.Result.ID}
	bus.MustDispatch(jonSnowCtx, approvePost)
	Expect(approvePost.Result).IsFalse()

	approveComment := &cmd.ApproveComment{CommentID: newComment.Result.ID}
	bus.MustDispatch(jonSnowCtx, approveComment)
	Expect(approveComment.Result).Equals(newPost.Result.ID)

	approveComment = &cmd.ApproveComment{CommentID: newComment.Result.ID}
	bus.MustDispatch(jonSnowCtx, approveComment)
	Expect(approveComment.Result).Equals(0)
}

func TestModerationStorage_DeclineOnlyRemovesPendingPosts(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	approved := &cmd.AddNewPost{Title: "Approved post", Description: "already public"}
	pending := &cmd.AddNewPost{Title: "Pending post", Description: "waiting for review"}
	bus.MustDispatch(aryaStarkCtx, approved, pending)
	_, err := trx.Execute("UPDATE posts SET is_approved = false WHERE id = $1", pending.Result.ID)
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx, &cmd.DeclinePost{PostID: approved.Result.ID})
	Expect(errors.Cause(err)).Equals(app.ErrNotFound)
	bus.MustDispatch(jonSnowCtx, &cmd.DeclinePost{PostID: pending.Result.ID})

	status := func(postID int) (s enum.PostStatus) {
		Expect(trx.Scalar(&s, "SELECT status FROM posts WHERE id = $1", postID)).IsNil()
		return
	}
	Expect(status(approved.Result.ID)).Equals(enum.PostOpen)
	Expect(status(pending.Result.ID)).Equals(enum.PostDeleted)

	bus.MustDispatch(jonSnowCtx, &cmd.BulkDeclineItems{PostIDs: []int{approved.Result.ID}})
	Expect(status(approved.Result.ID)).Equals(enum.PostOpen)
}

func TestModerationStorage_DeclineOnlyRemovesPendingComments(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	bus.MustDispatch(aryaStarkCtx, newPost)
	approved := &cmd.AddNewComment{Post: newPost.Result, Content: "Approved comment"}
	pending := &cmd.AddNewComment{Post: newPost.Result, Content: "Pending comment"}
	bus.MustDispatch(aryaStarkCtx, approved, pending)
	_, err := trx.Execute("UPDATE comments SET is_approved = false WHERE id = $1", pending.Result.ID)
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx, &cmd.DeclineComment{CommentID: approved.Result.ID})
	Expect(errors.Cause(err)).Equals(app.ErrNotFound)
	bus.MustDispatch(jonSnowCtx, &cmd.DeclineComment{CommentID: pending.Result.ID})

	isDeleted := func(commentID int) (deleted bool) {
		Expect(trx.Scalar(&deleted, "SELECT deleted_at IS NOT NULL FROM comments WHERE id = $1", commentID)).IsNil()
		return
	}
	Expect(isDeleted(approved.Result.ID)).IsFalse()
	Expect(isDeleted(pending.Result.ID)).IsTrue()

	// Bulk decline skips approved comments, removes pending ones and ignores comments that are already gone
	pendingAgain := &cmd.AddNewComment{Post: newPost.Result, Content: "Another pending comment"}
	bus.MustDispatch(aryaStarkCtx, pendingAgain)
	_, err = trx.Execute("UPDATE comments SET is_approved = false WHERE id = $1", pendingAgain.Result.ID)
	Expect(err).IsNil()

	bus.MustDispatch(jonSnowCtx, &cmd.BulkDeclineItems{CommentIDs: []int{approved.Result.ID, pendingAgain.Result.ID, pending.Result.ID}})
	Expect(isDeleted(approved.Result.ID)).IsFalse()
	Expect(isDeleted(pendingAgain.Result.ID)).IsTrue()
}

func TestModerationStorage_EditsByModeratedUsersReturnToQueue(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	aryaStark.Tenant.IsModerationEnabled = true
	defer func() { aryaStark.Tenant.IsModerationEnabled = false }()

	newPost := &cmd.AddNewPost{Title: "Harmless post", Description: "reviewed"}
	bus.MustDispatch(aryaStarkCtx, newPost)
	newComment := &cmd.AddNewComment{Post: newPost.Result, Content: "Harmless comment"}
	bus.MustDispatch(aryaStarkCtx, newComment)
	Expect(newPost.Result.IsApproved).IsFalse()
	approvePost := &cmd.ApprovePost{PostID: newPost.Result.ID}
	approveComment := &cmd.ApproveComment{CommentID: newComment.Result.ID}
	bus.MustDispatch(jonSnowCtx, approvePost, approveComment)
	Expect(approvePost.IsFirstApproval).IsTrue()
	Expect(approveComment.IsFirstApproval).IsTrue()

	isApproved := func() (post bool, comment bool) {
		Expect(trx.Scalar(&post, "SELECT is_approved FROM posts WHERE id = $1", newPost.Result.ID)).IsNil()
		Expect(trx.Scalar(&comment, "SELECT is_approved FROM comments WHERE id = $1", newComment.Result.ID)).IsNil()
		return
	}

	// Staff edits keep the approval
	bus.MustDispatch(jonSnowCtx,
		&cmd.UpdatePost{Post: newPost.Result, Title: "Harmless post", Description: "staff edit"},
		&cmd.UpdateComment{CommentID: newComment.Result.ID, Content: "staff edit"},
	)
	post, comment := isApproved()
	Expect(post).IsTrue()
	Expect(comment).IsTrue()

	// Author edits go back to moderation
	bus.MustDispatch(aryaStarkCtx,
		&cmd.UpdatePost{Post: newPost.Result, Title: "Swapped title", Description: "unreviewed"},
		&cmd.UpdateComment{CommentID: newComment.Result.ID, Content: "unreviewed"},
	)
	post, comment = isApproved()
	Expect(post).IsFalse()
	Expect(comment).IsFalse()

	// Re-approving the edit must not count as a first approval (no repeated "new" notifications)
	approvePost = &cmd.ApprovePost{PostID: newPost.Result.ID}
	approveComment = &cmd.ApproveComment{CommentID: newComment.Result.ID}
	bus.MustDispatch(jonSnowCtx, approvePost, approveComment)
	Expect(approvePost.Result).IsTrue()
	Expect(approveComment.Result).Equals(newPost.Result.ID)
	Expect(approvePost.IsFirstApproval).IsFalse()
	Expect(approveComment.IsFirstApproval).IsFalse()
}
