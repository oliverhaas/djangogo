package sessions

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/oliverhaas/djangogo/orm"
)

// BaseRecord holds the columns of a session row (Django's
// AbstractBaseSession). Embed it in a model struct of your own to keep
// sessions in a table with more columns, and pass the model to
// NewModelDBStore.
type BaseRecord struct {
	// SessionKey is the key the session cookie carries.
	SessionKey string `orm:"pk;max_length=40"`
	// SessionData holds the values of the session as a JSON object.
	SessionData string `orm:"type=text"`
	// ExpireDate is the time after which the session is no longer loaded.
	ExpireDate time.Time `orm:"index"`
}

// Meta makes BaseRecord an abstract base model.
func (BaseRecord) Meta() orm.Meta { return orm.Meta{Abstract: true} }

// base addresses the columns of r in the model that embeds it.
func (r *BaseRecord) base() *BaseRecord { return r }

// String returns the session key, as Django's Session.__str__ does.
func (r BaseRecord) String() string { return r.SessionKey }

// GetDecoded returns the values stored in the row (Django's get_decoded).
func (r BaseRecord) GetDecoded() (map[string]any, error) {
	data := make(map[string]any)
	if r.SessionData == "" {
		return data, nil
	}
	if err := json.Unmarshal([]byte(r.SessionData), &data); err != nil {
		return nil, err
	}
	return data, nil
}

// Record is one row of Django's django_session table (Django's Session
// model).
type Record struct {
	BaseRecord
}

// Meta gives the table Django's name.
func (Record) Meta() orm.Meta { return orm.Meta{Table: "django_session"} }

// App is the sessions app: install it to get the django_session table that
// DBStore needs.
type App struct{}

// Name returns the app label, "sessions".
func (App) Name() string { return "sessions" }

// Models returns the model of the app.
func (App) Models() []any { return []any{&Record{}} }

// DBStore keeps sessions in the django_session table (Django's db backend),
// or in the table of another session model (see NewModelDBStore). The cookie
// carries the session key only.
type DBStore struct {
	// db is the database that holds the table.
	db *orm.DB
	// rows reads and writes the rows of the session model.
	rows rowStore
}

// NewDBStore returns a DBStore on db. The Record model must be registered and
// migrated there.
func NewDBStore(db *orm.DB) *DBStore {
	return &DBStore{db: db, rows: modelRows[Record, *Record]{}}
}

// NewModelDBStore returns a DBStore on db that keeps sessions in rows of M,
// a model struct that embeds BaseRecord (Django's
// SessionStore.get_model_class). M must be registered and migrated on db.
// fill, when not nil, sets the other columns of a row from the values of the
// session before each save (Django's create_model_instance). It must not
// change data. With fill, the save of a stored session writes the whole row,
// as Django's save(force_update=True) does, so that the other columns follow
// the values:
//
//	type CustomSession struct {
//		sessions.BaseRecord
//		AccountID *int64 `orm:"null;index"`
//	}
//
//	store := sessions.NewModelDBStore[CustomSession](db, func(data map[string]any, row *CustomSession) {
//		row.AccountID = accountOf(data)
//	})
func NewModelDBStore[M any, P interface {
	*M
	base() *BaseRecord
}](db *orm.DB, fill func(data map[string]any, row *M)) *DBStore {
	return &DBStore{db: db, rows: modelRows[M, P]{fill: fill}}
}

// New returns an empty session. It gets its key at the first save.
func (s *DBStore) New() *Session {
	return &Session{data: make(map[string]any)}
}

// Encode saves sess and returns its key. A session without a row is inserted
// under a new key. A session that was loaded from a row updates that row; when
// the row is gone the result is ErrUpdate and nothing is saved. Rows of keys
// retired by CycleKey are deleted.
func (s *DBStore) Encode(ctx context.Context, sess *Session) (string, error) {
	if err := sess.load(); err != nil {
		return "", err
	}
	raw, err := json.Marshal(sess.data)
	if err != nil {
		return "", err
	}
	if err := s.dropStale(ctx, sess); err != nil {
		return "", err
	}
	expires := storedTime(sess.expiryDate(time.Now()))

	if sess.key != "" && sess.persisted {
		rec := BaseRecord{SessionKey: sess.key, SessionData: string(raw), ExpireDate: expires}
		updated, err := s.rows.update(ctx, s.db, rec, sess.data)
		if err != nil {
			return "", err
		}
		if !updated {
			return "", ErrUpdate
		}
		return sess.key, nil
	}

	if sess.key == "" {
		sess.key = newKey()
	}
	rec := BaseRecord{SessionKey: sess.key, SessionData: string(raw), ExpireDate: expires}
	if err := s.rows.create(ctx, s.db, rec, sess.data); err != nil {
		return "", err
	}
	sess.persisted = true
	return sess.key, nil
}

// Decode loads the session with the key cookieValue. An unknown or expired key
// yields an empty session without a key: a key chosen by the client is never
// taken over, which would allow session fixation.
func (s *DBStore) Decode(ctx context.Context, cookieValue string) (*Session, error) {
	rec, err := s.rows.get(ctx, s.db, cookieValue, storedTime(time.Now()))
	if errors.Is(err, orm.ErrDoesNotExist) {
		return s.New(), nil
	}
	if err != nil {
		return nil, err
	}
	data, err := rec.GetDecoded()
	if err != nil {
		// Corrupted data ends the session, as in Django.
		return s.New(), nil //nolint:nilerr
	}
	return &Session{key: rec.SessionKey, data: data, persisted: true}, nil
}

