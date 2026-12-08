package auth

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"reflect"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"github.com/oliverhaas/djangogo/files"
	"github.com/oliverhaas/djangogo/forms"
	"github.com/oliverhaas/djangogo/orm"
)

// Messages and help texts of the user forms, in Django's wording.
const (
	msgNoPasswordSet     = "No password set."
	msgInvalidPassword   = "Invalid password format or unknown hashing algorithm."
	helpPasswordConfirm  = "Enter the same password as before, for verification."
	helpPasswordReadOnly = "Raw passwords are not stored, so there is no way to see the user’s password."
	helpPasswordUnusable = "Enable password-based authentication for this user by setting a password."
	helpUsablePassword   = "Whether the user will be able to authenticate using a password or not. " +
		"If disabled, they may still be able to authenticate using other backends, " +
		"such as Single Sign-On or LDAP."
	// helpUsablePasswordWarning is the help text of the usable_password field
	// of AdminPasswordChangeForm.
	helpUsablePasswordWarning = helpUsablePassword +
		`<ul id="id_unusable_warning" class="messagelist"><li class="warning">` +
		"If disabled, the current password for this user will be lost.</li></ul>"
)

// RenderPasswordAsHash returns the HTML summary of an encoded password that
// the user admin shows instead of the hash, Django's render_password_as_hash
// template tag: the parts of Hasher.SafeSummary with the salt and the hash
// masked. An empty or unusable password renders "No password set.", a value
// that no configured hasher reads a notice of the invalid format.
func RenderPasswordAsHash(encoded string) string {
	if encoded == "" || !IsPasswordUsable(encoded) {
		return "<p><strong>" + msgNoPasswordSet + "</strong></p>"
	}
	invalid := "<p><strong>" + msgInvalidPassword + "</strong></p>"
	hasher, err := IdentifyHasher(encoded)
	if err != nil {
		return invalid
	}
	items, ok := hasher.SafeSummary(encoded)
	if !ok {
		return invalid
	}
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = "<strong>" + forms.Escape(item.Key) + "</strong>: <bdi>" + forms.Escape(item.Value) + "</bdi>"
	}
	return "<p>" + strings.Join(parts, " ") + "</p>"
}

// ReadOnlyPasswordHashWidget shows the summary of an encoded password with a
// link to the page that sets a new one, Django's ReadOnlyPasswordHashWidget.
// It renders no input. The embedded TextInput supplies the attributes and the
// handling of submitted data.
type ReadOnlyPasswordHashWidget struct {
	forms.TextInput
}

// Render returns a <div> with the summary of RenderPasswordAsHash and a link
// to "../password/": "Reset password" for a usable password, "Set password"
// otherwise.
func (w ReadOnlyPasswordHashWidget) Render(_ string, value any, attrs forms.Attrs) string {
	encoded := ""
	if value != nil {
		encoded = fmt.Sprint(value)
	}
	label := "Set password"
	if encoded != "" && IsPasswordUsable(encoded) {
		label = "Reset password"
	}
	merged := forms.Attrs{}
	for k, v := range w.Attrs {
		merged[k] = v
	}
	for k, v := range attrs {
		merged[k] = v
	}
	return "<div" + forms.RenderAttrs(merged) + ">\n  " + RenderPasswordAsHash(encoded) +
		"\n  <p><a role=\"button\" class=\"button\" href=\"../password/\">" + label + "</a></p>\n</div>"
}

// IDForLabel returns "": the widget has no element a <label> can point at.
func (ReadOnlyPasswordHashWidget) IDForLabel(string) string { return "" }

// ReadOnlyPasswordHashField shows the encoded password of a user without a
// way to change it, Django's ReadOnlyPasswordHashField. It is disabled, so a
// bound form keeps the initial value.
type ReadOnlyPasswordHashField struct {
	forms.BaseField
}

