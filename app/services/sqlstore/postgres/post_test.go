package postgres_test

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/getfider/fider/app/models/dto"
	"github.com/getfider/fider/app/models/entity"
	"github.com/getfider/fider/app/models/enum"
	"github.com/getfider/fider/app/models/query"

	"github.com/getfider/fider/app"
	"github.com/getfider/fider/app/models/cmd"
	. "github.com/getfider/fider/app/pkg/assert"
	"github.com/getfider/fider/app/pkg/bus"
	"github.com/getfider/fider/app/pkg/env"
	"github.com/getfider/fider/app/pkg/errors"
)

func TestPostStorage_GetAll(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	now := time.Now()

	_, err := trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('add twitter integration', 'add-twitter-integration', 1, 'Would be great to see it integrated with twitter', $1, 1, 1, 1, true, 'english')", now)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('this is my post', 'this-is-my-post', 2, 'no description', $1, 1, 2, 2, true, 'english')", now)
	Expect(err).IsNil()

	allPosts := &query.GetAllPosts{}
	err = bus.Dispatch(demoTenantCtx, allPosts)
	Expect(err).IsNil()
	Expect(allPosts.Result).HasLen(2)

	Expect(allPosts.Result[0].Title).Equals("this is my post")
	Expect(allPosts.Result[0].Slug).Equals("this-is-my-post")
	Expect(allPosts.Result[0].Number).Equals(2)
	Expect(allPosts.Result[0].Description).Equals("no description")
	Expect(allPosts.Result[0].User.Name).Equals("Arya Stark")
	Expect(allPosts.Result[0].VotesCount).Equals(0)
	Expect(allPosts.Result[0].Status).Equals(enum.PostCompleted)

	Expect(allPosts.Result[1].Title).Equals("add twitter integration")
	Expect(allPosts.Result[1].Slug).Equals("add-twitter-integration")
	Expect(allPosts.Result[1].Number).Equals(1)
	Expect(allPosts.Result[1].Description).Equals("Would be great to see it integrated with twitter")
	Expect(allPosts.Result[1].User.Name).Equals("Jon Snow")
	Expect(allPosts.Result[1].VotesCount).Equals(0)
	Expect(allPosts.Result[1].Status).Equals(enum.PostStarted)

	search10 := &query.SearchPosts{Query: "twitter", Limit: "10"}
	search0 := &query.SearchPosts{Query: "twitter", Limit: "0"}
	err = bus.Dispatch(demoTenantCtx, search10, search0)
	Expect(err).IsNil()

	Expect(search10.Result).HasLen(1)
	Expect(search10.Result[0].Slug).Equals("add-twitter-integration")
	Expect(search0.Result).HasLen(0)
}

func TestPostStorage_CountPostPerStatus_MatchesVisiblePosts(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	for i, p := range []struct {
		userID   int
		status   enum.PostStatus
		approved bool
	}{
		{jonSnow.ID, enum.PostOpen, true},
		{aryaStark.ID, enum.PostOpen, false},
		{jonSnow.ID, enum.PostPlanned, true},
		{aryaStark.ID, enum.PostPlanned, false},
		{aryaStark.ID, enum.PostStarted, false},
		{jonSnow.ID, enum.PostDeleted, true},
	} {
		_, err := trx.Execute(`INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language)
			VALUES ('post', $1, $2, '', $3, $4, $5, $6, $7, 'english')`, fmt.Sprintf("post-%d", i+1), i+1, time.Now(), demoTenant.ID, p.userID, p.status, p.approved)
		Expect(err).IsNil()
	}

	approvedOnly := map[enum.PostStatus]int{enum.PostOpen: 1, enum.PostPlanned: 1}
	withAryaPending := map[enum.PostStatus]int{enum.PostOpen: 2, enum.PostPlanned: 2, enum.PostStarted: 1}

	for _, tc := range []struct {
		ctx      context.Context
		expected map[enum.PostStatus]int
		total    int
	}{
		{demoTenantCtx, approvedOnly, 2},
		{sansaStarkCtx, approvedOnly, 2},
		{aryaStarkCtx, withAryaPending, 5},
		{jonSnowCtx, approvedOnly, 5},
	} {
		count := &query.CountPostPerStatus{}
		Expect(bus.Dispatch(tc.ctx, count)).IsNil()
		Expect(count.Result).Equals(tc.expected)
		Expect(count.Total).Equals(tc.total)

		for _, status := range []enum.PostStatus{enum.PostOpen, enum.PostPlanned, enum.PostStarted} {
			search := &query.SearchPosts{Limit: "all", Statuses: []enum.PostStatus{status}}
			Expect(bus.Dispatch(tc.ctx, search)).IsNil()
			Expect(search.Result).HasLen(count.Result[status])
		}
	}
}

func TestPostStorage_SearchGermanPosts(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	now := time.Now()

	_, err := trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Wann kommt der \"Wächter\" für das neue Stunden- und Vertretungsplanmodul?', 'wann-kommt-der-wachter-fur-das-neue-stunden-und-vertretungsplanmodul', 1, 'Description', $1, $2, $3, 0, true, 'german')", now, germanTenant.ID, germanJonSnow.ID)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Neuer Stunden/ Vertretungsplanwächter', 'neuer-stunden-vertretungsplanwachter', 2, 'no description', $1, $2, $3, 0, true, 'german')", now, germanTenant.ID, germanJonSnow.ID)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Ungeklärte Vertretung wird zu Entfall', 'ungeklarte-vertretung-wird-zu-entfall', 3, 'some description', $1, $2, $3, 0, true, 'german')", now, germanTenant.ID, germanJonSnow.ID)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Vertretungsplan drucken', 'vertretungsplan-drucken', 4, 'another description', $1, $2, $3, 0, true, 'german')", now, germanTenant.ID, germanJonSnow.ID)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Vertretungsplanung Wochenansicht', 'vertretungsplanung-wochenansicht', 5, 'description here', $1, $2, $3, 0, true, 'german')", now, germanTenant.ID, germanJonSnow.ID)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('VertretungsBoard', 'vertretungsboard', 6, 'board description', $1, $2, $3, 0, true, 'german')", now, germanTenant.ID, germanJonSnow.ID)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Abwesenheiten Vertretungsplan', 'abwesenheiten-vertretungsplan', 7, 'final description', $1, $2, $3, 0, true, 'german')", now, germanTenant.ID, germanJonSnow.ID)
	Expect(err).IsNil()

	// Search for "Vertretung" - with German stemming, should match all posts containing Vertretung* variants
	allPosts := &query.SearchPosts{Query: "Vertretung"}
	err = bus.Dispatch(germanTenantCtx, allPosts)
	Expect(err).IsNil()
	// All 7 posts contain "Vertretung" or variants like "Vertretungsplan", "Vertretungsplanung", etc.
	// German stemming correctly identifies these as the same root word
	Expect(allPosts.Result).HasLen(7)

}

func TestPostStorage_SearchEnglishPosts_SingleWord(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	now := time.Now()

	// Create posts with various forms of "integration"
	_, err := trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Add Twitter Integration', 'add-twitter-integration', 1, 'Would be great to integrate with Twitter', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('GitHub Integration Needed', 'github-integration-needed', 2, 'Please add GitHub integration', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Integrate with Slack', 'integrate-with-slack', 3, 'Slack integration would be useful', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Email Notifications', 'email-notifications', 4, 'Add email notification support', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	// Search for "integration" - should match posts 1, 2, and 3 (with stemming, "integrate" = "integration")
	searchIntegration := &query.SearchPosts{Query: "integration"}
	err = bus.Dispatch(demoTenantCtx, searchIntegration)
	Expect(err).IsNil()
	Expect(searchIntegration.Result).HasLen(3)

	// Verify the results contain the expected posts (should match all variations due to stemming)
	slugs := map[string]bool{}
	for _, post := range searchIntegration.Result {
		slugs[post.Slug] = true
	}
	Expect(slugs["add-twitter-integration"]).IsTrue()
	Expect(slugs["github-integration-needed"]).IsTrue()
	Expect(slugs["integrate-with-slack"]).IsTrue()
}

func TestPostStorage_SearchEnglishPosts_MultiWord(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	now := time.Now()

	_, err := trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Dark Mode Support', 'dark-mode-support', 1, 'Add dark mode to the application', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Light Theme Customization', 'light-theme-customization', 2, 'Customize the light theme colors', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Dark Theme Colors', 'dark-theme-colors', 3, 'Change dark theme color scheme', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('User Profile', 'user-profile', 4, 'Improve user profile page', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	searchDarkTheme := &query.SearchPosts{Query: "dark theme"}
	err = bus.Dispatch(demoTenantCtx, searchDarkTheme)
	Expect(err).IsNil()

	Expect(searchDarkTheme.Result).HasLen(3)
}

func TestPostStorage_SearchEnglishPosts_PartialMatch(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	now := time.Now()

	_, err := trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Authentication System', 'authentication-system', 1, 'Improve authentication', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Authorization Rules', 'authorization-rules', 2, 'Add better authorization', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('OAuth Support', 'oauth-support', 3, 'Support OAuth providers', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	searchAuth := &query.SearchPosts{Query: "auth"}
	err = bus.Dispatch(demoTenantCtx, searchAuth)
	Expect(err).IsNil()
	Expect(searchAuth.Result).HasLen(3)

	slugs := map[string]bool{}
	for _, post := range searchAuth.Result {
		slugs[post.Slug] = true
	}
	Expect(slugs["authentication-system"]).IsTrue()
	Expect(slugs["authorization-rules"]).IsTrue()
	Expect(searchAuth.Result[2].Slug).Equals("oauth-support")
}

func insertSearchPost(number int, title, description, language string, tenantID, userID int) {
	_, err := trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ($1, $2, $3, $4, $5, $6, $7, 0, true, $8)", title, fmt.Sprintf("post-%d", number), number, description, time.Now(), tenantID, userID, language)
	Expect(err).IsNil()
}

func searchSlugs(ctx context.Context, text string) []string {
	search := &query.SearchPosts{Query: text}
	Expect(bus.Dispatch(ctx, search)).IsNil()
	slugs := make([]string, len(search.Result))
	for i, post := range search.Result {
		slugs[i] = post.Slug
	}
	return slugs
}

func TestPostStorage_SearchPosts_WordInsideAnotherWord(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Stundenplan drucken", "Bitte als Wochenübersicht", "german", germanTenant.ID, germanJonSnow.ID)
	insertSearchPost(2, "Dateien teilen", "Ordner freigeben", "german", germanTenant.ID, germanJonSnow.ID)

	Expect(searchSlugs(germanTenantCtx, "plan")).Equals([]string{"post-1"})
	Expect(searchSlugs(germanTenantCtx, "übersicht")).Equals([]string{"post-1"})
}

func TestPostStorage_SearchPosts_UrlEmailAndFileName(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Broken link in the manual", "See https://docs.example.org/guide/export.pdf?page=2 or ask help@example.org", "english", 1, 1)
	insertSearchPost(2, "Dark mode", "Please add a dark theme", "english", 1, 1)

	for _, text := range []string{"https://docs.example.org/guide/export.pdf?page=2", "docs.example.org", "example.org/guide", "export.pdf", "help@example.org"} {
		Expect(searchSlugs(demoTenantCtx, text)).Equals([]string{"post-1"})
	}
}

func TestPostStorage_SearchPosts_PostWithAllWordsIsFirst(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "PDF viewer for PDF files", "pdf pdf pdf export export export", "english", 1, 1)
	insertSearchPost(2, "Timetable colors", "timetable timetable timetable timetable", "english", 1, 1)
	insertSearchPost(3, "Export the timetable as PDF", "For printing", "english", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "export the timetable as pdf")).Equals([]string{"post-3", "post-1", "post-2"})
	Expect(searchSlugs(demoTenantCtx, "timetable pdf")[0]).Equals("post-3")
}