// Delete removes the row of sess and the rows of its retired keys. A later
// save of sess fails with ErrUpdate.
func (s *DBStore) Delete(ctx context.Context, sess *Session) error {
	if err := sess.load(); err != nil {
		return err
	}
	if err := s.dropStale(ctx, sess); err != nil {
		return err
	}
	return s.deleteKey(ctx, sess.key)
}

// Exists reports whether a row with the key is stored (Django's exists).
func (s *DBStore) Exists(ctx context.Context, key string) (bool, error) {
	if key == "" {
		return false, nil
	}
	return s.rows.exists(ctx, s.db, key)
}

// ClearExpired deletes the rows whose expiry date has passed (Django's
// clear_expired). Expired rows are never loaded, so this only frees space.
func (s *DBStore) ClearExpired(ctx context.Context) error {
	return s.rows.delete(ctx, s.db, "expire_date__lt", storedTime(time.Now()))
}

// dropStale deletes the rows of the keys sess had before CycleKey and Flush.
func (s *DBStore) dropStale(ctx context.Context, sess *Session) error {
	for _, key := range sess.stale {
		if err := s.deleteKey(ctx, key); err != nil {
			return err
		}
	}
	sess.stale = nil
	return nil
}

// deleteKey deletes the row with the key, if there is one.
func (s *DBStore) deleteKey(ctx context.Context, key string) error {
	if key == "" {
		return nil
	}
	return s.rows.delete(ctx, s.db, "session_key", key)
}

// rowStore reads and writes the rows of the session model of a DBStore. It
// keeps DBStore free of a type parameter, so that the store of Record and
// the stores of other session models share one type.
type rowStore interface {
	// create inserts the row with the columns of rec.
	create(ctx context.Context, db *orm.DB, rec BaseRecord, data map[string]any) error
	// update saves the columns of rec to the row with its key and reports
	// whether the row was there.
	update(ctx context.Context, db *orm.DB, rec BaseRecord, data map[string]any) (bool, error)
	// get returns the columns of the row with the key that expires after
	// now, or an error that wraps orm.ErrDoesNotExist.
	get(ctx context.Context, db *orm.DB, key string, now time.Time) (BaseRecord, error)
	// exists reports whether a row with the key is stored.
	exists(ctx context.Context, db *orm.DB, key string) (bool, error)
	// delete deletes the rows that match filter, as QuerySet.Filter takes it.
	delete(ctx context.Context, db *orm.DB, filter ...any) error
}

// modelRows is the rowStore of the session model M.
type modelRows[M any, P interface {
	*M
	base() *BaseRecord
}] struct {
	// fill sets the other columns of a row; see NewModelDBStore.
	fill func(data map[string]any, row *M)
}

// row returns a row of M with the columns of rec and the other columns
// filled from data.
func (r modelRows[M, P]) row(rec BaseRecord, data map[string]any) *M {
	row := new(M)
	*P(row).base() = rec
	if r.fill != nil {
		r.fill(data, row)
	}
	return row
}

func (r modelRows[M, P]) create(ctx context.Context, db *orm.DB, rec BaseRecord, data map[string]any) error {
	return orm.Query[M](db).Create(ctx, r.row(rec, data))
}

func (r modelRows[M, P]) update(ctx context.Context, db *orm.DB, rec BaseRecord, data map[string]any) (bool, error) {
	if r.fill == nil {
		// Only the data and the expiry date change.
		n, err := orm.Query[M](db).Filter("session_key", rec.SessionKey).
			Update(ctx, "session_data", rec.SessionData, "expire_date", rec.ExpireDate)
		return n > 0, err
	}
	row := r.row(rec, data)
	// The atomic block keeps a missing row from marking an enclosing
	// transaction for rollback, as in Django's save.
	err := db.Atomic(ctx, func(ctx context.Context) error {
		return orm.Query[M](db).Save(ctx, row, orm.ForceUpdate())
	})
	if errors.Is(err, orm.ErrNotUpdated) {
		return false, nil
	}
	return err == nil, err
}

func (r modelRows[M, P]) get(ctx context.Context, db *orm.DB, key string, now time.Time) (BaseRecord, error) {
	row, err := orm.Query[M](db).Filter("session_key", key, "expire_date__gt", now).Get(ctx)
	if err != nil {
		return BaseRecord{}, err
	}
	return *P(&row).base(), nil
}

func (r modelRows[M, P]) exists(ctx context.Context, db *orm.DB, key string) (bool, error) {
	return orm.Query[M](db).Filter("session_key", key).Exists(ctx)
}

func (r modelRows[M, P]) delete(ctx context.Context, db *orm.DB, filter ...any) error {
	_, err := orm.Query[M](db).Filter(filter...).Delete(ctx)
	return err
}

// storedTime returns t in the form expiry dates are stored and compared in:
// UTC, whole seconds. SQLite compares the text of a timestamp, which only
// orders correctly when every value has the same layout.
func storedTime(t time.Time) time.Time {
	return t.UTC().Truncate(time.Second)
}