// NewReadOnlyPasswordHashField returns a ReadOnlyPasswordHashField with a
// ReadOnlyPasswordHashWidget. It is optional and disabled; opts apply after
// these defaults.
func NewReadOnlyPasswordHashField(opts ...forms.FieldOption) *ReadOnlyPasswordHashField {
	f := &ReadOnlyPasswordHashField{}
	defaults := []forms.FieldOption{forms.Required(false), forms.Disabled()}
	f.Init(f, ReadOnlyPasswordHashWidget{}, nil, slices.Concat(defaults, opts)...)
	return f
}

// UsernameField is the CharField of a username, Django's UsernameField: it
// normalizes the value to Unicode NFKC and asks browsers not to capitalize
// or complete it as anything but a username.
type UsernameField struct {
	*forms.CharField

	// autofocus adds the autofocus attribute, as the user creation forms do.
	autofocus bool
}

// NewUsernameField returns a UsernameField. It reads the options of
// forms.NewCharField.
func NewUsernameField(opts ...forms.FieldOption) *UsernameField {
	return &UsernameField{CharField: forms.NewCharField(opts...)}
}

// newAutofocusUsernameField returns a UsernameField with the autofocus
// attribute, the username field of Django's BaseUserCreationForm.
func newAutofocusUsernameField(opts ...forms.FieldOption) *UsernameField {
	f := NewUsernameField(opts...)
	f.autofocus = true
	return f
}

// ToGo returns the value of the CharField in Unicode NFKC. A value longer
// than MaxLength stays as it is: normalization cannot make it shorter, and
// the maximum length rejects it anyway.
func (f *UsernameField) ToGo(value any) (any, error) {
	v, err := f.CharField.ToGo(value)
	if err != nil {
		return v, err
	}
	s, ok := v.(string)
	if !ok || (f.MaxLength > 0 && utf8.RuneCountInString(s) > f.MaxLength) {
		return v, nil
	}
	return norm.NFKC.String(s), nil
}

// Clean converts the value with ToGo and validates it.
func (f *UsernameField) Clean(value any) (any, error) {
	v, err := f.ToGo(value)
	if err != nil {
		return nil, err
	}
	if err := f.Validate(v); err != nil {
		return nil, err
	}
	if err := f.RunValidators(v); err != nil {
		return nil, err
	}
	return v, nil
}

// HasChanged compares the initial value with the data after ToGo.
func (f *UsernameField) HasChanged(initial, data any) bool {
	v, err := f.ToGo(data)
	if err != nil {
		return true
	}
	return f.CharField.HasChanged(initial, v)
}

// WidgetAttrs adds autocapitalize="none" and autocomplete="username" to the
// attributes of the CharField.
func (f *UsernameField) WidgetAttrs(w forms.Widget) forms.Attrs {
	attrs := f.CharField.WidgetAttrs(w)
	attrs["autocapitalize"] = "none"
	attrs["autocomplete"] = "username"
	if f.autofocus {
		attrs["autofocus"] = true
	}
	return attrs
}

// newPasswordFields returns the new password and its confirmation with the
// given labels, Django's SetPasswordMixin.create_password_fields. The help
// text of the first lists the rules of the configured password validators.
func newPasswordFields(label1, label2 string) (password1, password2 *forms.CharField) {
	field := func(label, help string) *forms.CharField {
		return forms.NewCharField(
			forms.Label(label),
			forms.Strip(false),
			forms.UseWidget(forms.PasswordInput{Attrs: forms.Attrs{"autocomplete": "new-password"}}),
			forms.HelpText(help),
		)
	}
	return field(label1, PasswordValidatorsHelpTextHTML(nil)),
		field(label2, helpPasswordConfirm)
}

// newUsablePasswordField returns the choice between a password and no
// password, Django's SetUnusablePasswordMixin.create_usable_password_field.
func newUsablePasswordField(help string) *forms.ChoiceField {
	return forms.NewChoiceField(
		forms.Label("Password-based authentication"),
		forms.Required(false),
		forms.Initial("true"),
		forms.Choices("true", "Enabled", "false", "Disabled"),
		forms.UseWidget(forms.RadioSelect{Attrs: forms.Attrs{"class": "radiolist"}}),
		forms.HelpText(help),
	)
}