func TestPostStorage_SearchPosts_PostLanguageDiffersFromTenantLanguage(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Экспорт расписания уроков", "Нужна выгрузка в календарь", "russian", 1, 1)
	insertSearchPost(2, "Exportación de horarios", "Queremos descargar los horarios", "spanish", 1, 1)
	insertSearchPost(3, "ตารางเรียนส่งออกเป็นปฏิทิน", "ขอบคุณ", "simple", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "расписание")).Equals([]string{"post-1"})
	Expect(searchSlugs(demoTenantCtx, "horario")).Equals([]string{"post-2"})
	Expect(searchSlugs(demoTenantCtx, "ส่งออก")).Equals([]string{"post-3"})
}

func TestPostStorage_SearchPosts_WordWithoutAccents(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Previsão do tempo", "Notificações para o talhão", "portuguese", 1, 1)
	insertSearchPost(2, "Resume export", "Download as file", "english", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "previsao")).Equals([]string{"post-1"})
	Expect(searchSlugs(demoTenantCtx, "notificacoes")).Equals([]string{"post-1"})
	Expect(searchSlugs(demoTenantCtx, "résumé")).Equals([]string{"post-2"})
}

func TestPostStorage_SearchPosts_WordWithTypingError(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Stundenplan drucken", "Bitte als Wochenübersicht", "german", germanTenant.ID, germanJonSnow.ID)
	insertSearchPost(2, "Dateien teilen", "Ordner freigeben", "german", germanTenant.ID, germanJonSnow.ID)

	Expect(searchSlugs(germanTenantCtx, "stundenpaln")).Equals([]string{"post-1"})
	Expect(searchSlugs(germanTenantCtx, "datein ordnr")).Equals([]string{"post-2"})
	Expect(searchSlugs(germanTenantCtx, "xyzxyz")).HasLen(0)
	Expect(searchSlugs(germanTenantCtx, strings.Repeat("a", 300))).HasLen(0)

	similar := &query.FindSimilarPosts{Query: "stundenpaln"}
	Expect(bus.Dispatch(germanTenantCtx, similar)).IsNil()
	Expect(similar.Result).HasLen(1)
}

func TestPostStorage_SearchPosts_HiddenPostDoesNotChangeResult(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Stundenplan drucken", "Bitte als Wochenübersicht", "german", germanTenant.ID, germanJonSnow.ID)
	insertSearchPost(2, "Geheim stundenpaln", "Anderer Mandant", "german", 1, 1)
	_, err := trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Geheim stundenpaln', 'deleted', 3, 'x', $1, $2, $3, $4, true, 'german'), ('Geheim stundenpaln', 'pending', 4, 'x', $1, $2, $3, 0, false, 'german')", time.Now(), germanTenant.ID, germanJonSnow.ID, int(enum.PostDeleted))
	Expect(err).IsNil()

	Expect(searchSlugs(germanTenantCtx, "stundenpaln")).Equals([]string{"post-1"})
	Expect(searchSlugs(germanTenantCtx, "geheim")).HasLen(0)
}

func TestPostStorage_SearchPosts_TypingErrorAndCommonWord(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Stundenplan drucken", "Bitte in der Wochenübersicht", "german", germanTenant.ID, germanJonSnow.ID)
	insertSearchPost(2, "Dateien teilen", "Ordner in der Cloud freigeben", "german", germanTenant.ID, germanJonSnow.ID)
	insertSearchPost(3, "Nicht stören", "Ruhe in der Nacht", "german", germanTenant.ID, germanJonSnow.ID)

	Expect(searchSlugs(germanTenantCtx, "der stundenpaln")[0]).Equals("post-1")
	Expect(searchSlugs(germanTenantCtx, "stundenpaln in")[0]).Equals("post-1")
	Expect(searchSlugs(germanTenantCtx, "ordnr teilen")).Equals([]string{"post-2"})
	Expect(searchSlugs(germanTenantCtx, "sicht")).Equals([]string{"post-1"})
	Expect(searchSlugs(germanTenantCtx, "sicht stundenpaln")).Equals([]string{"post-1"})
}

func TestPostStorage_SearchPosts_WordWithCombiningMarks(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "สวัสดี", "ขอบคุณ", "simple", 1, 1)
	insertSearchPost(2, "नमस्ते दुनिया", "धन्यवाद", "simple", 1, 1)
	insertSearchPost(3, "ตารางเรียนส่งออกเป็นปฏิทิน", "ขอบคุณ", "simple", 1, 1)
	insertSearchPost(4, "Resume export", "Download as file", "english", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "ส่งออก")).Equals([]string{"post-3"})
	Expect(searchSlugs(demoTenantCtx, "हिंदी")).HasLen(0)
	Expect(searchSlugs(demoTenantCtx, "दुनिया")).Equals([]string{"post-2"})
	Expect(searchSlugs(demoTenantCtx, "re\u0301sume\u0301")).Equals([]string{"post-4"})
	Expect(searchSlugs(demoTenantCtx, "ส่ง")).Equals([]string{"post-3"})
}

func TestPostStorage_SearchPosts_LetterWithStackedMarksIsShortWord(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Calendar export", "Download as ics file", "english", 1, 1)
	insertSearchPost(2, "Add a dark mode", "Easier on the eyes", "english", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "a")).Equals([]string{"post-2"})
	Expect(searchSlugs(demoTenantCtx, "a\u0336\u0337\u0338")).HasLen(0)
	Expect(searchSlugs(demoTenantCtx, "a\u0336\u0337\u0338 e\u0336\u0337\u0338 x\u0336\u0337\u0338")).HasLen(0)
	Expect(searchSlugs(demoTenantCtx, "ex\u0336\u0337")).HasLen(0)
	Expect(searchSlugs(demoTenantCtx, "a\u0336\u0337\u0338 calendar")).Equals([]string{"post-1"})
}

func hasPostWord(tenantID int, word string) bool {
	var found bool
	Expect(trx.Scalar(&found, "SELECT EXISTS (SELECT FROM post_words WHERE tenant_id = $1 AND word = $2)", tenantID, word)).IsNil()
	return found
}

func TestPostStorage_PostWords_RemovedWithLastVisiblePost(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Zebrafinch feeder", "Write to brien@example.org or see http://example.com/it's", "english", 1, 1)
	insertSearchPost(2, "Zebrafinch cage", "Bigger please", "english", 1, 1)
	insertSearchPost(3, "Zebrafinch feeder", "Write to brien@example.org or see http://example.com/it's", "english", avengersTenant.ID, 1)
	Expect(hasPostWord(1, "zebrafinch")).IsTrue()
	Expect(hasPostWord(1, "brien@example.org")).IsTrue()
	Expect(hasPostWord(1, "example.com/it's")).IsTrue()
	Expect(hasPostWord(1, "cage")).IsTrue()

	_, err := trx.Execute("UPDATE posts SET response = 'Done', status = $1 WHERE slug = 'post-2' AND tenant_id = 1", enum.PostStarted)
	Expect(err).IsNil()
	Expect(hasPostWord(1, "cage")).IsTrue()

	_, err = trx.Execute("UPDATE posts SET status = $1 WHERE slug = 'post-1' AND tenant_id = 1", enum.PostDeleted)
	Expect(err).IsNil()
	Expect(hasPostWord(1, "brien@example.org")).IsFalse()
	Expect(hasPostWord(1, "example.com/it's")).IsFalse()
	Expect(hasPostWord(1, "feeder")).IsFalse()
	Expect(hasPostWord(1, "zebrafinch")).IsTrue()
	Expect(hasPostWord(avengersTenant.ID, "brien@example.org")).IsTrue()
	Expect(hasPostWord(avengersTenant.ID, "example.com/it's")).IsTrue()
	Expect(hasPostWord(avengersTenant.ID, "feeder")).IsTrue()
	Expect(searchSlugs(demoTenantCtx, "finch")).Equals([]string{"post-2"})

	_, err = trx.Execute("UPDATE posts SET is_approved = false WHERE slug = 'post-2' AND tenant_id = 1")
	Expect(err).IsNil()
	Expect(hasPostWord(1, "zebrafinch")).IsFalse()
	Expect(hasPostWord(1, "cage")).IsFalse()
	Expect(hasPostWord(avengersTenant.ID, "zebrafinch")).IsTrue()

	_, err = trx.Execute("UPDATE posts SET is_approved = true WHERE slug = 'post-2' AND tenant_id = 1")
	Expect(err).IsNil()
	Expect(hasPostWord(1, "zebrafinch")).IsTrue()
	Expect(searchSlugs(demoTenantCtx, "finch")).Equals([]string{"post-2"})

	_, err = trx.Execute("DELETE FROM posts WHERE slug = 'post-3' AND tenant_id = $1", avengersTenant.ID)
	Expect(err).IsNil()
	Expect(hasPostWord(avengersTenant.ID, "zebrafinch")).IsFalse()
	Expect(hasPostWord(1, "zebrafinch")).IsTrue()
}

func TestPostStorage_PostWords_RemovedAfterEdit(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Zebrafinch feeder", "Refill each morning", "english", 1, 1)
	insertSearchPost(2, "Zebrafinch cage", "Clean each morning", "english", 1, 1)

	_, err := trx.Execute("UPDATE posts SET title = 'Parrot feeder', description = 'Refill at night' WHERE slug = 'post-1' AND tenant_id = 1")
	Expect(err).IsNil()
	Expect(hasPostWord(1, "parrot")).IsTrue()
	Expect(hasPostWord(1, "night")).IsTrue()
	Expect(hasPostWord(1, "refil")).IsTrue()
	Expect(hasPostWord(1, "refill")).IsTrue()
	Expect(hasPostWord(1, "zebrafinch")).IsTrue()
	Expect(hasPostWord(1, "morn")).IsTrue()
	Expect(hasPostWord(1, "morning")).IsTrue()

	_, err = trx.Execute("UPDATE posts SET title = 'Parrot cage', description = 'Clean at noon' WHERE slug = 'post-2' AND tenant_id = 1")
	Expect(err).IsNil()
	Expect(hasPostWord(1, "zebrafinch")).IsFalse()
	Expect(hasPostWord(1, "morn")).IsFalse()
	Expect(hasPostWord(1, "morning")).IsFalse()
	Expect(hasPostWord(1, "parrot")).IsTrue()
	Expect(searchSlugs(demoTenantCtx, "finch")).HasLen(0)
	Expect(searchSlugs(demoTenantCtx, "zebrafinsh")).HasLen(0)
}

