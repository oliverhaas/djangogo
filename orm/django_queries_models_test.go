package orm_test

import (
	"context"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/oliverhaas/djangogo/djangotest"
	"github.com/oliverhaas/djangogo/orm"
)

// The models of Django's tests/queries/models.py that the ported tests use.
// Each type is the Django model of the same name with a q prefix. A bool
// field with Django's default=True has no default here, because the default
// would replace an explicit false: the rows set it.

// qDumbCategory is Django's DumbCategory.
type qDumbCategory struct {
	ID int64
}

// qProxyCategory is Django's ProxyCategory.
type qProxyCategory struct{ qDumbCategory }

// Meta makes qProxyCategory a proxy model.
func (qProxyCategory) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// qNamedCategory is Django's NamedCategory, a multi-table child of
// DumbCategory.
type qNamedCategory struct {
	qDumbCategory
	Name string `orm:"max_length=10"`
}

// qTag is Django's Tag.
type qTag struct {
	ID       int64
	Name     string                 `orm:"max_length=10"`
	Parent   orm.FK[qTag]           `orm:"null;blank;on_delete=set_null;related_name=children"`
	Category orm.FK[qNamedCategory] `orm:"null;on_delete=set_null"`
}

// Meta orders the tags by name.
func (qTag) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// qNote is Django's Note.
type qNote struct {
	ID     int64
	Note   string       `orm:"max_length=100"`
	Misc   string       `orm:"max_length=25"`
	Tag    orm.FK[qTag] `orm:"null;blank;on_delete=set_null"`
	Negate bool
}

// Meta orders the notes by note.
func (qNote) Meta() orm.Meta { return orm.Meta{Ordering: []string{"note"}} }

// qAnnotation is Django's Annotation.
type qAnnotation struct {
	ID    int64
	Name  string `orm:"max_length=10"`
	Tag   orm.FK[qTag]
	Notes orm.M2M[qNote]
}

// qDateTimePK is Django's DateTimePK, keyed by a datetime.
type qDateTimePK struct {
	Date time.Time `orm:"pk"`
}

// Meta orders the rows by date and gives the key its default, the current
// time.
func (qDateTimePK) Meta() orm.Meta {
	return orm.Meta{
		Ordering:    []string{"date"},
		DefaultFunc: map[string]orm.ValueFunc{"date": func(context.Context) (any, error) { return time.Now(), nil }},
	}
}

// qExtraInfo is Django's ExtraInfo.
type qExtraInfo struct {
	ID         int64
	Info       string              `orm:"max_length=100"`
	Note       orm.FK[qNote]       `orm:"null"`
	Value      int64               `orm:"null"`
	Date       orm.FK[qDateTimePK] `orm:"null;on_delete=set_null"`
	Filterable bool
}

// Meta orders the rows by info.
func (qExtraInfo) Meta() orm.Meta { return orm.Meta{Ordering: []string{"info"}} }

// qAuthor is Django's Author.
type qAuthor struct {
	ID    int64
	Name  string `orm:"max_length=10"`
	Num   int64  `orm:"unique"`
	Extra orm.FK[qExtraInfo]
}

// Meta orders the authors by name.
func (qAuthor) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// qItem is Django's Item.
type qItem struct {
	ID       int64
	Name     string `orm:"max_length=10"`
	Created  time.Time
	Modified time.Time     `orm:"null;blank"`
	Tags     orm.M2M[qTag] `orm:"blank"`
	Creator  orm.FK[qAuthor]
	Note     orm.FK[qNote]
}

// Meta orders the items by descending note, then by name.
func (qItem) Meta() orm.Meta { return orm.Meta{Ordering: []string{"-note", "name"}} }

// qReport is Django's Report.
type qReport struct {
	ID      int64
	Name    string          `orm:"max_length=10"`
	Creator orm.FK[qAuthor] `orm:"null;on_delete=set_null;to_field=num"`
}

// qReportComment is Django's ReportComment.
type qReportComment struct {
	ID     int64
	Report orm.FK[qReport] `orm:"on_delete=cascade"`
}

// qRanking is Django's Ranking.
type qRanking struct {
	ID     int64
	Rank   int64
	Author orm.FK[qAuthor]
}

// Meta orders the rankings across two relations, as Django's complex
// ordering does.
func (qRanking) Meta() orm.Meta {
	return orm.Meta{Ordering: []string{"author__extra__note", "author__name", "rank"}}
}