// cleanPasswords reports a password2 that differs from password1, Django's
// SetPasswordMixin.validate_passwords.
func cleanPasswords(form *forms.Form) {
	cleanPasswordPair(form, "password1", "password2")
}

// cleanPasswordPair reports a field2 that differs from field1, Django's
// SetPasswordMixin.validate_passwords with the names of the fields.
func cleanPasswordPair(form *forms.Form, field1, field2 string) {
	cleaned := form.CleanedData()
	password1, _ := cleaned[field1].(string)
	password2, _ := cleaned[field2].(string)
	if password1 != "" && password2 != "" && password1 != password2 {
		form.AddError(field2, forms.NewValidationError(msgPasswordMismatch, "password_mismatch"))
	}
}

// cleanOptionalPasswords is cleanPasswords for a form that can leave the user
// without a password, Django's SetUnusablePasswordMixin.validate_passwords.
// It replaces usable_password in the cleaned data with the bool
// set_usable_password. Without a usable password the password fields are
// not checked; with one they are required.
func cleanOptionalPasswords(form *forms.Form) {
	cleaned := form.CleanedData()
	usable := cleaned["usable_password"] != "false"
	delete(cleaned, "usable_password")
	cleaned["set_usable_password"] = usable
	if !usable {
		return
	}
	for _, name := range []string{"password1", "password2"} {
		if password, _ := cleaned[name].(string); password != "" || form.HasError(name) {
			continue
		}
		field, ok := form.FieldDef(name)
		if !ok {
			continue
		}
		form.AddError(name, forms.NewValidationError(field.Base().ErrorMessages["required"], "required"))
	}
	cleanPasswords(form)
}

// validatePasswordForUser runs the password validators over password2 for
// user and reports their complaints on password2, Django's
// validate_password_for_user. A form that sets no usable password skips it.
func validatePasswordForUser(form *forms.Form, user BaseUser) {
	if usable, ok := form.CleanedData()["set_usable_password"].(bool); ok && !usable {
		return
	}
	validatePasswordField(form, user, "password2")
}

// validatePasswordField runs the password validators over the value of field
// for user and reports their complaints on field, Django's
// validate_password_for_user with the name of the field.
func validatePasswordField(form *forms.Form, user BaseUser, field string) {
	password, _ := form.CleanedData()[field].(string)
	if password == "" {
		return
	}
	var refused PasswordErrors
	if err := ValidatePassword(password, user, nil); !errors.As(err, &refused) {
		return
	}
	errs := make([]any, len(refused))
	for i, pe := range refused {
		errs[i] = forms.NewValidationError(pe.Message, pe.Code)
	}
	form.AddError(field, forms.ValidationErrors(errs...))
}

// SetPasswordFromForm sets the password of user from the cleaned data of a
// valid user creation or admin password form, Django's set_password_and_save
// with commit=False: an unusable password when the form disabled
// password-based authentication, password1 otherwise. It does not save the
// user.
func SetPasswordFromForm(user BaseUser, form *forms.Form) error {
	cleaned := form.CleanedData()
	if usable, ok := cleaned["set_usable_password"].(bool); ok && !usable {
		return user.SetUnusablePassword()
	}
	password, _ := cleaned["password1"].(string)
	return user.SetPassword(password)
}

// BaseUserCreationFormOptions returns the options of a model form of a user
// model that creates a user from a username and a password, Django's
// BaseUserCreationForm: the fields password1 and password2, a field named
// username as a UsernameField, the autofocus attribute on the field of the
// USERNAME_FIELD of the model, and the password validators, which see the
// user that the cleaned data describes. Add the fields with
// forms.WithFields. Save the user with SetPasswordFromForm, as
// BaseUserCreationForm.Save does.
func BaseUserCreationFormOptions(db *orm.DB) []forms.ModelFormOption {
	return creationFormOptions(db, false, false)
}