func TestPostStorage_SearchPosts_ShortWordsAndStopWordsDoNotMatchEverything(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Support C++ syntax highlighting", "For code blocks", "english", 1, 1)
	insertSearchPost(2, "Calendar export", "Download as ics file", "english", 1, 1)
	insertSearchPost(3, "Other theme options", "Dark colors at night", "english", 1, 1)
	insertSearchPost(4, "Add a dark mode", "Easier on the eyes", "english", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "c++")).Equals([]string{"post-1"})
	Expect(searchSlugs(demoTenantCtx, "a")).Equals([]string{"post-4"})
	Expect(searchSlugs(demoTenantCtx, "ex")).Equals([]string{"post-2"})
	Expect(searchSlugs(demoTenantCtx, "da")).Equals([]string{"post-4", "post-3"})
	Expect(searchSlugs(demoTenantCtx, "he")).HasLen(0)
	Expect(searchSlugs(demoTenantCtx, "the calendar")).Equals([]string{"post-2"})
	Expect(searchSlugs(demoTenantCtx, "calender")).Equals([]string{"post-2"})
	Expect(searchSlugs(demoTenantCtx, "exprot")).Equals([]string{"post-2"})
	Expect(searchSlugs(demoTenantCtx, "exqrot")).HasLen(0)
	Expect(searchSlugs(demoTenantCtx, "the")).Equals([]string{"post-4", "post-3"})
}

func TestPostStorage_SearchPosts_ShortWordIsStartOfLongerWord(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Nachrichten sortieren", "Bitte neueste zuerst", "german", germanTenant.ID, germanJonSnow.ID)
	insertSearchPost(2, "Suche nach Datum", "Filter fehlt", "german", germanTenant.ID, germanJonSnow.ID)
	insertSearchPost(3, "Übersetzung verbessern", "Texte sind falsch", "german", germanTenant.ID, germanJonSnow.ID)
	insertSearchPost(4, "Infos über Termine", "Kalender", "german", germanTenant.ID, germanJonSnow.ID)

	Expect(searchSlugs(germanTenantCtx, "nach")).Equals([]string{"post-2", "post-1"})
	Expect(searchSlugs(germanTenantCtx, "über")).Equals([]string{"post-4", "post-3"})
}

func TestPostStorage_SearchPosts_PostWithWrongLanguage(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Fakturor som pdf", "ladda ner", "simple", 1, 1)
	demoTenant.Locale = "sv-SE"

	Expect(searchSlugs(demoTenantCtx, "faktura")).Equals([]string{"post-1"})
}

func TestPostStorage_SearchPosts_LetterVariants(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "تنظیمات کاربری", "x", "simple", 1, 1)
	insertSearchPost(2, "カレンダー同期", "説明", "simple", 1, 1)
	insertSearchPost(3, "忘记了我的密码怎么办", "说明", "simple", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "كاربري")).Equals([]string{"post-1"})
	Expect(searchSlugs(demoTenantCtx, "ｶﾚﾝﾀﾞｰ")).Equals([]string{"post-2"})
	Expect(searchSlugs(demoTenantCtx, "かれんだー")).Equals([]string{"post-2"})
	Expect(searchSlugs(demoTenantCtx, "忘记密码")).Equals([]string{"post-3"})
	Expect(searchSlugs(demoTenantCtx, "删除账户")).HasLen(0)

	insertSearchPost(4, "گزارش ۱۴۰۳", "x", "simple", 1, 1)
	Expect(searchSlugs(demoTenantCtx, "1403")).Equals([]string{"post-4"})

	insertSearchPost(5, "カギの交換", "x", "simple", 1, 1)
	insertSearchPost(6, "かぎの交換", "x", "simple", 1, 1)
	Expect(searchSlugs(demoTenantCtx, "カギ")).Equals([]string{"post-5", "post-6"})
	Expect(searchSlugs(demoTenantCtx, "かぎ")).HasLen(2)
}

func TestSearchPlain(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	for word, expected := range map[string]string{
		"Übersicht":  "ubersicht",
		"Straße":     "strasse",
		"كأإآٱةؤئيى": "کااااهوییی",
		"٠١٢٣٤٥٦٧٨٩": "0123456789",
		"۰۱۲۳۴۵۶۷۸۹": "0123456789",
		"مُدَرِّسـة": "مدرسه",
		"Οδός":       "οδοσ",
		"ｶﾚﾝﾀﾞｰ":     "かれんだー",
		"ァアヲンヴヵヶ":    "ぁあをんゔゕゖ",
		"予約機能":       "予約機能",
	} {
		var plain string
		Expect(trx.Scalar(&plain, "SELECT search_plain($1)", word)).IsNil()
		Expect(plain).Equals(expected)
	}
}

func TestPostStorage_SearchPosts_WordWithDot(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Support Node.js 22 runtime", "", "english", 1, 1)
	insertSearchPost(2, "Upgrade to Vue.js 3", "", "english", 1, 1)
	insertSearchPost(3, "Export as file.csv", "", "english", 1, 1)
	insertSearchPost(4, "API v2.0 endpoints", "", "english", 1, 1)
	insertSearchPost(5, "Use JSON for the export", "", "english", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "Node.js")).Equals([]string{"post-1"})
	Expect(searchSlugs(demoTenantCtx, "node js")).Equals([]string{"post-1"})
	Expect(searchSlugs(demoTenantCtx, "nodejs")).Equals([]string{"post-1"})
	Expect(searchSlugs(demoTenantCtx, "Vue.js")).Equals([]string{"post-2"})
	Expect(searchSlugs(demoTenantCtx, "file.csv")).Equals([]string{"post-3"})
	Expect(searchSlugs(demoTenantCtx, "csv")).Equals([]string{"post-3"})
	Expect(searchSlugs(demoTenantCtx, "v2.0")).Equals([]string{"post-4"})
}

func TestPostStorage_SearchPosts_SameTitleComesFirst(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Timetable for the timetable app", "The timetable in the timetable is a timetable", "english", 1, 1)
	insertSearchPost(2, "Timetable colors", "Timetable", "english", 1, 1)
	insertSearchPost(3, "Timetable", "", "english", 1, 1)
	insertSearchPost(4, "Résumé upload fails", "Résumé upload, résumé upload", "english", 1, 1)
	insertSearchPost(5, "Résumé upload?", "", "english", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "timetable")[0]).Equals("post-3")
	Expect(searchSlugs(demoTenantCtx, " TIMETABLE! ")[0]).Equals("post-3")
	Expect(searchSlugs(demoTenantCtx, "resume  upload")[0]).Equals("post-5")

	similar := &query.FindSimilarPosts{Query: "Timetable"}
	Expect(bus.Dispatch(demoTenantCtx, similar)).IsNil()
	Expect(similar.Result[0].Slug).Equals("post-3")
}

func TestPostStorage_SearchPosts_TextAsTypedComesFirst(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Internet speed on the network", "net", "english", 1, 1)
	insertSearchPost(2, "Offer a C++ library", "", "english", 1, 1)
	insertSearchPost(3, "Offer a C# library", "", "english", 1, 1)
	insertSearchPost(4, "Port the server to .NET 9", "", "english", 1, 1)
	insertSearchPost(5, "V2 has 0 or 1 users", "v2 0 1", "english", 1, 1)
	insertSearchPost(6, "Fix v2.0.1 regression", "", "english", 1, 1)
	insertSearchPost(7, "Column userXid or user id", "user id", "english", 1, 1)
	insertSearchPost(8, "Column name", "Rename user_id", "english", 1, 1)
	insertSearchPost(9, "Discount 100 off", "100 100", "english", 1, 1)
	insertSearchPost(10, "Discount 100% off", "", "english", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "C++")[0]).Equals("post-2")
	Expect(searchSlugs(demoTenantCtx, "c#")[0]).Equals("post-3")
	Expect(searchSlugs(demoTenantCtx, ".net")[0]).Equals("post-4")
	Expect(searchSlugs(demoTenantCtx, "v2.0.1")[0]).Equals("post-6")
	Expect(searchSlugs(demoTenantCtx, "user_id")[0]).Equals("post-8")
	Expect(searchSlugs(demoTenantCtx, "100%")[0]).Equals("post-10")
	Expect(searchSlugs(demoTenantCtx, "it's 'net'")).HasLen(2)
}

func TestPostStorage_SearchPosts_OneLetterDoesNotFindWordsThatStartWithIt(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Calendar export", "Download as ics file", "english", 1, 1)
	insertSearchPost(2, "Custom colors", "Dark mode at night", "english", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "c++")).HasLen(0)
	Expect(searchSlugs(demoTenantCtx, "c")).HasLen(0)
	Expect(searchSlugs(demoTenantCtx, "ca")).Equals([]string{"post-1"})
	Expect(searchSlugs(demoTenantCtx, "cu")).Equals([]string{"post-2"})
}

func TestPostStorage_SearchPosts_WordInsideAnotherWordAfterApprovalAndEdit(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	_, err := trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Vertretungsplanwächter', 'post-1', 1, 'x', $1, $2, $3, 0, false, 'german')", time.Now(), germanTenant.ID, germanJonSnow.ID)
	Expect(err).IsNil()
	Expect(searchSlugs(germanTenantCtx, "wächter")).HasLen(0)

	_, err = trx.Execute("UPDATE posts SET is_approved = true WHERE slug = 'post-1' AND tenant_id = $1", germanTenant.ID)
	Expect(err).IsNil()
	Expect(searchSlugs(germanTenantCtx, "wächter")).Equals([]string{"post-1"})

	_, err = trx.Execute("UPDATE posts SET description = 'Stundenplanexport' WHERE slug = 'post-1' AND tenant_id = $1", germanTenant.ID)
	Expect(err).IsNil()
	Expect(searchSlugs(germanTenantCtx, "export")).Equals([]string{"post-1"})
}

func TestPostStorage_SearchPosts_WordStemOfThePostLanguage(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Study room booking", "", "english", 1, 1)
	insertSearchPost(2, "Overview of case studies", "", "english", 1, 1)
	insertSearchPost(3, "Calender view", "", "english", 1, 1)
	insertSearchPost(4, "Calendar sync", "", "english", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "study")).Equals([]string{"post-1", "post-2"})
	Expect(searchSlugs(demoTenantCtx, "calendar")).Equals([]string{"post-4"})

	insertSearchPost(5, "Расписание", "", "russian", 1, 1)
	insertSearchPost(6, "Экспорт расписания уроков", "", "russian", 1, 1)
	Expect(searchSlugs(demoTenantCtx, "расписание")).Equals([]string{"post-5", "post-6"})
}