// qCover is Django's Cover.
type qCover struct {
	ID    int64
	Title string `orm:"max_length=50"`
	Item  orm.FK[qItem]
}

// Meta orders the covers by item, which follows the ordering of Item.
func (qCover) Meta() orm.Meta { return orm.Meta{Ordering: []string{"item"}} }

// qNumber is Django's Number.
type qNumber struct {
	ID         int64
	Num        int64
	OtherNum   int64 `orm:"null"`
	AnotherNum int64 `orm:"null"`
}

// qNullableName is Django's NullableName.
type qNullableName struct {
	ID   int64
	Name string `orm:"max_length=20;null"`
}

// qArticle is Django's Article.
type qArticle struct {
	ID      int64
	Name    string `orm:"max_length=20"`
	Created time.Time
}

// qLeafA is Django's LeafA.
type qLeafA struct {
	ID   int64
	Data string `orm:"max_length=10"`
}

// qLeafB is Django's LeafB.
type qLeafB struct {
	ID   int64
	Data string `orm:"max_length=10"`
}

// qReservedName is Django's ReservedName.
type qReservedName struct {
	ID    int64
	Name  string `orm:"max_length=20"`
	Order int64
}

// qCelebrity is Django's Celebrity.
type qCelebrity struct {
	ID          int64
	Name        string       `orm:"max_length=20;verbose_name=Name"`
	GreatestFan orm.FK[qFan] `orm:"null;unique;on_delete=set_null"`
}

// qTvChef is Django's TvChef, a multi-table child of Celebrity.
type qTvChef struct {
	qCelebrity
}

// qFan is Django's Fan.
type qFan struct {
	ID    int64
	FanOf orm.FK[qCelebrity] `orm:"on_delete=cascade"`
}

// qJoin is Django's Join.
type qJoin struct {
	ID int64
	A  orm.FK[qLeafA]
	B  orm.FK[qLeafB]
}

// qModels returns the models of the queries app.
func qModels() []any {
	return []any{djangotest.App("queries",
		&qDumbCategory{}, &qProxyCategory{}, &qNamedCategory{}, &qTag{}, &qNote{}, &qAnnotation{}, &qDateTimePK{},
		&qExtraInfo{}, &qAuthor{}, &qItem{}, &qReport{}, &qReportComment{}, &qRanking{}, &qCover{}, &qNumber{},
		&qNullableName{}, &qArticle{}, &qLeafA{}, &qLeafB{}, &qJoin{},
		&qFK1{}, &qFK2{}, &qFK3{}, &qBaseA{}, &qModelA{}, &qModelB{}, &qModelC{}, &qModelD{},
		&qNode{}, &qObjectA{}, &qObjectB{}, &qObjectC{}, &qReservedName{}, &qCelebrity{}, &qTvChef{}, &qFan{},
		&qValid{}, &qX{}, &qY{}, &qManagedModel{}, &qDetail{}, &qMember{}, &qChild{}, &qSharedConnection{},
		&qPointerA{}, &qPointerB{}, &qSimpleCategory{}, &qSpecialCategory{}, &qCategoryItem{}, &qBaseUser{}, &qStaff{},
		&qStaffUser{}, &qPerson{}, &qCompany{}, &qEmployment{},
		&qLoopX{}, &qLoopY{}, &qLoopZ{}, &qCustomPk{}, &qRelated{}, &qCustomPkTag{}, &qSingleObject{},
		&qRelatedObject{}, &qPlaything{}, &qFood{}, &qEaten{}, &qProxyObjectA{}, &qChildObjectA{}, &qProxyObjectB{},
		&qJob{}, &qJobResponsibilities{}, &qResponsibility{}, &qIdentifier{}, &qProgram{}, &qChannel{},
		&qBook{}, &qChapter{}, &qParagraph{}, &qPage{}, &qMyObject{}, &qOrder{}, &qOrderItem{}, &qTask{},
		&qTicket21203Parent{}, &qTicket21203Child{}, &qSchool{}, &qStudent{}, &qClassroom{},
		&qTicket23605AParent{}, &qTicket23605A{}, &qTicket23605B{}, &qTicket23605C{},
		&qIndividual{}, &qRelatedIndividual{},
	)}
}