// UserCreationFormOptions returns the options of BaseUserCreationFormOptions
// with the rejection of a username that differs from a stored one of the
// model only in case, Django's UserCreationForm. NewUserCreationForm builds
// a form of User with them and the username.
func UserCreationFormOptions(db *orm.DB) []forms.ModelFormOption {
	return creationFormOptions(db, false, true)
}

// AdminUserCreationFormOptions returns the options of UserCreationFormOptions
// with the choice of password-based authentication, Django's
// AdminUserCreationForm: the field usable_password after the password
// fields, which are optional. A user created without a usable password gets
// an unusable one.
func AdminUserCreationFormOptions(db *orm.DB) []forms.ModelFormOption {
	return creationFormOptions(db, true, true)
}

// creationFormOptions returns the options of the user creation forms; admin
// selects those of the admin and checkCase the check of the username case.
func creationFormOptions(db *orm.DB, admin, checkCase bool) []forms.ModelFormOption {
	password1, password2 := newPasswordFields("Password", "Password confirmation")
	opts := []forms.ModelFormOption{
		forms.ForModel(func(m *orm.Model) []forms.ModelFormOption {
			return usernameOptions(db, m, checkCase)
		}),
		forms.WithFormField("password1", password1),
		forms.WithFormField("password2", password2),
	}
	cleanPasswordFields := cleanPasswords
	if admin {
		password1.Required, password2.Required = false, false
		opts = append(opts, forms.WithFormField("usable_password", newUsablePasswordField(helpUsablePassword)))
		cleanPasswordFields = cleanOptionalPasswords
	}
	return append(opts, forms.ForModel(func(m *orm.Model) []forms.ModelFormOption {
		return []forms.ModelFormOption{forms.WithClean(func(form *forms.Form) error {
			cleanPasswordFields(form)
			validatePasswordForUser(form, userFromCleanedData(m, form))
			return nil
		})}
	}))
}

// usernameOptions returns the options of the user creation forms for the
// username of the user model m: the field username as a UsernameField, the
// autofocus attribute on the field of the USERNAME_FIELD, and with checkCase
// the check of Django's UserCreationForm.clean_username.
func usernameOptions(db *orm.DB, m *orm.Model, checkCase bool) []forms.ModelFormOption {
	name := UsernameFieldName(m)
	var opts []forms.ModelFormOption
	if name == "username" {
		opts = append(opts, forms.WithFieldClass("username", newAutofocusUsernameField))
	} else {
		opts = append(opts, forms.WithFieldClass("username", NewUsernameField))
		if w := autofocusWidget(m, name); w != nil {
			opts = append(opts, forms.WithFieldOptions(name, forms.UseWidget(w)))
		}
	}
	if _, ok := m.FieldByAttr("username"); ok && checkCase {
		opts = append(opts, forms.WithCleanField("username", func(form *forms.Form, value any) (any, error) {
			return cleanNewUsername(db, m, form, value)
		}))
	}
	return opts
}

// autofocusWidget returns the default widget of the form field of the model
// field name of m with the autofocus attribute, or nil for a field whose
// widget is not a text, email or number input.
func autofocusWidget(m *orm.Model, name string) forms.Widget {
	mf, ok := m.FieldByAttr(name)
	if !ok || mf.Rel != nil || len(mf.Choices) > 0 {
		return nil
	}
	attrs := forms.Attrs{"autofocus": true}
	switch mf.Kind {
	case orm.KindEmail:
		return forms.EmailInput{Attrs: attrs}
	case orm.KindChar, orm.KindSlug:
		return forms.TextInput{Attrs: attrs}
	case orm.KindInt, orm.KindSmallInt, orm.KindBigInt,
		orm.KindPositiveSmallInt, orm.KindPositiveInt, orm.KindPositiveBigInt:
		return forms.NumberInput{Attrs: attrs}
	default:
		return nil
	}
}