func TestPostStorage_SearchPosts_Order(t *testing.T) {
	type searchPost struct{ title, description string }

	testCases := []struct {
		name  string
		query string
		posts []searchPost
	}{
		{"main words before short words and stop words", "how do we export the calendar", []searchPost{{"How do we do the export", ""}, {"Calendar export", ""}}},
		{"more short words first", "export v2", []searchPost{{"Export", strings.Repeat("export ", 20)}, {"Export", "v2"}}},
		{"start of a word with a short word", "export k8", []searchPost{{"Export", strings.Repeat("export ", 20)}, {"Export", "k8s"}}},
		{"fewer typing errors first", "timetaple", []searchPost{{"Shared timetables", ""}, {"One timetable", ""}}},
		{"start of a word before the middle of a word", "plan", []searchPost{{"Stundenplan", ""}, {"Planung", ""}}},
		{"start of a word with an accent before the middle of a word", "eleve", []searchPost{{"Releve", ""}, {"\u00c9l\u00e8ves", ""}}},
		{"rare word before common word and stop word", "support for resend", []searchPost{{"Support for webhooks", "Support for many"}, {"Resend an email", ""}, {"Support for tags", ""}, {"Support for images", ""}}},
		{"title before description with a typing error", "oauthd", []searchPost{{"Sign in with Twitter", "oauth"}, {"Add OAuth", ""}}},
		{"title before description", "export", []searchPost{{"Reports", strings.Repeat("export ", 20)}, {"Export", ""}}},
		{"better text rank first", "calendar", []searchPost{{"First", "calendar"}, {"Second", "calendar calendar calendar"}}},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			SetupDatabaseTest(t)
			defer TeardownDatabaseTest()

			for i, post := range tc.posts {
				insertSearchPost(i+1, post.title, post.description, "english", 1, 1)
			}
			Expect(searchSlugs(demoTenantCtx, tc.query)[:2]).Equals([]string{"post-2", "post-1"})
		})
	}
}

func TestPostStorage_SearchPosts_EqualPostsKeepTheirOrderAndLimit(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	for i := 1; i <= 7; i++ {
		insertSearchPost(i, "Dark mode", "Same text", "english", 1, 1)
	}

	search := &query.SearchPosts{Query: "dark", Limit: "3"}
	Expect(bus.Dispatch(demoTenantCtx, search)).IsNil()
	Expect(search.Result).HasLen(3)
	for i, post := range search.Result {
		Expect(post.Number).Equals(i + 1)
	}

	similar := &query.FindSimilarPosts{Query: "dark"}
	Expect(bus.Dispatch(demoTenantCtx, similar)).IsNil()
	Expect(similar.Result).HasLen(5)
	for i, post := range similar.Result {
		Expect(post.Number).Equals(i + 1)
	}
}

func TestPostStorage_SearchPosts_NumberOfTypingErrors(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Calendar", "", "english", 1, 1)
	insertSearchPost(2, "Export", "", "english", 1, 1)
	insertSearchPost(3, "Timetable", "", "english", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "calandor")).Equals([]string{"post-1"})
	Expect(searchSlugs(demoTenantCtx, "exqorx")).HasLen(0)
	Expect(searchSlugs(demoTenantCtx, "calnedar exprot timetabel")).HasLen(3)
}

func TestPostStorage_SearchPosts_VeryLongWord(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Dark mode", strings.Repeat("a", 255)+" "+strings.Repeat("æ", 128)+" "+strings.Repeat("b", 3000), "english", 1, 1)

	Expect(searchSlugs(demoTenantCtx, strings.Repeat("a", 254)+"x")).Equals([]string{"post-1"})
	Expect(searchSlugs(demoTenantCtx, strings.Repeat("a", 254)+"xx")).HasLen(0)
	Expect(searchSlugs(demoTenantCtx, "x"+strings.Repeat("ae", 126)+"a")).HasLen(0)
	Expect(searchSlugs(demoTenantCtx, "dark")).Equals([]string{"post-1"})
}

func TestPostStorage_SearchPosts_WordsOfOtherTenantDoNotUseTheLimit(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Superstundenplanung", "zalendarium", "simple", 1, 1)

	words := []string{}
	for i := range 400 {
		words = append(words, fmt.Sprintf("x%dplan", i))
	}
	for letter := 'b'; letter <= 'z'; letter++ {
		words = append(words, fmt.Sprintf("calend%crium", letter), fmt.Sprintf("c%clendarium", letter))
	}
	insertSearchPost(1, "Other", strings.Join(words, " "), "simple", avengersTenant.ID, tonyStark.ID)

	Expect(searchSlugs(demoTenantCtx, "plan")).Equals([]string{"post-1"})
	Expect(searchSlugs(demoTenantCtx, "calendarium")).Equals([]string{"post-1"})
}

func TestPostStorage_PostWords_OneWriterForEachTenant(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Dark mode", "", "english", 1, 1)

	var locks int
	Expect(trx.Scalar(&locks, "SELECT COUNT(*) FROM pg_locks WHERE locktype = 'advisory' AND pid = pg_backend_pid() AND classid = 'post_words'::regclass AND objid = 1")).IsNil()
	Expect(locks).Equals(1)
}

func TestPostStorage_SearchPosts_SpecialCharactersInsideWord(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Broken link", `See http://example.com/it's&handbook and C:\temp\logfiles`, "english", 1, 1)
	insertSearchPost(2, "Dark mode", "", "english", 1, 1)

	Expect(searchSlugs(demoTenantCtx, "handbook")).Equals([]string{"post-1"})
	Expect(searchSlugs(demoTenantCtx, "files")).Equals([]string{"post-1"})
}

func TestPostStorage_SearchPosts_UnapprovedPosts(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Dark mode", "", "english", 1, jonSnow.ID)
	insertSearchPost(2, "Dark theme", "", "english", 1, aryaStark.ID)
	_, err := trx.Execute("UPDATE posts SET is_approved = false WHERE slug = 'post-2' AND tenant_id = 1")
	Expect(err).IsNil()

	Expect(searchSlugs(demoTenantCtx, "dark")).Equals([]string{"post-1"})
	Expect(searchSlugs(sansaStarkCtx, "dark")).Equals([]string{"post-1"})
	Expect(searchSlugs(aryaStarkCtx, "dark")).Equals([]string{"post-1", "post-2"})

	moderationCases := []struct {
		ctx      context.Context
		filter   string
		expected string
	}{
		{jonSnowCtx, "pending", "post-2"},
		{jonSnowCtx, "approved", "post-1"},
		{sansaStarkCtx, "pending", "post-1"},
		{demoTenantCtx, "pending", "post-1"},
	}
	for _, tc := range moderationCases {
		search := &query.SearchPosts{Query: "dark", ModerationFilter: tc.filter}
		Expect(bus.Dispatch(tc.ctx, search)).IsNil()
		Expect(search.Result).HasLen(1)
		Expect(search.Result[0].Slug).Equals(tc.expected)
	}

	for ctx, count := range map[context.Context]int{demoTenantCtx: 1, sansaStarkCtx: 1, aryaStarkCtx: 2} {
		similar := &query.FindSimilarPosts{Query: "dark"}
		Expect(bus.Dispatch(ctx, similar)).IsNil()
		Expect(similar.Result).HasLen(count)
	}
}

func TestPostStorage_SearchPosts_WordOnlyInPostWithOtherStatus(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Export", "", "english", 1, 1)
	insertSearchPost(2, "Exprot", "", "english", 1, 1)
	_, err := trx.Execute("UPDATE posts SET status = $1 WHERE slug = 'post-2' AND tenant_id = 1", enum.PostCompleted)
	Expect(err).IsNil()

	Expect(searchSlugs(demoTenantCtx, "exprot")).Equals([]string{"post-1"})
}

func TestPostStorage_FindSimilarPosts_Statuses(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	statuses := []enum.PostStatus{enum.PostDuplicate, enum.PostDeleted, enum.PostOpen, enum.PostStarted, enum.PostPlanned, enum.PostCompleted, enum.PostDeclined}
	for i, status := range statuses {
		insertSearchPost(i+1, "Dark mode", "", "english", 1, 1)
		_, err := trx.Execute("UPDATE posts SET status = $1 WHERE number = $2 AND tenant_id = 1", status, i+1)
		Expect(err).IsNil()
	}

	similar := &query.FindSimilarPosts{Query: "dark"}
	Expect(bus.Dispatch(demoTenantCtx, similar)).IsNil()
	Expect(similar.Result).HasLen(5)
	for _, post := range similar.Result {
		Expect(post.Status == enum.PostDuplicate || post.Status == enum.PostDeleted).IsFalse()
	}
}

func TestPostStorage_FindSimilarPosts_OnlyNoiseWords(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Add support for dark mode", "", "english", 1, 1)

	similar := &query.FindSimilarPosts{Query: "Add support for"}
	Expect(bus.Dispatch(demoTenantCtx, similar)).IsNil()
	Expect(similar.Result).HasLen(0)
}

func TestPostStorage_FindSimilarPosts_OnlyShortWords(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Discount of 12.5 percent", "", "english", 1, 1)
	insertSearchPost(2, "Syntax highlighting for C++", "", "english", 1, 1)
	insertSearchPost(3, "Open to all", "", "english", 1, 1)

	for text, count := range map[string]int{"12.5": 1, "C++": 1, "to": 0} {
		similar := &query.FindSimilarPosts{Query: text}
		Expect(bus.Dispatch(demoTenantCtx, similar)).IsNil()
		Expect(similar.Result).HasLen(count)
	}
}

func TestPostStorage_FindSimilarPosts_IgnoresNoiseWords(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	demoTenant.SearchNoiseWords = "add, support\nfor Hinzufügen"

	insertSearchPost(1, "Add support for webhooks", "", "english", 1, 1)
	insertSearchPost(2, "Dark mode for the editor", "", "english", 1, 1)
	insertSearchPost(3, "Add support for dark mode", "", "english", 1, 1)
	insertSearchPost(4, "Kalender hinzufügen", "", "german", 1, 1)

	similar := &query.FindSimilarPosts{Query: "ADD support, for dark mode"}
	Expect(bus.Dispatch(demoTenantCtx, similar)).IsNil()
	Expect(similar.Result).HasLen(2)
	Expect(similar.Result[0].Slug).Equals("post-2")
	Expect(similar.Result[1].Slug).Equals("post-3")

	similar = &query.FindSimilarPosts{Query: "Add support for dark mode"}
	Expect(bus.Dispatch(demoTenantCtx, similar)).IsNil()
	Expect(similar.Result[0].Slug).Equals("post-3")

	similar = &query.FindSimilarPosts{Query: "Webhooks hinzufügen"}
	Expect(bus.Dispatch(demoTenantCtx, similar)).IsNil()
	Expect(similar.Result).HasLen(1)

	Expect(searchSlugs(demoTenantCtx, "hinzufügen")).Equals([]string{"post-4"})

	demoTenant.SearchNoiseWords = "to"
	insertSearchPost(5, "Messenger to export", "", "english", 1, 1)
	insertSearchPost(6, "Messenger", "To-Do", "english", 1, 1)

	similar = &query.FindSimilarPosts{Query: "To-Do in the messenger"}
	Expect(bus.Dispatch(demoTenantCtx, similar)).IsNil()
	Expect(similar.Result[0].Slug).Equals("post-6")

	demoTenant.SearchNoiseWords = ""
	similar = &query.FindSimilarPosts{Query: "Add support for"}
	Expect(bus.Dispatch(demoTenantCtx, similar)).IsNil()
	Expect(similar.Result).HasLen(2)
}