// qFixture holds the rows of Queries1Tests.setUpTestData.
type qFixture struct {
	nc1                *qNamedCategory
	t1, t2, t3, t4, t5 *qTag
	n1, n2, n3         *qNote
	ann1               *qAnnotation
	e1, e2             *qExtraInfo
	a1, a2, a3, a4     *qAuthor
	i1, i2, i3, i4     *qItem
	r1, r2, r3         *qReport
	rank1              *qRanking
	c1, c2             *qCover
	time1, time2       time.Time
}

// qAdd links owner to targets through its many-to-many field name.
func qAdd[T, O any](t *testing.T, db *orm.DB, owner *O, name string, targets ...*T) {
	t.Helper()
	if err := orm.Many[T](db, owner, name).Add(context.Background(), targets...); err != nil {
		t.Fatalf("%s.Add: %v", name, err)
	}
}

// qSetUp creates the rows of Queries1Tests.setUpTestData.
func qSetUp(t *testing.T, db *orm.DB) *qFixture {
	t.Helper()
	f := &qFixture{}
	f.nc1 = create(t, db, &qNamedCategory{Name: "Generic"})
	generic := fkTo[qNamedCategory](f.nc1.ID)
	f.t1 = create(t, db, &qTag{Name: "t1", Category: generic})
	f.t2 = create(t, db, &qTag{Name: "t2", Parent: fkTo[qTag](f.t1.ID), Category: generic})
	f.t3 = create(t, db, &qTag{Name: "t3", Parent: fkTo[qTag](f.t1.ID)})
	f.t4 = create(t, db, &qTag{Name: "t4", Parent: fkTo[qTag](f.t3.ID)})
	f.t5 = create(t, db, &qTag{Name: "t5", Parent: fkTo[qTag](f.t3.ID)})

	f.n1 = create(t, db, &qNote{Note: "n1", Misc: "foo", Negate: true})
	f.n2 = create(t, db, &qNote{Note: "n2", Misc: "bar", Negate: true})
	f.n3 = create(t, db, &qNote{Note: "n3", Misc: "foo", Negate: false})

	f.ann1 = create(t, db, &qAnnotation{Name: "a1", Tag: fkTo[qTag](f.t1.ID)})
	qAdd(t, db, f.ann1, "notes", f.n1)
	ann2 := create(t, db, &qAnnotation{Name: "a2", Tag: fkTo[qTag](f.t4.ID)})
	qAdd(t, db, ann2, "notes", f.n2, f.n3)

	// Django creates these out of order so that sorting by id differs from
	// sorting by info.
	f.e2 = create(t, db, &qExtraInfo{Info: "e2", Note: fkTo[qNote](f.n2.ID), Value: 41, Filterable: false})
	f.e1 = create(t, db, &qExtraInfo{Info: "e1", Note: fkTo[qNote](f.n1.ID), Value: 42, Filterable: true})

	f.a1 = create(t, db, &qAuthor{Name: "a1", Num: 1001, Extra: fkTo[qExtraInfo](f.e1.ID)})
	f.a2 = create(t, db, &qAuthor{Name: "a2", Num: 2002, Extra: fkTo[qExtraInfo](f.e1.ID)})
	f.a3 = create(t, db, &qAuthor{Name: "a3", Num: 3003, Extra: fkTo[qExtraInfo](f.e2.ID)})
	f.a4 = create(t, db, &qAuthor{Name: "a4", Num: 4004, Extra: fkTo[qExtraInfo](f.e2.ID)})

	f.time1 = time.Date(2007, 12, 19, 22, 25, 0, 0, time.UTC)
	f.time2 = time.Date(2007, 12, 19, 21, 0, 0, 0, time.UTC)
	time3 := time.Date(2007, 12, 20, 22, 25, 0, 0, time.UTC)
	time4 := time.Date(2007, 12, 20, 21, 0, 0, 0, time.UTC)
	item := func(name string, created time.Time, creator *qAuthor, note *qNote) *qItem {
		return create(t, db, &qItem{
			Name: name, Created: created, Creator: fkTo[qAuthor](creator.ID), Note: fkTo[qNote](note.ID),
		})
	}
	f.i1 = create(t, db, &qItem{
		Name: "one", Created: f.time1, Modified: f.time1,
		Creator: fkTo[qAuthor](f.a1.ID), Note: fkTo[qNote](f.n3.ID),
	})
	qAdd(t, db, f.i1, "tags", f.t1, f.t2)
	f.i2 = item("two", f.time2, f.a2, f.n2)
	qAdd(t, db, f.i2, "tags", f.t1, f.t3)
	f.i3 = item("three", time3, f.a2, f.n3)
	f.i4 = item("four", time4, f.a4, f.n3)
	qAdd(t, db, f.i4, "tags", f.t4)
	for _, it := range []*qItem{f.i2, f.i3, f.i4} {
		lkSetNull[qItem](t, db, it.ID, "modified")
	}

	f.r1 = create(t, db, &qReport{Name: "r1", Creator: fkOf(f.a1)})
	f.r2 = create(t, db, &qReport{Name: "r2", Creator: fkOf(f.a3)})
	f.r3 = create(t, db, &qReport{Name: "r3"})

	// Ordering by rank gives rank2, rank1, rank3; Meta.ordering gives
	// rank3, rank2, rank1.
	f.rank1 = create(t, db, &qRanking{Rank: 2, Author: fkTo[qAuthor](f.a2.ID)})

	f.c1 = create(t, db, &qCover{Title: "first", Item: fkTo[qItem](f.i4.ID)})
	f.c2 = create(t, db, &qCover{Title: "second", Item: fkTo[qItem](f.i2.ID)})
	return f
}

