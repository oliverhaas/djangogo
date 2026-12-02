package orm_test

import (
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// m2miReporter is tests/m2m_intermediary/models.py::Reporter.
type m2miReporter struct {
	ID        int64
	FirstName string `orm:"max_length=30"`
	LastName  string `orm:"max_length=30"`
}

// String returns the full name, as Django's Reporter.__str__.
func (r m2miReporter) String() string { return r.FirstName + " " + r.LastName }

// m2miArticle is tests/m2m_intermediary/models.py::Article.
type m2miArticle struct {
	ID       int64
	Headline string `orm:"max_length=100"`
	PubDate  orm.Date
}

// m2miWriter is tests/m2m_intermediary/models.py::Writer, the intermediary
// model between a reporter and an article.
type m2miWriter struct {
	ID       int64
	Reporter orm.FK[m2miReporter] `orm:"on_delete=cascade"`
	Article  orm.FK[m2miArticle]  `orm:"on_delete=cascade"`
	Position string               `orm:"max_length=100"`
}

// m2miModels returns the model list for the m2m_intermediary test app.
func m2miModels() []any {
	return []any{djangotest.App("m2m_intermediary", &m2miReporter{}, &m2miArticle{}, &m2miWriter{})}
}

// Go: the reporter of a writer loads with SelectRelated("reporter"), where
// Django's str() of w.reporter fetches it on access.
//
// Ported from Django: tests/m2m_intermediary/tests.py::M2MIntermediaryTests.test_intermediary
func TestIntermediary(t *testing.T) {
	djangotest.EachDB(t, m2miModels(), func(t *testing.T, db *orm.DB) {
		r1 := create(t, db, &m2miReporter{FirstName: "John", LastName: "Smith"})
		r2 := create(t, db, &m2miReporter{FirstName: "Jane", LastName: "Doe"})
		a := create(t, db, &m2miArticle{Headline: "This is a test", PubDate: orm.NewDate(2005, time.July, 27)})
		w1 := create(t, db, &m2miWriter{Reporter: fkOf(r1), Article: fkOf(a), Position: "Main writer"})
		w2 := create(t, db, &m2miWriter{Reporter: fkOf(r2), Article: fkOf(a), Position: "Contributor"})

		reporterAndPosition := func(w m2miWriter) [2]string {
			r, ok := w.Reporter.Object()
			if !ok {
				t.Fatalf("the reporter of writer %d is not loaded", w.ID)
			}
			return [2]string{r.String(), w.Position}
		}
		djangotest.AssertQuerySetEqual(t,
			orm.Related[m2miWriter](db, a, "m2miwriter_set").SelectRelated("reporter").OrderBy("-position"),
			[][2]string{{"John Smith", "Main writer"}, {"Jane Doe", "Contributor"}}, reporterAndPosition)
		djangotest.AssertEqual(t, w1.Reporter.PK(), r1.ID)
		djangotest.AssertEqual(t, w2.Reporter.PK(), r2.ID)
		djangotest.AssertEqual(t, w1.Article.PK(), a.ID)
		djangotest.AssertEqual(t, w2.Article.PK(), a.ID)

		djangotest.AssertQuerySetEqual(t,
			orm.Related[m2miWriter](db, r1, "m2miwriter_set").SelectRelated("reporter"),
			[][2]string{{"John Smith", "Main writer"}}, reporterAndPosition)
	})
}
