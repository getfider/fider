package csv_test

import (
	"os"
	"strings"
	"testing"
	"time"

	"github.com/getfider/fider/app/models/entity"
	"github.com/getfider/fider/app/models/enum"
	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/pkg/csv"
)

func TestExportPostsToCSV_Empty(t *testing.T) {
	RegisterT(t)

	posts := []*entity.Post{}
	expected, err := os.ReadFile("./testdata/empty.csv")
	Expect(err).IsNil()
	actual, err := csv.FromPosts(posts)
	Expect(err).IsNil()
	Expect(actual).Equals(expected)
}

func TestExportPostsToCSV_OnePost(t *testing.T) {
	RegisterT(t)

	posts := []*entity.Post{
		declinedPost,
	}

	expected, err := os.ReadFile("./testdata/one-post.csv")
	Expect(err).IsNil()
	actual, err := csv.FromPosts(posts)
	Expect(err).IsNil()
	Expect(actual).Equals(expected)
}

func TestExportPostsToCSV_MorePosts(t *testing.T) {
	RegisterT(t)

	posts := []*entity.Post{
		declinedPost,
		openPost,
		duplicatePost,
	}

	expected, err := os.ReadFile("./testdata/more-posts.csv")
	Expect(err).IsNil()
	actual, err := csv.FromPosts(posts)
	Expect(err).IsNil()
	Expect(actual).Equals(expected)
}

func TestExportPostsToCSV_NeutralisesFormulas(t *testing.T) {
	RegisterT(t)

	post := *openPost
	post.Title = "=2+5+cmd|' /C calc'!A0"
	post.Description = "-1 for this"
	post.User = &entity.User{Name: "@admin"}

	actual, err := csv.FromPosts([]*entity.Post{&post})
	Expect(err).IsNil()
	row := strings.Split(string(actual), "\n")[1]
	Expect(strings.HasPrefix(row, "15,'=2+5+cmd|' /C calc'!A0,'-1 for this,")).IsTrue()
	Expect(strings.Contains(row, ",'@admin,")).IsTrue()
}

var declinedPost = &entity.Post{
	Number:      10,
	Title:       "Go is fast",
	Description: "Very tiny description",
	CreatedAt:   time.Date(2018, 3, 23, 19, 33, 22, 0, time.UTC),
	User: &entity.User{
		Name: "Faceless",
	},
	VotesCount:    4,
	CommentsCount: 2,
	Status:        enum.PostDeclined,
	Response: &entity.PostResponse{
		Text:        "Nothing we need to do",
		RespondedAt: time.Date(2018, 4, 4, 19, 48, 10, 0, time.UTC),
		User: &entity.User{
			Name: "John Snow",
		},
	},
	Tags: []string{"easy", "ignored"},
}

var openPost = &entity.Post{
	Number:      15,
	Title:       "Go is great",
	Description: "",
	CreatedAt:   time.Date(2018, 2, 21, 15, 51, 35, 0, time.UTC),
	User: &entity.User{
		Name: "Someone else",
	},
	VotesCount:    4,
	CommentsCount: 2,
	Status:        enum.PostOpen,
}

var duplicatePost = &entity.Post{
	Number:      20,
	Title:       "Go is easy",
	Description: "",
	CreatedAt:   time.Date(2018, 1, 12, 1, 46, 59, 0, time.UTC),
	User: &entity.User{
		Name: "Faceless",
	},
	VotesCount:    4,
	CommentsCount: 2,
	Status:        enum.PostDuplicate,
	Response: &entity.PostResponse{
		Text:        "This has already been suggested",
		RespondedAt: time.Date(2018, 3, 17, 10, 15, 42, 0, time.UTC),
		User: &entity.User{
			Name: "Arya Stark",
		},
		Original: &entity.OriginalPost{
			Number: 99,
			Title:  "Go is very easy",
		},
	},
	Tags: []string{"this-tag-has,comma"},
}