// The transforms of the ports: each maps a row to the name the Django test
// would show in a failure.

func qTagName(x qTag) string                   { return x.Name }
func qNoteName(x qNote) string                 { return x.Note }
func qAuthorName(x qAuthor) string             { return x.Name }
func qItemName(x qItem) string                 { return x.Name }
func qReportName(x qReport) string             { return x.Name }
func qNumberNum(x qNumber) int64               { return x.Num }
func qNullableNameName(x qNullableName) string { return x.Name }

// qAssertJoins checks the number of INNER and LEFT OUTER joins in the SELECT
// of qs, the counterpart of counting them in Django's str(qs.query).
func qAssertJoins[T any](t *testing.T, qs *orm.QuerySet[T], inner, outer int) {
	t.Helper()
	sql, _, err := orm.CompileSelectForTest(qs)
	if err != nil {
		t.Errorf("compile: %v", err)
		return
	}
	gotInner, gotOuter := strings.Count(sql, "INNER JOIN"), strings.Count(sql, "LEFT OUTER JOIN")
	if gotInner != inner || gotOuter != outer {
		t.Errorf("joins: %d INNER and %d LEFT OUTER, want %d and %d\n%s", gotInner, gotOuter, inner, outer, sql)
	}
}

// String returns the name, as Django's NamedCategory.__str__ does.
func (c qNamedCategory) String() string { return c.Name }

// qValid is Django's Valid.
type qValid struct {
	ID     int64
	Valid  string          `orm:"max_length=10"`
	Parent orm.M2M[qValid] `orm:"blank"`
}

// Meta orders the rows by valid.
func (qValid) Meta() orm.Meta { return orm.Meta{Ordering: []string{"valid"}} }

// qX is Django's X, which links to Y as Y links back to X.
type qX struct {
	ID int64
	Y  orm.FK[qY] `orm:"on_delete=cascade"`
}

// qY is Django's Y.
type qY struct {
	ID int64
	X1 orm.FK[qX] `orm:"on_delete=cascade;related_name=y1"`
}

// qManagedObjects is Django's CustomManager, the objects manager of
// ManagedModel.
var qManagedObjects = orm.NewManager("objects", func(qs *orm.QuerySet[qManagedModel]) *orm.QuerySet[qManagedModel] {
	return qs.Filter("public", true, "tag__name", "t1")
})

// qManagedModel is Django's ManagedModel.
type qManagedModel struct {
	ID     int64
	Data   string       `orm:"max_length=10"`
	Tag    orm.FK[qTag] `orm:"on_delete=cascade"`
	Public bool
}

// Meta declares the managers of the model: objects, which filters the
// rows, and normal_manager, a plain one.
func (qManagedModel) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{qManagedObjects, orm.NewManager[qManagedModel]("normal_manager", nil)}}
}

// qDetail is Django's Detail.
type qDetail struct {
	ID   int64
	Data string `orm:"max_length=10"`
}

// qMember is Django's Member, keyed by its detail.
type qMember struct {
	Name    string           `orm:"max_length=10"`
	Details orm.O2O[qDetail] `orm:"pk;on_delete=cascade"`
}