func TestPostStorage_SearchPosts_StopsAfterTimeout(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Dark mode", "Please add a dark theme", "english", 1, 1)

	var timeout string
	Expect(searchSlugs(demoTenantCtx, "dark")).Equals([]string{"post-1"})
	Expect(trx.Scalar(&timeout, "SHOW statement_timeout")).IsNil()
	Expect(timeout).Equals("0")

	defer func(timeout time.Duration) { env.Config.SearchTimeout = timeout }(env.Config.SearchTimeout)
	env.Config.SearchTimeout = 50 * time.Millisecond

	_, err := trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) SELECT 'Dark mode ' || n, 'bulk-' || n, 100 + n, repeat('dark theme colors night ', 50), now(), 1, 1, 0, true, 'english' FROM generate_series(1, 3000) AS n")
	Expect(err).IsNil()

	search := &query.SearchPosts{Query: "dark theme colors night mode"}
	err = bus.Dispatch(demoTenantCtx, search)
	Expect(err).IsNotNil()
	Expect(errors.Cause(err) == context.Canceled).IsFalse()
	Expect(strings.Contains(err.Error(), "SEARCH_TIMEOUT")).IsTrue()
}

func TestPostStorage_FindSimilarPosts_QueryWithoutWords(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	insertSearchPost(1, "Dark mode", "Please add a dark theme", "english", 1, 1)

	for _, text := range []string{"<->", "😀😀😀", "!!! ???"} {
		similar := &query.FindSimilarPosts{Query: text}
		Expect(bus.Dispatch(demoTenantCtx, similar)).IsNil()
		Expect(similar.Result).HasLen(0)
	}

	similar := &query.FindSimilarPosts{Query: "dark mode!!!"}
	Expect(bus.Dispatch(demoTenantCtx, similar)).IsNil()
	Expect(similar.Result).HasLen(1)
}

func TestPostStorage_SearchChinesePosts_WordInsideTitle(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	_, err := trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('有中文路径下无法使用', 'cjk-post', 1, '说明', $1, 1, 1, 0, true, 'simple')", time.Now())
	Expect(err).IsNil()

	search := &query.SearchPosts{Query: "中文"}
	err = bus.Dispatch(demoTenantCtx, search)
	Expect(err).IsNil()
	Expect(search.Result).HasLen(1)
	Expect(search.Result[0].Slug).Equals("cjk-post")
}

func TestPostStorage_SearchEnglishPosts_CaseInsensitive(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	now := time.Now()

	_, err := trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('API Documentation', 'api-documentation', 1, 'Improve API docs', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Rest API Endpoints', 'rest-api-endpoints', 2, 'Add more REST API endpoints', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	// Search with different cases - all should return same results
	searchLower := &query.SearchPosts{Query: "api"}
	searchUpper := &query.SearchPosts{Query: "API"}
	searchMixed := &query.SearchPosts{Query: "Api"}

	err = bus.Dispatch(demoTenantCtx, searchLower, searchUpper, searchMixed)
	Expect(err).IsNil()

	Expect(searchLower.Result).HasLen(2)
	Expect(searchUpper.Result).HasLen(2)
	Expect(searchMixed.Result).HasLen(2)
}

func TestPostStorage_SearchEnglishPosts_DescriptionMatch(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	now := time.Now()

	_, err := trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Feature Request', 'feature-request-1', 1, 'Add support for exporting data to CSV format', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Another Feature', 'feature-request-2', 2, 'Improve the dashboard layout', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	_, err = trx.Execute("INSERT INTO posts (title, slug, number, description, created_at, tenant_id, user_id, status, is_approved, language) VALUES ('Export Functionality', 'export-functionality', 3, 'Export reports in PDF format', $1, 1, 1, 0, true, 'english')", now)
	Expect(err).IsNil()

	// Search for "export" - should match posts 1 and 3 (one in description, one in title)
	searchExport := &query.SearchPosts{Query: "export"}
	err = bus.Dispatch(demoTenantCtx, searchExport)
	Expect(err).IsNil()
	Expect(searchExport.Result).HasLen(2)

	slugs := map[string]bool{}
	for _, post := range searchExport.Result {
		slugs[post.Slug] = true
	}
	Expect(slugs["feature-request-1"]).IsTrue()
	Expect(slugs["export-functionality"]).IsTrue()
}

func TestPostStorage_AddAndGet(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	postByID := &query.GetPostByID{PostID: newPost.Result.ID}
	postBySlug := &query.GetPostBySlug{Slug: "my-new-post"}
	err = bus.Dispatch(jonSnowCtx, postByID, postBySlug)
	Expect(err).IsNil()

	Expect(postByID.Result.ID).Equals(newPost.Result.ID)
	Expect(postByID.Result.Number).Equals(1)
	Expect(postByID.Result.HasVoted).IsFalse()
	Expect(postByID.Result.VotesCount).Equals(0)
	Expect(postByID.Result.Status).Equals(enum.PostOpen)
	Expect(postByID.Result.Title).Equals("My new post")
	Expect(postByID.Result.Description).Equals("with this description")
	Expect(postByID.Result.User.ID).Equals(1)
	Expect(postByID.Result.User.Name).Equals("Jon Snow")
	Expect(postByID.Result.User.Email).Equals("jon.snow@got.com")

	Expect(postBySlug.Result.ID).Equals(newPost.Result.ID)
	Expect(postBySlug.Result.Number).Equals(1)
	Expect(postBySlug.Result.HasVoted).IsFalse()
	Expect(postBySlug.Result.VotesCount).Equals(0)
	Expect(postBySlug.Result.Status).Equals(enum.PostOpen)
	Expect(postBySlug.Result.Title).Equals("My new post")
	Expect(postBySlug.Result.Description).Equals("with this description")
	Expect(postBySlug.Result.User.ID).Equals(1)
	Expect(postBySlug.Result.User.Name).Equals("Jon Snow")
	Expect(postBySlug.Result.User.Email).Equals("jon.snow@got.com")
}

func TestPostStorage_GetInvalid(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	postByID := &query.GetPostByID{PostID: 1}
	err := bus.Dispatch(jonSnowCtx, postByID)
	Expect(errors.Cause(err)).Equals(app.ErrNotFound)
	Expect(postByID.Result).IsNil()
}

func TestPostStorage_AddAndReturnComments(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx, &cmd.AddNewComment{Post: newPost.Result, Content: "Comment #1"})
	Expect(err).IsNil()

	err = bus.Dispatch(aryaStarkCtx, &cmd.AddNewComment{Post: newPost.Result, Content: "Comment #2"})
	Expect(err).IsNil()

	commentsByPost := &query.GetCommentsByPost{Post: newPost.Result}
	err = bus.Dispatch(aryaStarkCtx, commentsByPost)
	Expect(err).IsNil()
	Expect(commentsByPost.Result).HasLen(2)

	Expect(commentsByPost.Result[0].Content).Equals("Comment #2")
	Expect(commentsByPost.Result[0].User.Name).Equals("Arya Stark")
	Expect(commentsByPost.Result[1].Content).Equals("Comment #1")
	Expect(commentsByPost.Result[1].User.Name).Equals("Jon Snow")
}

func TestPostStorage_AddGetUpdateComment(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	addNewComment := &cmd.AddNewComment{Post: newPost.Result, Content: "Comment #1"}
	err = bus.Dispatch(jonSnowCtx, addNewComment)
	Expect(err).IsNil()

	commentByID := &query.GetCommentByID{CommentID: addNewComment.Result.ID}
	err = bus.Dispatch(jonSnowCtx, commentByID)
	Expect(err).IsNil()

	Expect(commentByID.Result.ID).Equals(addNewComment.Result.ID)
	Expect(commentByID.Result.Content).Equals("Comment #1")
	Expect(commentByID.Result.User.ID).Equals(jonSnow.ID)
	Expect(commentByID.Result.EditedAt).IsNil()
	Expect(commentByID.Result.EditedBy).IsNil()

	updateComment := &cmd.UpdateComment{CommentID: addNewComment.Result.ID, Content: "Comment #1 with edit"}
	err = bus.Dispatch(aryaStarkCtx, updateComment)
	Expect(err).IsNil()

	err = bus.Dispatch(aryaStarkCtx, commentByID)
	Expect(err).IsNil()

	Expect(commentByID.Result.ID).Equals(addNewComment.Result.ID)
	Expect(commentByID.Result.Content).Equals("Comment #1 with edit")
	Expect(commentByID.Result.User.ID).Equals(jonSnow.ID)
	Expect(commentByID.Result.EditedAt).IsNotNil()
	Expect(commentByID.Result.EditedBy.ID).Equals(aryaStark.ID)
}

func TestPostStorage_AddDeleteComment(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	addNewComment := &cmd.AddNewComment{Post: newPost.Result, Content: "Comment #1"}
	err = bus.Dispatch(jonSnowCtx, addNewComment)
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx, &cmd.DeleteComment{CommentID: addNewComment.Result.ID})
	Expect(err).IsNil()

	commentByID := &query.GetCommentByID{CommentID: addNewComment.Result.ID}
	err = bus.Dispatch(jonSnowCtx, commentByID)
	Expect(err).Equals(app.ErrNotFound)
	Expect(commentByID.Result).IsNil()
}

func TestPostStorage_AddReplyComment(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	parent := &cmd.AddNewComment{Post: newPost.Result, Content: "Parent"}
	err = bus.Dispatch(jonSnowCtx, parent)
	Expect(err).IsNil()
	Expect(parent.Result.ParentID).IsNil()

	reply := &cmd.AddNewComment{Post: newPost.Result, ParentID: &parent.Result.ID, Content: "Reply"}
	err = bus.Dispatch(aryaStarkCtx, reply)
	Expect(err).IsNil()
	Expect(*reply.Result.ParentID).Equals(parent.Result.ID)

	commentByID := &query.GetCommentByID{CommentID: reply.Result.ID}
	err = bus.Dispatch(jonSnowCtx, commentByID)
	Expect(err).IsNil()
	Expect(*commentByID.Result.ParentID).Equals(parent.Result.ID)

	commentsByPost := &query.GetCommentsByPost{Post: newPost.Result}
	err = bus.Dispatch(jonSnowCtx, commentsByPost)
	Expect(err).IsNil()
	Expect(commentsByPost.Result).HasLen(2)
	Expect(*commentsByPost.Result[0].ParentID).Equals(parent.Result.ID)
	Expect(commentsByPost.Result[1].ParentID).IsNil()

	// Deleting the parent keeps the reply, which the UI shows under a "deleted" placeholder
	err = bus.Dispatch(jonSnowCtx, &cmd.DeleteComment{CommentID: parent.Result.ID})
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx, commentsByPost)
	Expect(err).IsNil()
	Expect(commentsByPost.Result).HasLen(1)
	Expect(commentsByPost.Result[0].ID).Equals(reply.Result.ID)
	Expect(*commentsByPost.Result[0].ParentID).Equals(parent.Result.ID)
}

func TestPostStorage_AddReplyComment_ParentFromOtherTenant(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	demoPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, demoPost)
	Expect(err).IsNil()

	demoComment := &cmd.AddNewComment{Post: demoPost.Result, Content: "Demo comment"}
	err = bus.Dispatch(jonSnowCtx, demoComment)
	Expect(err).IsNil()

	avengersPost := &cmd.AddNewPost{Title: "Avengers post", Description: "with this description"}
	err = bus.Dispatch(tonyStarkCtx, avengersPost)
	Expect(err).IsNil()

	// The composite (parent_id, tenant_id) foreign key rejects a parent from another tenant
	reply := &cmd.AddNewComment{Post: avengersPost.Result, ParentID: &demoComment.Result.ID, Content: "Sneaky reply"}
	err = bus.Dispatch(tonyStarkCtx, reply)
	Expect(err).IsNotNil()
	Expect(err.Error()).ContainsSubstring("comments_parent_id_fkey")
}