// cleanNewUsername rejects a username that differs from one of a stored user
// of m only in case, Django's UserCreationForm.clean_username. The message is
// the form field's "unique" message, or else the unique error of the
// username field of m.
func cleanNewUsername(db *orm.DB, m *orm.Model, form *forms.Form, value any) (any, error) {
	username, _ := value.(string)
	if username == "" {
		return value, nil
	}
	n, err := orm.DefaultQueryModel(db, m).Filter("username__iexact", username).Count(form.Context())
	if err != nil {
		return nil, fmt.Errorf("auth: check username: %w", err)
	}
	if n == 0 {
		return value, nil
	}
	if field, ok := form.FieldDef("username"); ok {
		if custom, ok := field.Base().ErrorMessages["unique"]; ok {
			return nil, forms.NewValidationError(custom, "unique")
		}
	}
	return nil, m.UniqueErrorMessage("username")
}

// userFromCleanedData returns a new user of the model m with the cleaned
// data of form, the instance that Django's BaseUserCreationForm validates
// the password for after the model form filled it. It returns nil when m is
// not a user model.
func userFromCleanedData(m *orm.Model, form *forms.Form) BaseUser {
	obj := reflect.New(m.GoType()).Interface()
	// A value that does not fit leaves the field empty, as the model
	// validation reports it.
	_ = forms.PopulateStruct(m, form.CleanedData(), obj)
	user, _ := obj.(BaseUser)
	return user
}

// BaseUserCreationForm is a model form of the user model T that creates a
// user, Django's BaseUserCreationForm: Save sets the password from the form
// before it saves the user. NewBaseUserCreationForm builds one. To check the
// username case as well, wrap a model form built with
// UserCreationFormOptions or AdminUserCreationFormOptions:
//
//	form := &auth.BaseUserCreationForm[MyUser]{ModelForm: forms.NewModelForm[MyUser](db,
//		append(auth.UserCreationFormOptions(db), forms.WithFields("username"))...)}
type BaseUserCreationForm[T any] struct {
	*forms.ModelForm[T]
}

// UserCreationForm creates an auth.User from a username and a password,
// Django's UserCreationForm and AdminUserCreationForm.
//
//	form := auth.NewUserCreationForm(db).Bind(r.PostForm)
//	user, err := form.Save(r.Context())
type UserCreationForm = BaseUserCreationForm[User]

// NewBaseUserCreationForm returns an unbound BaseUserCreationForm of the
// user model T with the options of BaseUserCreationFormOptions and then
// opts. Select the fields with forms.WithFields, as a subclass of Django's
// BaseUserCreationForm sets Meta.fields; without it the form has every
// editable field of T.
func NewBaseUserCreationForm[T any](db *orm.DB, opts ...forms.ModelFormOption) *BaseUserCreationForm[T] {
	return &BaseUserCreationForm[T]{forms.NewModelForm[T](db, slices.Concat(BaseUserCreationFormOptions(db), opts)...)}
}

// NewUserCreationForm returns an unbound UserCreationForm with the username
// and the options of UserCreationFormOptions. opts apply after them, so
// forms.WithFields adds fields after the username.
func NewUserCreationForm(db *orm.DB, opts ...forms.ModelFormOption) *UserCreationForm {
	base := slices.Concat([]forms.ModelFormOption{forms.WithFields("username")}, UserCreationFormOptions(db), opts)
	return &UserCreationForm{forms.NewModelForm[User](db, base...)}
}

// NewAdminUserCreationForm is NewUserCreationForm with the options of
// AdminUserCreationFormOptions.
func NewAdminUserCreationForm(db *orm.DB, opts ...forms.ModelFormOption) *UserCreationForm {
	base := slices.Concat([]forms.ModelFormOption{forms.WithFields("username")}, AdminUserCreationFormOptions(db), opts)
	return &UserCreationForm{forms.NewModelForm[User](db, base...)}
}