// Meta gives the model the manager of Django's MemberManager, which
// selects the detail.
func (qMember) Meta() orm.Meta {
	return orm.Meta{Managers: []orm.AnyManager{orm.NewManager("objects", func(qs *orm.QuerySet[qMember]) *orm.QuerySet[qMember] {
		return qs.SelectRelated("details")
	})}}
}

// qChild is Django's Child, keyed by its person.
type qChild struct {
	Person orm.O2O[qMember] `orm:"pk;on_delete=cascade"`
	Parent orm.FK[qMember]  `orm:"on_delete=cascade;related_name=children"`
}

// qSharedConnection is Django's SharedConnection.
type qSharedConnection struct {
	ID   int64
	Data string `orm:"max_length=10"`
}

// qPointerA is Django's PointerA.
type qPointerA struct {
	ID         int64
	Connection orm.FK[qSharedConnection] `orm:"on_delete=cascade"`
}

// qPointerB is Django's PointerB.
type qPointerB struct {
	ID         int64
	Connection orm.FK[qSharedConnection] `orm:"on_delete=cascade"`
}

// qSimpleCategory is Django's SimpleCategory.
type qSimpleCategory struct {
	ID   int64
	Name string `orm:"max_length=25"`
}

// qSpecialCategory is Django's SpecialCategory, a multi-table child of
// SimpleCategory.
type qSpecialCategory struct {
	qSimpleCategory
	SpecialName string `orm:"max_length=35"`
}

// qCategoryItem is Django's CategoryItem.
type qCategoryItem struct {
	ID       int64
	Category orm.FK[qSimpleCategory] `orm:"on_delete=cascade"`
}

// qBaseUser is Django's BaseUser. It embeds orm.RelCache, which holds the
// StaffUser that SelectRelated loads across the reverse parent link.
type qBaseUser struct {
	orm.RelCache
	ID         int64
	Annotation orm.FK[qAnnotation] `orm:"null;blank;on_delete=cascade"`
}

// qStaff is Django's Staff.
type qStaff struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// qStaffUser is Django's StaffUser, a multi-table child of BaseUser.
type qStaffUser struct {
	qBaseUser
	Staff orm.O2O[qStaff] `orm:"on_delete=cascade;related_name=user"`
}

// qPerson is Django's Person.
type qPerson struct {
	ID   int64
	Name string `orm:"max_length=128"`
}

// qCompany is Django's Company.
type qCompany struct {
	ID        int64
	Name      string           `orm:"max_length=128"`
	Employees orm.M2M[qPerson] `orm:"through=qEmployment;related_name=employers"`
}

// qEmployment is Django's Employment, the through model of
// Company.employees.
type qEmployment struct {
	ID       int64
	Employer orm.FK[qCompany] `orm:"on_delete=cascade"`
	Employee orm.FK[qPerson]  `orm:"on_delete=cascade"`
	Title    string           `orm:"max_length=128"`
}

// qLoopX is Django's LoopX, whose default ordering loops through LoopY.
type qLoopX struct {
	ID int64
	Y  orm.FK[qLoopY] `orm:"on_delete=cascade"`
}

// Meta orders the rows by y, which LoopY orders by x.
func (qLoopX) Meta() orm.Meta { return orm.Meta{Ordering: []string{"y"}} }

// qLoopY is Django's LoopY.
type qLoopY struct {
	ID int64
	X  orm.FK[qLoopX] `orm:"on_delete=cascade"`
}

// Meta orders the rows by x.
func (qLoopY) Meta() orm.Meta { return orm.Meta{Ordering: []string{"x"}} }

// qLoopZ is Django's LoopZ, ordered by a link to itself.
type qLoopZ struct {
	ID int64
	Z  orm.FK[qLoopZ] `orm:"on_delete=cascade"`
}

// Meta orders the rows by z.
func (qLoopZ) Meta() orm.Meta { return orm.Meta{Ordering: []string{"z"}} }

// qCustomPk is Django's CustomPk, keyed by its name.
type qCustomPk struct {
	Name  string `orm:"pk;max_length=10"`
	Extra string `orm:"max_length=10"`
}

// Meta orders the rows by name and extra.
func (qCustomPk) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name", "extra"}} }

// qRelated is Django's Related.
type qRelated struct {
	ID     int64
	Custom orm.FK[qCustomPk] `orm:"null;on_delete=cascade"`
}

// qCustomPkTag is Django's CustomPkTag.
type qCustomPkTag struct {
	ID       string `orm:"pk;max_length=20"`
	CustomPk orm.M2M[qCustomPk]
	Tag      string `orm:"max_length=20"`
}

