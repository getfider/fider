package postgres_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"github.com/getfider/fider/app"

	"github.com/getfider/fider/app/models/entity"
	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/services/sqlstore/postgres"
)

func TestSearchWords(t *testing.T) {
	RegisterT(t)

	manyWords := make([]string, 30)
	for i := range manyWords {
		manyWords[i] = fmt.Sprintf("word%d", i)
	}

	var testcases = []struct {
		input    string
		expected string
	}{
		{"", ""},
		{"123 hello", "123|hello"},
		{" hello  ", "hello"},
		{" hello$ world$ ", "hello|world"},
		{" yes, please ", "yes|please"},
		{" yes / please ", "yes|please"},
		{" hello 'world' ", "hello|world"},
		{"hello|world", "hello|world"},
		{"hello | world", "hello|world"},
		{"hello & world", "hello|world"},
		{"node-js", "node|js"},
		{"real-time updates", "real|time|updates"},
		{"Word word WORD Other word", "word|other"},
		{"ส่งออก", "ส่งออก"},
		{"हिंदी भाषा", "हिंदी|भाषा"},
		{"re\u0301sume\u0301", "r\u00e9sum\u00e9"},
		{"\u095b", "\u091c\u093c"},
		{"\u0301\u0301 \u0300", ""},
		{"dark \u0301", "dark"},
		{strings.Join(manyWords, " "), strings.Join(manyWords[:20], "|")},
	}

	for _, testcase := range testcases {
		output := strings.Join(postgres.SearchWords(testcase.input), "|")
		Expect(output).Equals(testcase.expected)
	}
}

func withTenant(ctx context.Context, tenant *entity.Tenant) context.Context {
	return context.WithValue(ctx, app.TenantCtxKey, tenant)
}

func withUser(ctx context.Context, user *entity.User) context.Context {
	ctx = context.WithValue(ctx, app.TenantCtxKey, user.Tenant)
	ctx = context.WithValue(ctx, app.UserCtxKey, user)
	return ctx
}