// Bind returns a copy of the form bound to data.
func (f *BaseUserCreationForm[T]) Bind(data url.Values) *BaseUserCreationForm[T] {
	return &BaseUserCreationForm[T]{f.ModelForm.Bind(data)}
}

// BindFiles returns a copy of the form bound to data and to the uploaded
// files.
func (f *BaseUserCreationForm[T]) BindFiles(data url.Values, uploaded files.UploadedFiles) *BaseUserCreationForm[T] {
	return &BaseUserCreationForm[T]{f.ModelForm.BindFiles(data, uploaded)}
}

// Save validates the form, sets the password with SetPasswordFromForm and
// saves the user with its many-to-many fields, as Django's
// BaseUserCreationForm.save does. A new auth.User, or a user of a model
// that embeds AbstractUser, that the form gives no value for is_active and
// date_joined is active and joins now, Django's defaults of these fields.
func (f *BaseUserCreationForm[T]) Save(ctx context.Context) (*T, error) {
	return f.SaveCommit(ctx, true)
}

// SaveCommit is Save with Django's commit argument. With commit false it
// readies the user as Save does, the defaults and the password, and writes
// nothing: the caller saves the user and then calls SaveM2M.
func (f *BaseUserCreationForm[T]) SaveCommit(ctx context.Context, commit bool) (*T, error) {
	f.SetContext(ctx)
	if f.IsValid() {
		user, ok := any(f.Instance()).(BaseUser)
		if !ok {
			return nil, fmt.Errorf("auth: %T is not a user model", f.Instance())
		}
		if f.Adding() {
			applyUserDefaults(user, formHasField(f.Form))
		}
		if err := SetPasswordFromForm(user, f.Form); err != nil {
			return nil, err
		}
	}
	return f.ModelForm.SaveCommit(ctx, commit)
}

// PrepareNewUser readies user, filled from a valid form of the options of
// the user creation forms, for its first save: the defaults of Save for
// is_active and date_joined, and the password of SetPasswordFromForm. The
// admin of users calls it before it creates the user.
func PrepareNewUser(user BaseUser, form *forms.Form) error {
	applyUserDefaults(user, formHasField(form))
	return SetPasswordFromForm(user, form)
}

// abstractUserEmbedder is a user model that embeds AbstractUser.
type abstractUserEmbedder interface {
	abstractUser() *AbstractUser
}

// abstractUser returns u, for the models that embed AbstractUser.
func (u *AbstractUser) abstractUser() *AbstractUser { return u }

// applyUserDefaults gives a new auth.User, or a user of a model that embeds
// AbstractUser, the defaults of Django's AbstractUser for the fields that has
// reports as not given: is_active true and date_joined now. Another user
// model keeps its own defaults.
func applyUserDefaults(user BaseUser, has func(attr string) bool) {
	var isActive *bool
	var dateJoined *time.Time
	switch u := user.(type) {
	case *User:
		isActive, dateJoined = &u.IsActive, &u.DateJoined
	case abstractUserEmbedder:
		a := u.abstractUser()
		isActive, dateJoined = &a.IsActive, &a.DateJoined
	default:
		return
	}
	if !has("is_active") {
		*isActive = true
	}
	if !has("date_joined") && dateJoined.IsZero() {
		*dateJoined = time.Now().UTC()
	}
}

// formHasField returns a func that reports whether form has the field.
func formHasField(form *forms.Form) func(attr string) bool {
	return func(attr string) bool {
		_, ok := form.FieldDef(attr)
		return ok
	}
}

// UserChangeFormOptions returns the options of a model form of a user model
// that edits user, Django's UserChangeForm: a field named username as a
// UsernameField and the password as a ReadOnlyPasswordHashField, whose help
// text tells how to set a password for a user without a usable one. Select
// the fields with forms.WithFields; NewUserChangeForm selects all of them.
// user is nil for a form without an instance.
func UserChangeFormOptions(user BaseUser) []forms.ModelFormOption {
	help := helpPasswordReadOnly
	if !isNilUser(user) && !user.HasUsablePassword() {
		help = helpPasswordUnusable
	}
	return []forms.ModelFormOption{
		forms.WithFieldClass("username", NewUsernameField),
		forms.WithFormField("password", NewReadOnlyPasswordHashField(forms.Label("Password"), forms.HelpText(help))),
	}
}