// qSingleObject is Django's SingleObject.
type qSingleObject struct {
	ID   int64
	Name string `orm:"max_length=10"`
}

// Meta orders the rows by name.
func (qSingleObject) Meta() orm.Meta { return orm.Meta{Ordering: []string{"name"}} }

// String returns the name, as Django's SingleObject.__str__ does.
func (o qSingleObject) String() string { return o.Name }

// qRelatedObject is Django's RelatedObject.
type qRelatedObject struct {
	ID     int64
	Single orm.FK[qSingleObject] `orm:"null;on_delete=set_null"`
	F      *int64                `orm:"null"`
}

// Meta orders the rows by single, which SingleObject orders by name.
func (qRelatedObject) Meta() orm.Meta { return orm.Meta{Ordering: []string{"single"}} }

// qPlaything is Django's Plaything.
type qPlaything struct {
	ID     int64
	Name   string                 `orm:"max_length=10"`
	Others orm.FK[qRelatedObject] `orm:"null;on_delete=set_null"`
}

// Meta orders the rows by others, which RelatedObject orders by single.
func (qPlaything) Meta() orm.Meta { return orm.Meta{Ordering: []string{"others"}} }

// String returns the name, as Django's Plaything.__str__ does.
func (p qPlaything) String() string { return p.Name }

// qFood is Django's Food.
type qFood struct {
	ID   int64
	Name string `orm:"max_length=20;unique"`
}

// qEaten is Django's Eaten, which links to Food by its name. It embeds
// orm.RelCache, which records the deferred fields of Defer and Only.
type qEaten struct {
	orm.RelCache
	ID   int64
	Food orm.FK[qFood] `orm:"null;on_delete=set_null;to_field=name"`
	Meal string        `orm:"max_length=20"`
}

// qProxyObjectA is Django's ProxyObjectA.
type qProxyObjectA struct{ qObjectA }

// Meta makes qProxyObjectA a proxy model.
func (qProxyObjectA) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// qChildObjectA is Django's ChildObjectA, a multi-table child of ObjectA.
type qChildObjectA struct{ qObjectA }

// qProxyObjectB is Django's ProxyObjectB.
type qProxyObjectB struct{ qObjectB }

// Meta makes qProxyObjectB a proxy model.
func (qProxyObjectB) Meta() orm.Meta { return orm.Meta{Proxy: true} }

// qJob is Django's Job.
type qJob struct {
	ID   int64
	Name string `orm:"max_length=20;unique"`
}

// qJobResponsibilities is Django's JobResponsibilities, the through model
// of Responsibility.jobs, which links by name and description.
type qJobResponsibilities struct {
	ID             int64
	Job            orm.FK[qJob]            `orm:"on_delete=cascade;to_field=name"`
	Responsibility orm.FK[qResponsibility] `orm:"on_delete=cascade;to_field=description"`
}

// qResponsibility is Django's Responsibility.
type qResponsibility struct {
	ID          int64
	Description string        `orm:"max_length=20;unique"`
	Jobs        orm.M2M[qJob] `orm:"through=qJobResponsibilities;related_name=responsibilities"`
}

// qIdentifier is Django's Identifier.
type qIdentifier struct {
	ID   int64
	Name string `orm:"max_length=100"`
}

// qProgram is Django's Program.
type qProgram struct {
	ID         int64
	Identifier orm.O2O[qIdentifier] `orm:"on_delete=cascade"`
}

// qChannel is Django's Channel.
type qChannel struct {
	ID         int64
	Programs   orm.M2M[qProgram]
	Identifier orm.O2O[qIdentifier] `orm:"on_delete=cascade"`
}

// qBook is Django's Book.
type qBook struct {
	ID      int64
	Title   string           `orm:"type=text"`
	Chapter orm.FK[qChapter] `orm:"on_delete=cascade"`
}

// qChapter is Django's Chapter.
type qChapter struct {
	ID        int64
	Title     string             `orm:"type=text"`
	Paragraph orm.FK[qParagraph] `orm:"on_delete=cascade"`
}

// qParagraph is Django's Paragraph.
type qParagraph struct {
	ID   int64
	Text string `orm:"type=text"`
	Page orm.M2M[qPage]
}

// qPage is Django's Page.
type qPage struct {
	ID   int64
	Text string `orm:"type=text"`
}