func TestPostStorage_GetCommentByID_WithPostID(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	post1 := &cmd.AddNewPost{Title: "My first post", Description: "with this description"}
	post2 := &cmd.AddNewPost{Title: "My second post", Description: "with this description"}
	bus.MustDispatch(jonSnowCtx, post1, post2)

	addNewComment := &cmd.AddNewComment{Post: post1.Result, Content: "Comment #1"}
	bus.MustDispatch(aryaStarkCtx, addNewComment)

	commentByID := &query.GetCommentByID{CommentID: addNewComment.Result.ID, PostID: post1.Result.ID}
	err := bus.Dispatch(demoTenantCtx, commentByID)
	Expect(err).IsNil()
	Expect(commentByID.Result.ID).Equals(addNewComment.Result.ID)

	commentByID = &query.GetCommentByID{CommentID: addNewComment.Result.ID, PostID: post2.Result.ID}
	err = bus.Dispatch(demoTenantCtx, commentByID)
	Expect(errors.Cause(err)).Equals(app.ErrNotFound)
	Expect(commentByID.Result).IsNil()

	commentByID = &query.GetCommentByID{CommentID: addNewComment.Result.ID}
	err = bus.Dispatch(demoTenantCtx, commentByID)
	Expect(err).IsNil()
	Expect(commentByID.Result.ID).Equals(addNewComment.Result.ID)
}

// Fetching a single comment relies on GetPostByNumber hiding posts that the caller can't see
func TestPostStorage_GetPostByNumber_HiddenPostsForCommentLookup(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	bus.MustDispatch(sansaStarkCtx, newPost)
	bus.MustDispatch(sansaStarkCtx, &cmd.AddNewComment{Post: newPost.Result, Content: "Comment #1"})

	_, err := trx.Execute("UPDATE posts SET is_approved = false WHERE id = $1", newPost.Result.ID)
	Expect(err).IsNil()

	for _, ctx := range []context.Context{demoTenantCtx, aryaStarkCtx} {
		postByNumber := &query.GetPostByNumber{Number: newPost.Result.Number}
		err = bus.Dispatch(ctx, postByNumber)
		Expect(errors.Cause(err)).Equals(app.ErrNotFound)
	}

	for _, ctx := range []context.Context{sansaStarkCtx, jonSnowCtx} {
		postByNumber := &query.GetPostByNumber{Number: newPost.Result.Number}
		err = bus.Dispatch(ctx, postByNumber)
		Expect(err).IsNil()
	}

	bus.MustDispatch(jonSnowCtx, &cmd.SetPostResponse{Post: newPost.Result, Text: "Declined", Status: enum.PostDeleted})

	for _, ctx := range []context.Context{demoTenantCtx, aryaStarkCtx, sansaStarkCtx, jonSnowCtx} {
		postByNumber := &query.GetPostByNumber{Number: newPost.Result.Number}
		err = bus.Dispatch(ctx, postByNumber)
		Expect(errors.Cause(err)).Equals(app.ErrNotFound)
	}
}

func TestPostStorage_AddAndGet_DifferentTenants(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	jonSnowNewPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, jonSnowNewPost)
	Expect(err).IsNil()

	tonyStarkNewPost := &cmd.AddNewPost{Title: "My other post", Description: "with other description"}
	err = bus.Dispatch(tonyStarkCtx, tonyStarkNewPost)
	Expect(err).IsNil()

	getDemoTenantPost1 := &query.GetPostByNumber{Number: 1}
	err = bus.Dispatch(demoTenantCtx, getDemoTenantPost1)
	Expect(err).IsNil()
	Expect(getDemoTenantPost1.Result.ID).Equals(jonSnowNewPost.Result.ID)
	Expect(getDemoTenantPost1.Result.Number).Equals(1)
	Expect(getDemoTenantPost1.Result.Title).Equals("My new post")
	Expect(getDemoTenantPost1.Result.Slug).Equals("my-new-post")

	getAvengersPost1 := &query.GetPostByNumber{Number: 1}
	err = bus.Dispatch(avengersTenantCtx, getAvengersPost1)
	Expect(err).IsNil()
	Expect(getAvengersPost1.Result.ID).Equals(tonyStarkNewPost.Result.ID)
	Expect(getAvengersPost1.Result.Number).Equals(1)
	Expect(getAvengersPost1.Result.Title).Equals("My other post")
	Expect(getAvengersPost1.Result.Slug).Equals("my-other-post")
}

func TestPostStorage_Update(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx, &cmd.UpdatePost{Post: newPost.Result, Title: "The new title", Description: "With the new description"})
	Expect(err).IsNil()

	getPost := &query.GetPostByID{PostID: newPost.Result.ID}
	err = bus.Dispatch(jonSnowCtx, getPost)
	Expect(err).IsNil()
	Expect(getPost.Result.Title).Equals("The new title")
	Expect(getPost.Result.Description).Equals("With the new description")
	Expect(getPost.Result.Slug).Equals("the-new-title")
}

func TestPostStorage_AddVote(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx, &cmd.AddVote{Post: newPost.Result, User: aryaStark})
	Expect(err).IsNil()

	getPost := &query.GetPostByID{PostID: newPost.Result.ID}
	err = bus.Dispatch(jonSnowCtx, getPost)
	Expect(err).IsNil()
	Expect(getPost.Result.HasVoted).IsFalse()
	Expect(getPost.Result.VotesCount).Equals(1)

	err = bus.Dispatch(jonSnowCtx, &cmd.AddVote{Post: newPost.Result, User: jonSnow})
	Expect(err).IsNil()

	getPost = &query.GetPostByID{PostID: newPost.Result.ID}
	err = bus.Dispatch(jonSnowCtx, getPost)
	Expect(err).IsNil()
	Expect(getPost.Result.HasVoted).IsTrue()
	Expect(getPost.Result.VotesCount).Equals(2)
}

func TestPostStorage_AddVote_Twice(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	err = bus.Dispatch(
		jonSnowCtx,
		&cmd.AddVote{Post: newPost.Result, User: jonSnow},
		&cmd.AddVote{Post: newPost.Result, User: jonSnow},
	)
	Expect(err).IsNil()

	getPost := &query.GetPostByID{PostID: newPost.Result.ID}
	err = bus.Dispatch(jonSnowCtx, getPost)
	Expect(err).IsNil()
	Expect(getPost.Result.HasVoted).IsTrue()
	Expect(getPost.Result.VotesCount).Equals(1)
}

func TestPostStorage_RemoveVote(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	err = bus.Dispatch(
		jonSnowCtx,
		&cmd.AddVote{Post: newPost.Result, User: jonSnow},
		&cmd.RemoveVote{Post: newPost.Result, User: jonSnow},
	)
	Expect(err).IsNil()

	getPost := &query.GetPostByID{PostID: newPost.Result.ID}
	err = bus.Dispatch(jonSnowCtx, getPost)
	Expect(err).IsNil()
	Expect(getPost.Result.HasVoted).IsFalse()
	Expect(getPost.Result.VotesCount).Equals(0)
}

func TestPostStorage_RemoveVote_Twice(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	err = bus.Dispatch(
		jonSnowCtx,
		&cmd.AddVote{Post: newPost.Result, User: jonSnow},
		&cmd.RemoveVote{Post: newPost.Result, User: jonSnow},
		&cmd.RemoveVote{Post: newPost.Result, User: jonSnow},
	)
	Expect(err).IsNil()

	getPost := &query.GetPostByID{PostID: newPost.Result.ID}
	err = bus.Dispatch(jonSnowCtx, getPost)
	Expect(err).IsNil()
	Expect(getPost.Result.HasVoted).IsFalse()
	Expect(getPost.Result.VotesCount).Equals(0)
}

func TestPostStorage_SetResponse(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx, &cmd.SetPostResponse{Post: newPost.Result, Text: "We liked this post", Status: enum.PostStarted})
	Expect(err).IsNil()

	getPost := &query.GetPostByID{PostID: newPost.Result.ID}
	err = bus.Dispatch(jonSnowCtx, getPost)
	Expect(err).IsNil()
	Expect(getPost.Result.Response.Text).Equals("We liked this post")
	Expect(getPost.Result.Status).Equals(enum.PostStarted)
	Expect(getPost.Result.Response.User.ID).Equals(1)
}

func TestPostStorage_SetResponse_KeepOpen(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx, &cmd.SetPostResponse{Post: newPost.Result, Text: "We liked this post", Status: enum.PostOpen})
	Expect(err).IsNil()
}

func TestPostStorage_SetResponse_ChangeText(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	getPost := &query.GetPostByID{PostID: newPost.Result.ID}

	bus.MustDispatch(jonSnowCtx, &cmd.SetPostResponse{Post: newPost.Result, Text: "We liked this post", Status: enum.PostStarted})
	bus.MustDispatch(jonSnowCtx, getPost)
	firstResponseAt := getPost.Result.Response.RespondedAt

	bus.MustDispatch(jonSnowCtx, &cmd.SetPostResponse{Post: newPost.Result, Text: "We liked this post and we'll work on it", Status: enum.PostStarted})
	bus.MustDispatch(jonSnowCtx, getPost)
	Expect(getPost.Result.Response.RespondedAt).Equals(firstResponseAt)

	bus.MustDispatch(jonSnowCtx, &cmd.SetPostResponse{Post: newPost.Result, Text: "We finished it", Status: enum.PostCompleted})
	bus.MustDispatch(jonSnowCtx, getPost)
	Expect(getPost.Result.Response.RespondedAt).TemporarilySimilar(firstResponseAt, time.Second)
}

func TestPostStorage_SetResponse_AsDuplicate(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost1 := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost1)
	Expect(err).IsNil()

	newPost2 := &cmd.AddNewPost{Title: "My other post", Description: "with similar description"}
	err = bus.Dispatch(aryaStarkCtx, newPost2)
	Expect(err).IsNil()

	err = bus.Dispatch(
		jonSnowCtx,
		&cmd.AddVote{Post: newPost1.Result, User: jonSnow},
		&cmd.AddVote{Post: newPost2.Result, User: aryaStark},
		&cmd.MarkPostAsDuplicate{Post: newPost2.Result, Original: newPost1.Result},
	)
	Expect(err).IsNil()

	getPost1 := &query.GetPostByID{PostID: newPost1.Result.ID}
	getPost2 := &query.GetPostByID{PostID: newPost2.Result.ID}
	err = bus.Dispatch(aryaStarkCtx, getPost1, getPost2)
	Expect(err).IsNil()

	Expect(getPost1.Result.VotesCount).Equals(2)
	Expect(getPost1.Result.Status).Equals(enum.PostOpen)
	Expect(getPost1.Result.Response).IsNil()

	Expect(getPost2.Result.Response.Text).Equals("")
	Expect(getPost2.Result.VotesCount).Equals(1)
	Expect(getPost2.Result.Status).Equals(enum.PostDuplicate)
	Expect(getPost2.Result.Response.User.ID).Equals(1)
	Expect(getPost2.Result.Response.Original.Number).Equals(newPost1.Result.Number)
	Expect(getPost2.Result.Response.Original.Title).Equals(newPost1.Result.Title)
	Expect(getPost2.Result.Response.Original.Slug).Equals(newPost1.Result.Slug)
	Expect(getPost2.Result.Response.Original.Status).Equals(newPost1.Result.Status)
}