// NewUserChangeForm returns a model form that edits user, a user of the
// model T, with every field of T and the options of UserChangeFormOptions,
// as Django's UserChangeForm with fields = "__all__". opts apply after
// them.
func NewUserChangeForm[T any](db *orm.DB, user *T, opts ...forms.ModelFormOption) *forms.ModelForm[T] {
	u, _ := any(user).(BaseUser)
	base := slices.Concat([]forms.ModelFormOption{forms.WithFields(forms.AllFields)}, UserChangeFormOptions(u), opts)
	return forms.NewModelForm[T](db, base...).WithInstance(user)
}

// AdminPasswordChangeForm sets the password of a user in the admin, Django's
// AdminPasswordChangeForm. For a user with a usable password the password
// fields are optional and the field usable_password can remove the password.
type AdminPasswordChangeForm struct {
	*forms.Form
	// User is the user whose password the form sets, of any user model.
	User BaseUser
}

// NewAdminPasswordChangeForm returns an unbound AdminPasswordChangeForm for
// user.
func NewAdminPasswordChangeForm(user BaseUser) *AdminPasswordChangeForm {
	form := forms.New()
	form.RequiredCSSClass = "required"
	password1, password2 := newPasswordFields("Password", "Password confirmation")
	password1.Widget = forms.PasswordInput{Attrs: forms.Attrs{"autocomplete": "new-password", "autofocus": true}}
	form.AddField("password1", password1)
	form.AddField("password2", password2)
	if user.HasUsablePassword() {
		password1.Required, password2.Required = false, false
		form.AddField("usable_password", newUsablePasswordField(helpUsablePasswordWarning))
	}
	form.CleanWith(func(form *forms.Form) error {
		cleanOptionalPasswords(form)
		validatePasswordForUser(form, user)
		return nil
	})
	return &AdminPasswordChangeForm{Form: form, User: user}
}

// Bind returns a copy of the form bound to data.
func (f *AdminPasswordChangeForm) Bind(data url.Values) *AdminPasswordChangeForm {
	return &AdminPasswordChangeForm{Form: f.Form.Bind(data), User: f.User}
}

// ChangedData returns ["password"] when both password fields changed, and an
// empty list otherwise, Django's AdminPasswordChangeForm.changed_data.
func (f *AdminPasswordChangeForm) ChangedData() []string {
	data := f.Form.ChangedData()
	if slices.Contains(data, "password1") && slices.Contains(data, "password2") {
		return []string{"password"}
	}
	return []string{}
}

// Save validates the form, sets the password of User with
// SetPasswordFromForm and stores it, as Django's AdminPasswordChangeForm.save
// does. Sessions of the user that were logged in with the old password end;
// UpdateSessionAuthHash keeps the current one. For a form that is not valid
// it returns an error and changes nothing.
func (f *AdminPasswordChangeForm) Save(ctx context.Context, db *orm.DB) (BaseUser, error) {
	return f.SaveCommit(ctx, db, true)
}

// SaveCommit is Save with Django's commit argument. With commit false it
// sets the password of User and does not store it.
func (f *AdminPasswordChangeForm) SaveCommit(ctx context.Context, db *orm.DB, commit bool) (BaseUser, error) {
	if !f.IsValid() {
		return nil, errors.New("auth: the password could not be changed because the data didn't validate")
	}
	if _, _, err := userKey(db, f.User); err != nil {
		return nil, err
	}
	if err := SetPasswordFromForm(f.User, f.Form); err != nil {
		return nil, err
	}
	if !commit {
		return f.User, nil
	}
	if err := storePassword(ctx, db, f.User); err != nil {
		return nil, err
	}
	return f.User, nil
}