// qMyObject is Django's MyObject.
type qMyObject struct {
	ID        int64
	Parent    orm.FK[qMyObject] `orm:"null;blank;on_delete=set_null;related_name=children"`
	Data      string            `orm:"max_length=100"`
	CreatedAt time.Time         `orm:"auto_now_add"`
}

// qOrder is Django's Order, keyed by an integer it sets itself.
type qOrder struct {
	ID   int64   `orm:"pk;type=int"`
	Name *string `orm:"max_length=12;null;default="`
}

// Meta orders the rows by pk.
func (qOrder) Meta() orm.Meta { return orm.Meta{Ordering: []string{"pk"}} }

// qOrderItem is Django's OrderItem.
type qOrderItem struct {
	ID     int64
	Order  orm.FK[qOrder] `orm:"on_delete=cascade;related_name=items"`
	Status int64          `orm:"type=int"`
}

// Meta orders the rows by pk.
func (qOrderItem) Meta() orm.Meta { return orm.Meta{Ordering: []string{"pk"}} }

// qTask is Django's Task.
type qTask struct {
	ID      int64
	Title   string            `orm:"max_length=10"`
	Owner   orm.FK[qBaseUser] `orm:"on_delete=cascade;related_name=owner"`
	Creator orm.FK[qBaseUser] `orm:"on_delete=cascade;related_name=creator"`
	Note    orm.FK[qNote]     `orm:"null;blank;on_delete=cascade"`
}

// qTicket21203Parent is Django's Ticket21203Parent. It embeds orm.RelCache,
// where an instance records the fields that Defer leaves out.
type qTicket21203Parent struct {
	orm.RelCache
	Parentid   int64 `orm:"pk"`
	ParentBool bool
	Created    time.Time `orm:"auto_now"`
}

// qTicket21203Child is Django's Ticket21203Child.
type qTicket21203Child struct {
	Childid int64                      `orm:"pk"`
	Parent  orm.FK[qTicket21203Parent] `orm:"on_delete=cascade"`
}

// qSchool is Django's School.
type qSchool struct {
	ID int64
}

// qStudent is Django's Student.
type qStudent struct {
	ID     int64
	School orm.FK[qSchool] `orm:"on_delete=cascade"`
}

// qClassroom is Django's Classroom.
type qClassroom struct {
	ID            int64
	Name          string            `orm:"max_length=20"`
	HasBlackboard *bool             `orm:"null"`
	School        orm.FK[qSchool]   `orm:"on_delete=cascade"`
	Students      orm.M2M[qStudent] `orm:"related_name=classroom"`
}

// qTicket23605AParent is Django's Ticket23605AParent.
type qTicket23605AParent struct {
	ID int64
}

// qTicket23605A is Django's Ticket23605A, a multi-table child of
// Ticket23605AParent.
type qTicket23605A struct{ qTicket23605AParent }

// qTicket23605B is Django's Ticket23605B.
type qTicket23605B struct {
	ID       int64
	ModelaFk orm.FK[qTicket23605A] `orm:"on_delete=cascade"`
	ModelcFk orm.FK[qTicket23605C] `orm:"on_delete=cascade"`
	FieldB0  *int64                `orm:"type=int;null"`
	FieldB1  bool                  `orm:"default=false"`
}

// qTicket23605C is Django's Ticket23605C.
type qTicket23605C struct {
	ID      int64
	FieldC0 float64
}

// qIndividual is Django's Individual, whose table name has capitals.
type qIndividual struct {
	ID    int64
	Alive bool
}

// Meta names the table with capitals, so every query quotes it.
func (qIndividual) Meta() orm.Meta { return orm.Meta{Table: "Individual"} }

// qRelatedIndividual is Django's RelatedIndividual.
type qRelatedIndividual struct {
	ID      int64
	Related orm.FK[qIndividual] `orm:"on_delete=cascade;related_name=related_individual"`
}

// Meta names the table with capitals, so every query quotes it.
func (qRelatedIndividual) Meta() orm.Meta { return orm.Meta{Table: "RelatedIndividual"} }

// String returns the name, as Django's ObjectA.__str__ does.
func (o qObjectA) String() string { return o.Name }

// String returns the name, as Django's ObjectB.__str__ does.
func (o qObjectB) String() string { return o.Name }

// String returns the primary key, as Django's Order.__str__ does.
func (o qOrder) String() string { return strconv.FormatInt(o.ID, 10) }