func TestPostStorage_SetResponse_AsDeleted(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	bus.MustDispatch(jonSnowCtx, &cmd.AddNewNotification{User: aryaStark, Title: "New comment", Link: "/posts/1", PostID: newPost.Result.ID})

	bus.MustDispatch(jonSnowCtx, &cmd.SetPostResponse{Post: newPost.Result, Text: "Spam!", Status: enum.PostDeleted})

	activeNotifications := &query.GetActiveNotifications{}
	bus.MustDispatch(aryaStarkCtx, activeNotifications)
	Expect(activeNotifications.Result).HasLen(0)

	postByID := &query.GetPostByID{PostID: newPost.Result.ID}
	err = bus.Dispatch(aryaStarkCtx, postByID)
	Expect(errors.Cause(err)).Equals(app.ErrNotFound)
	Expect(postByID.Result).IsNil()

	postByNumber := &query.GetPostByNumber{Number: newPost.Result.Number}
	err = bus.Dispatch(aryaStarkCtx, postByNumber)
	Expect(errors.Cause(err)).Equals(app.ErrNotFound)
	Expect(postByNumber.Result).IsNil()
}

func TestPostStorage_AddVote_ClosedPost(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx,
		&cmd.SetPostResponse{Post: newPost.Result, Text: "We liked this post", Status: enum.PostCompleted},
		&cmd.AddVote{Post: newPost.Result, User: jonSnow},
	)
	Expect(err).IsNil()

	getPost := &query.GetPostByNumber{Number: newPost.Result.Number}
	err = bus.Dispatch(aryaStarkCtx, getPost)
	Expect(err).IsNil()
	Expect(getPost.Result.VotesCount).Equals(0)
}

func TestPostStorage_RemoveVote_ClosedPost(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	bus.MustDispatch(
		jonSnowCtx,
		&cmd.AddVote{Post: newPost.Result, User: jonSnow},
		&cmd.SetPostResponse{Post: newPost.Result, Text: "We liked this post", Status: enum.PostCompleted},
		&cmd.RemoveVote{Post: newPost.Result, User: jonSnow},
	)

	getPost := &query.GetPostByNumber{Number: newPost.Result.Number}
	err = bus.Dispatch(jonSnowCtx, getPost)
	Expect(err).IsNil()
	Expect(getPost.Result.VotesCount).Equals(1)
}

func TestPostStorage_WithTags(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(aryaStarkCtx, newPost)
	Expect(err).IsNil()

	addBug := &cmd.AddNewTag{Name: "Bug", Color: "FF0000", IsPublic: true}
	addFeatureRequest := &cmd.AddNewTag{Name: "Feature Request", Color: "00FF00", IsPublic: false}
	bus.MustDispatch(jonSnowCtx, addBug, addFeatureRequest)
	bus.MustDispatch(jonSnowCtx, &cmd.AssignTag{Tag: addBug.Result, Post: newPost.Result})
	bus.MustDispatch(jonSnowCtx, &cmd.AssignTag{Tag: addFeatureRequest.Result, Post: newPost.Result})

	getPost := &query.GetPostByNumber{Number: newPost.Result.Number}
	err = bus.Dispatch(aryaStarkCtx, getPost)
	Expect(err).IsNil()
	Expect(getPost.Result.Tags).HasLen(1)
	Expect(getPost.Result.Tags[0]).Equals(addBug.Result.Slug)

	err = bus.Dispatch(jonSnowCtx, getPost)
	Expect(err).IsNil()
	Expect(getPost.Result.Tags).HasLen(2)
	Expect(getPost.Result.Tags[0]).Equals(addBug.Result.Slug)
	Expect(getPost.Result.Tags[1]).Equals(addFeatureRequest.Result.Slug)
}

func TestGetPosts_Different_Statuses(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "New Post, hello there.", Description: "with this description 3"}
	startedPost := &cmd.AddNewPost{Title: "Started Post, yes we're doing this", Description: "with this description"}
	completedPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description 2"}
	duplicatePost := &cmd.AddNewPost{Title: "New Post, hello there again", Description: "with this description 2"}
	declinedPost := &cmd.AddNewPost{Title: "Nope, not this", Description: "with this description 2"}
	plannedPost := &cmd.AddNewPost{Title: "Yes we're going to do this", Description: "with this description 2"}
	err := bus.Dispatch(aryaStarkCtx, startedPost, completedPost, newPost, duplicatePost, declinedPost, plannedPost)
	Expect(err).IsNil()

	addBug := &cmd.AddNewTag{Name: "Bug", Color: "FF0000", IsPublic: true}
	addFeatureRequest := &cmd.AddNewTag{Name: "Feature Request", Color: "00FF00", IsPublic: false}
	voteForPostRequest := &cmd.AddVote{Post: newPost.Result, User: aryaStark}
	bus.MustDispatch(aryaStarkCtx, addBug, addFeatureRequest, voteForPostRequest)
	bus.MustDispatch(aryaStarkCtx, &cmd.AssignTag{Tag: addBug.Result, Post: newPost.Result})
	bus.MustDispatch(aryaStarkCtx, &cmd.AssignTag{Tag: addFeatureRequest.Result, Post: newPost.Result})
	bus.MustDispatch(aryaStarkCtx, &cmd.AssignTag{Tag: addBug.Result, Post: completedPost.Result})
	bus.MustDispatch(aryaStarkCtx, &cmd.AssignTag{Tag: addFeatureRequest.Result, Post: completedPost.Result})

	completedPostResponse := &cmd.SetPostResponse{Post: completedPost.Result, Text: "We're doing this", Status: enum.PostCompleted}
	startedPostResponse := &cmd.SetPostResponse{Post: startedPost.Result, Text: "We're doing this", Status: enum.PostStarted}
	declinedPostResponse := &cmd.SetPostResponse{Post: declinedPost.Result, Text: "We're not doing this", Status: enum.PostDeclined}
	plannedPostResponse := &cmd.SetPostResponse{Post: plannedPost.Result, Text: "This is planned", Status: enum.PostPlanned}
	duplicatePostResponse := &cmd.SetPostResponse{Post: duplicatePost.Result, Text: "This is a dupe", Status: enum.PostDeclined}

	err = bus.Dispatch(aryaStarkCtx, startedPostResponse, completedPostResponse, duplicatePostResponse, declinedPostResponse, plannedPostResponse)
	Expect(err).IsNil()

	testCases := []struct {
		name          string
		searchParams  *query.SearchPosts
		expectedCount int
		expectedIDs   []int
	}{
		{
			name:          "Default Search (Everything except declined, completed and duplicate)",
			searchParams:  &query.SearchPosts{},
			expectedCount: 3,
			expectedIDs:   []int{startedPost.Result.ID, newPost.Result.ID, plannedPost.Result.ID},
		},
		{
			name: "Started and Completed",
			searchParams: &query.SearchPosts{
				Statuses: []enum.PostStatus{enum.PostStarted, enum.PostCompleted},
			},
			expectedCount: 2,
			expectedIDs:   []int{startedPost.Result.ID, completedPost.Result.ID},
		},
		{
			name: "Only Started",
			searchParams: &query.SearchPosts{
				Statuses: []enum.PostStatus{enum.PostStarted},
			},
			expectedCount: 1,
			expectedIDs:   []int{startedPost.Result.ID},
		},
		{
			name: "My votes only",
			searchParams: &query.SearchPosts{
				MyVotesOnly: true,
			},
			expectedCount: 1,
			expectedIDs:   []int{newPost.Result.ID},
		},
		{
			name: "Legacy view for my votes only should still work",
			searchParams: &query.SearchPosts{
				View: "my-votes",
			},
			expectedCount: 1,
			expectedIDs:   []int{newPost.Result.ID},
		},
		{
			name: "All statuses",
			searchParams: &query.SearchPosts{
				Statuses: []enum.PostStatus{
					enum.PostStarted,
					enum.PostCompleted,
					enum.PostDeclined,
					enum.PostDuplicate,
					enum.PostPlanned,
					enum.PostOpen,
				},
			},
			expectedCount: 6,
			expectedIDs:   []int{startedPost.Result.ID, completedPost.Result.ID, newPost.Result.ID, duplicatePost.Result.ID, declinedPost.Result.ID, plannedPost.Result.ID},
		},
		{
			name: "Completed, with bug tag",
			searchParams: &query.SearchPosts{
				Statuses: []enum.PostStatus{enum.PostCompleted},
				Tags:     []string{addBug.Result.Slug},
			},
			expectedCount: 1,
			expectedIDs:   []int{completedPost.Result.ID},
		},
		{
			name: "Open and Completed, with bug tag",
			searchParams: &query.SearchPosts{
				Statuses: []enum.PostStatus{enum.PostCompleted, enum.PostOpen},
				Tags:     []string{addBug.Result.Slug},
			},
			expectedCount: 2,
			expectedIDs:   []int{completedPost.Result.ID, newPost.Result.ID},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err = bus.Dispatch(aryaStarkCtx, tc.searchParams)
			Expect(err).IsNil()
			Expect(tc.searchParams.Result).HasLen(tc.expectedCount)

			foundIDs := make([]int, len(tc.searchParams.Result))
			for i, post := range tc.searchParams.Result {
				foundIDs[i] = post.ID
			}
			Expect(foundIDs).ContainsOnly(tc.expectedIDs)
		})
	}

}

func TestSearchPosts_RespectsFilters(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	openPost := &cmd.AddNewPost{Title: "kanban open ticket", Description: "first kanban post"}
	startedPost := &cmd.AddNewPost{Title: "kanban started flow", Description: "second kanban post"}
	completedPost := &cmd.AddNewPost{Title: "kanban completed item", Description: "third kanban post"}
	openByJon := &cmd.AddNewPost{Title: "kanban open from jon", Description: "fourth kanban post"}
	err := bus.Dispatch(aryaStarkCtx, openPost, completedPost)
	Expect(err).IsNil()
	err = bus.Dispatch(jonSnowCtx, startedPost, openByJon)
	Expect(err).IsNil()

	bus.MustDispatch(aryaStarkCtx,
		&cmd.SetPostResponse{Post: startedPost.Result, Text: "Working on it", Status: enum.PostStarted},
		&cmd.SetPostResponse{Post: completedPost.Result, Text: "Done", Status: enum.PostCompleted},
	)

	addBug := &cmd.AddNewTag{Name: "Bug", Color: "FF0000", IsPublic: true}
	bus.MustDispatch(aryaStarkCtx, addBug)
	bus.MustDispatch(aryaStarkCtx, &cmd.AssignTag{Tag: addBug.Result, Post: startedPost.Result})

	bus.MustDispatch(aryaStarkCtx, &cmd.AddVote{Post: openPost.Result, User: aryaStark})

	testCases := []struct {
		name          string
		searchParams  *query.SearchPosts
		expectedCount int
		expectedIDs   []int
	}{
		{
			name:          "Default search excludes Completed and Declined",
			searchParams:  &query.SearchPosts{Query: "kanban"},
			expectedCount: 3,
			expectedIDs:   []int{openPost.Result.ID, startedPost.Result.ID, openByJon.Result.ID},
		},
		{
			name: "Search with explicit Completed status",
			searchParams: &query.SearchPosts{
				Query:    "kanban",
				Statuses: []enum.PostStatus{enum.PostCompleted},
			},
			expectedCount: 1,
			expectedIDs:   []int{completedPost.Result.ID},
		},
		{
			name: "Search with explicit Open status",
			searchParams: &query.SearchPosts{
				Query:    "kanban",
				Statuses: []enum.PostStatus{enum.PostOpen},
			},
			expectedCount: 2,
			expectedIDs:   []int{openPost.Result.ID, openByJon.Result.ID},
		},
		{
			name: "Search with tag filter",
			searchParams: &query.SearchPosts{
				Query: "kanban",
				Tags:  []string{addBug.Result.Slug},
			},
			expectedCount: 1,
			expectedIDs:   []int{startedPost.Result.ID},
		},
		{
			name: "Search with MyVotesOnly",
			searchParams: &query.SearchPosts{
				Query:       "kanban",
				MyVotesOnly: true,
			},
			expectedCount: 1,
			expectedIDs:   []int{openPost.Result.ID},
		},
		{
			name: "Search with MyPostsOnly",
			searchParams: &query.SearchPosts{
				Query:       "kanban",
				MyPostsOnly: true,
			},
			expectedCount: 1,
			expectedIDs:   []int{openPost.Result.ID},
		},
		{
			name: "Search with NoTagsOnly",
			searchParams: &query.SearchPosts{
				Query:      "kanban",
				NoTagsOnly: true,
			},
			expectedCount: 2,
			expectedIDs:   []int{openPost.Result.ID, openByJon.Result.ID},
		},
		{
			name: "Search with NoTagsOnly applies the filter before the limit",
			searchParams: &query.SearchPosts{
				Query:      "kanban",
				NoTagsOnly: true,
				Limit:      "2",
			},
			expectedCount: 2,
			expectedIDs:   []int{openPost.Result.ID, openByJon.Result.ID},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			err = bus.Dispatch(aryaStarkCtx, tc.searchParams)
			Expect(err).IsNil()
			Expect(tc.searchParams.Result).HasLen(tc.expectedCount)

			foundIDs := make([]int, len(tc.searchParams.Result))
			for i, post := range tc.searchParams.Result {
				foundIDs[i] = post.ID
			}
			Expect(foundIDs).ContainsOnly(tc.expectedIDs)
		})
	}
}

func TestPostStorage_IsReferenced(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost1 := &cmd.AddNewPost{Title: "My first post", Description: "with this description"}
	newPost2 := &cmd.AddNewPost{Title: "My second post", Description: "with this description"}
	newPost3 := &cmd.AddNewPost{Title: "My third post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost1, newPost2, newPost3)
	Expect(err).IsNil()

	bus.MustDispatch(jonSnowCtx, &cmd.MarkPostAsDuplicate{Post: newPost2.Result, Original: newPost3.Result})
	bus.MustDispatch(jonSnowCtx, &cmd.MarkPostAsDuplicate{Post: newPost3.Result, Original: newPost1.Result})

	isReferenced1 := &query.PostIsReferenced{PostID: newPost1.Result.ID}
	isReferenced2 := &query.PostIsReferenced{PostID: newPost2.Result.ID}
	isReferenced3 := &query.PostIsReferenced{PostID: newPost3.Result.ID}

	err = bus.Dispatch(jonSnowCtx, isReferenced1, isReferenced2, isReferenced3)
	Expect(err).IsNil()
	Expect(isReferenced1.Result).IsTrue()
	Expect(isReferenced2.Result).IsFalse()
	Expect(isReferenced3.Result).IsTrue()
}

func TestPostStorage_ListVotesOfPost(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	bus.MustDispatch(jonSnowCtx, &cmd.AddVote{Post: newPost.Result, User: jonSnow})
	bus.MustDispatch(jonSnowCtx, &cmd.AddVote{Post: newPost.Result, User: aryaStark})

	listVotes := &query.ListPostVotes{PostID: newPost.Result.ID, IncludeEmail: true}
	err = bus.Dispatch(jonSnowCtx, listVotes)
	Expect(err).IsNil()
	Expect(listVotes.Result).HasLen(2)

	Expect(listVotes.Result[0].CreatedAt).TemporarilySimilar(time.Now(), 5*time.Second)
	Expect(listVotes.Result[0].User.Name).Equals("Jon Snow")
	Expect(listVotes.Result[0].User.Email).Equals("jon.snow@got.com")

	Expect(listVotes.Result[1].CreatedAt).TemporarilySimilar(time.Now(), 5*time.Second)
	Expect(listVotes.Result[1].User.Name).Equals("Arya Stark")
	Expect(listVotes.Result[1].User.Email).Equals("arya.stark@got.com")
}

func TestPostStorage_Attachments(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost1 := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	newPost2 := &cmd.AddNewPost{Title: "My other post", Description: "with another description"}
	err := bus.Dispatch(jonSnowCtx, newPost1, newPost2)
	Expect(err).IsNil()

	getAttachments1 := &query.GetAttachments{Post: newPost1.Result}
	getAttachments2 := &query.GetAttachments{Post: newPost2.Result}

	err = bus.Dispatch(jonSnowCtx, getAttachments1)
	Expect(err).IsNil()
	Expect(getAttachments1.Result).HasLen(0)

	bytes, err := os.ReadFile(env.Path("favicon.png"))
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx, &cmd.SetAttachments{
		Post: newPost1.Result,
		Attachments: []*dto.ImageUpload{
			{
				BlobKey: "12345-test.png",
				Upload: &dto.ImageUploadData{
					FileName:    "test.png",
					ContentType: "image/png",
					Content:     bytes,
				},
			},
		},
	})
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx, getAttachments1, getAttachments2)
	Expect(err).IsNil()
	Expect(getAttachments1.Result).HasLen(1)
	Expect(getAttachments1.Result[0]).Equals("12345-test.png")
	Expect(getAttachments2.Result).HasLen(0)

	err = bus.Dispatch(jonSnowCtx, &cmd.SetAttachments{
		Post: newPost2.Result,
		Attachments: []*dto.ImageUpload{
			{
				BlobKey: "12345-test.png",
				Remove:  true,
			},
			{
				BlobKey: "67890-test2.png",
				Upload: &dto.ImageUploadData{
					FileName:    "test2.png",
					ContentType: "image/png",
					Content:     bytes,
				},
			},
			{
				BlobKey: "67890-test6.png",
				Upload: &dto.ImageUploadData{
					FileName:    "test6.png",
					ContentType: "image/png",
					Content:     bytes,
				},
			},
		},
	})
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx, getAttachments1, getAttachments2)
	Expect(err).IsNil()
	Expect(getAttachments1.Result).HasLen(1)
	Expect(getAttachments1.Result[0]).Equals("12345-test.png")
	Expect(getAttachments2.Result).HasLen(2)
	Expect(getAttachments2.Result[0]).Equals("67890-test2.png")
	Expect(getAttachments2.Result[1]).Equals("67890-test6.png")

	err = bus.Dispatch(jonSnowCtx, &cmd.SetAttachments{
		Post: newPost1.Result,
		Attachments: []*dto.ImageUpload{
			{
				BlobKey: "12345-test.png",
				Remove:  true,
			},
		},
	})
	Expect(err).IsNil()

	err = bus.Dispatch(jonSnowCtx, getAttachments1)
	Expect(err).IsNil()
	Expect(getAttachments1.Result).HasLen(0)
}

func TestToggleReaction_Add(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	newComment := &cmd.AddNewComment{Post: newPost.Result, Content: "This is my comment"}
	err = bus.Dispatch(jonSnowCtx, newComment)
	Expect(err).IsNil()

	// Now add a reaction
	reaction := &cmd.ToggleCommentReaction{Comment: newComment.Result, Emoji: "👍", User: jonSnow}
	err = bus.Dispatch(jonSnowCtx, reaction)
	Expect(err).IsNil()
	Expect(reaction.Result).IsTrue()

	// Get the comment, and check that the reaction was added
	commentByID := &query.GetCommentsByPost{Post: &entity.Post{ID: newPost.Result.ID}}
	err = bus.Dispatch(jonSnowCtx, commentByID)
	Expect(err).IsNil()

	Expect(commentByID.Result).IsNotNil()
	Expect(commentByID.Result[0].ReactionCounts).IsNotNil()
	Expect(len(commentByID.Result[0].ReactionCounts)).Equals(1)
	Expect(commentByID.Result[0].ReactionCounts[0].Emoji).Equals("👍")
	Expect(commentByID.Result[0].ReactionCounts[0].Count).Equals(1)
	Expect(commentByID.Result[0].ReactionCounts[0].IncludesMe).IsTrue()

	// Now remove the reaction
	reaction = &cmd.ToggleCommentReaction{Comment: newComment.Result, Emoji: "👍", User: jonSnow}
	err = bus.Dispatch(jonSnowCtx, reaction)
	Expect(err).IsNil()
	Expect(reaction.Result).IsFalse()

	// Get the comment, and check that the reaction was removed
	commentByID = &query.GetCommentsByPost{Post: &entity.Post{ID: newPost.Result.ID}}
	err = bus.Dispatch(jonSnowCtx, commentByID)
	Expect(err).IsNil()

	Expect(commentByID.Result).IsNotNil()
	Expect(commentByID.Result[0].ReactionCounts).IsNil()
}

func TestViewReactions_AnonymousUser(t *testing.T) {
	SetupDatabaseTest(t)
	defer TeardownDatabaseTest()

	newPost := &cmd.AddNewPost{Title: "My new post", Description: "with this description"}
	err := bus.Dispatch(jonSnowCtx, newPost)
	Expect(err).IsNil()

	newComment := &cmd.AddNewComment{Post: newPost.Result, Content: "This is my comment"}
	err = bus.Dispatch(jonSnowCtx, newComment)
	Expect(err).IsNil()

	// Now add a reaction
	reaction := &cmd.ToggleCommentReaction{Comment: newComment.Result, Emoji: "👍", User: jonSnow}
	err = bus.Dispatch(jonSnowCtx, reaction)
	Expect(err).IsNil()
	Expect(reaction.Result).IsTrue()

	// Get the comment as an anonymous user, and check that the reaction was added
	commentByID := &query.GetCommentsByPost{Post: &entity.Post{ID: newPost.Result.ID}}
	err = bus.Dispatch(demoTenantCtx, commentByID)
	Expect(err).IsNil()

	Expect(commentByID.Result).IsNotNil()
	Expect(commentByID.Result[0].ReactionCounts).IsNotNil()
	Expect(len(commentByID.Result[0].ReactionCounts)).Equals(1)
	Expect(commentByID.Result[0].ReactionCounts[0].Emoji).Equals("👍")
	Expect(commentByID.Result[0].ReactionCounts[0].Count).Equals(1)
	Expect(commentByID.Result[0].ReactionCounts[0].IncludesMe).IsFalse()
}
