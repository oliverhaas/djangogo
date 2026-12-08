package admin

import (
	"cmp"
	"maps"
	"net/http"

	"github.com/oliverhaas/djangogo/contrib/auth"
	"github.com/oliverhaas/djangogo/httpcache"
	"github.com/oliverhaas/djangogo/middleware"
	"github.com/oliverhaas/djangogo/orm"
	"github.com/oliverhaas/djangogo/templates"
	"github.com/oliverhaas/djangogo/urls"
)

// msgInvalidAdminLogin is the invalid login error of the admin login form;
// %(username)s is the verbose name of the username field.
const msgInvalidAdminLogin = "Please enter the correct %(username)s and password for a staff account. Note that both fields may be case-sensitive."

// NewAdminAuthenticationForm returns the login form of the admin (Django's
// AdminAuthenticationForm): an auth.AuthenticationForm that also rejects
// users who are not staff, with the error of invalid credentials, and marks
// the labels of required fields with the CSS class "required".
func NewAdminAuthenticationForm(r *http.Request, db *orm.DB) *auth.AuthenticationForm {
	f := auth.NewAuthenticationForm(r, db)
	f.RequiredCSSClass = "required"
	f.ErrorMessages = map[string]string{"invalid_login": msgInvalidAdminLogin}
	f.ConfirmLoginAllowed = confirmStaffLogin
	return f
}

// NewAdminPasswordChangeForm returns the password change form of the admin
// (Django's django.contrib.admin.forms.AdminPasswordChangeForm): an
// auth.PasswordChangeForm that marks the labels of required fields with the
// CSS class "required". It is not auth.NewAdminPasswordChangeForm, the form
// that sets the password of another user.
func NewAdminPasswordChangeForm(user auth.BaseUser) *auth.PasswordChangeForm {
	f := auth.NewPasswordChangeForm(user)
	f.RequiredCSSClass = "required"
	return f
}

// confirmStaffLogin lets active staff users log in (Django's
// AdminAuthenticationForm.confirm_login_allowed).
func confirmStaffLogin(f *auth.AuthenticationForm, u auth.BaseUser) error {
	if err := f.ConfirmActive(u); err != nil {
		return err
	}
	if !auth.IsStaff(u) {
		return f.InvalidLoginError()
	}
	return nil
}

// login renders and processes the admin login form (Django's
// AdminSite.login). GET redirects users who already have access to a safe
// next target or the admin index. POST logs in the user of a valid form and
// redirects; otherwise it renders the form with its errors.
func (s *AdminSite) login(w http.ResponseWriter, r *http.Request) {
	r = middleware.MarkSensitivePost(r)
	httpcache.AddNeverCacheHeaders(w.Header())
	if _, _, ok := postData(w, r); !ok {
		return
	}
	next := s.safeRedirectTarget(r, s.indexURL())
	if r.Method != http.MethodPost && s.HasPermission(r) {
		http.Redirect(w, r, next, http.StatusFound)
		return
	}
	newForm := s.LoginForm
	if newForm == nil {
		newForm = NewAdminAuthenticationForm
	}
	form := newForm(r, s.db)
	if r.Method == http.MethodPost {
		form = form.Bind(r.PostForm)
		if form.IsValid() {
			if err := auth.LoginRequest(r, s.db, form.User()); err != nil {
				http.Error(w, "failed to log in", http.StatusInternalServerError)
				return
			}
			http.Redirect(w, r, next, http.StatusFound)
			return
		}
		if form.Err() != nil {
			http.Error(w, "failed to log in", http.StatusInternalServerError)
			return
		}
	}
	s.renderLogin(w, r, form, next)
}

// renderLogin renders admin/login.html with the form, redirect target, and
// site context.
func (s *AdminSite) renderLogin(w http.ResponseWriter, r *http.Request, form *auth.AuthenticationForm, next string) {
	ctx := s.EachContext(r)
	u, _ := auth.RequestUser(r)
	ctx["title"] = "Log in"
	ctx["subtitle"] = ""
	ctx["app_path"] = middleware.FullPath(r, false)
	ctx["username"] = auth.GetUsername(u)
	ctx["next"] = next
	ctx["redirect_field_name"] = auth.DefaultRedirectFieldName
	ctx["form"] = form
	ctx["action"] = middleware.FullPath(r, false)
	maps.Copy(ctx, s.extraContext(r, "login"))
	s.render(w, r, cmp.Or(s.LoginTemplate, "admin/login.html"), ctx)
}

// logout handles POST /admin/logout/ (Django's AdminSite.logout). GET returns
// 405 Method Not Allowed, matching Django 5+.
func (s *AdminSite) logout(w http.ResponseWriter, r *http.Request) {
	ctx := s.EachContext(r)
	// Override has_permission because the user is being logged out now.
	ctx["has_permission"] = false
	maps.Copy(ctx, s.extraContext(r, "logout"))
	v := &auth.LogoutView{
		Templates:    s.engine,
		TemplateName: cmp.Or(s.LogoutTemplate, auth.LoggedOutTemplate),
		ExtraContext: ctx,
	}
	v.ServeHTTP(w, r.WithContext(templates.WithCurrentApp(r.Context(), s.siteName())))
}

// passwordChange handles /admin/password_change/ via auth.PasswordChangeView
// using the admin's templates and site context.
func (s *AdminSite) passwordChange(w http.ResponseWriter, r *http.Request) {
	ctx := s.EachContext(r)
	maps.Copy(ctx, s.extraContext(r, "password_change"))
	v := &auth.PasswordChangeView{
		DB:                 s.db,
		Templates:          s.engine,
		TemplateName:       cmp.Or(s.PasswordChangeTemplate, auth.PasswordChangeTemplate),
		SuccessURL:         s.passwordChangeDoneURL(),
		ExtraContext:       ctx,
		PasswordChangeForm: s.PasswordChangeForm,
	}
	if v.PasswordChangeForm == nil {
		v.PasswordChangeForm = NewAdminPasswordChangeForm
	}
	v.ServeHTTP(w, r.WithContext(templates.WithCurrentApp(r.Context(), s.siteName())))
}

// passwordChangeDone handles /admin/password_change/done/ via
// auth.PasswordChangeDoneView using the admin's templates and site context.
func (s *AdminSite) passwordChangeDone(w http.ResponseWriter, r *http.Request) {
	ctx := s.EachContext(r)
	maps.Copy(ctx, s.extraContext(r, "password_change_done"))
	v := &auth.PasswordChangeDoneView{
		Templates:    s.engine,
		TemplateName: cmp.Or(s.PasswordChangeDoneTemplate, auth.PasswordChangeDoneTemplate),
		ExtraContext: ctx,
	}
	v.ServeHTTP(w, r.WithContext(templates.WithCurrentApp(r.Context(), s.siteName())))
}

// safeRedirectTarget returns the safe "next" target from POST or query
// parameters, falling back to fallback when absent or unsafe.
func (s *AdminSite) safeRedirectTarget(r *http.Request, fallback string) string {
	next := ""
	if r.PostForm != nil {
		if vs := r.PostForm[auth.DefaultRedirectFieldName]; len(vs) > 0 {
			next = vs[len(vs)-1]
		}
	}
	if next == "" {
		if vs := r.URL.Query()[auth.DefaultRedirectFieldName]; len(vs) > 0 {
			next = vs[len(vs)-1]
		}
	}
	if next != "" && auth.URLHasAllowedHostAndScheme(next, []string{r.Host}, r.TLS != nil) {
		return next
	}
	return fallback
}

// passwordResetRoutes returns the routes of AdminSite.PasswordReset: the
// password reset views of the auth package, rendered with the admin's
// templates and site context.
func (s *AdminSite) passwordResetRoutes() []urls.Route {
	return urls.Include(s.prefix(), "",
		urls.Path("password_reset/", auth.LoginNotRequired(http.HandlerFunc(s.passwordReset)), "admin_password_reset"),
		urls.Path("password_reset/done/", auth.LoginNotRequired(http.HandlerFunc(s.passwordResetDone)), "password_reset_done"),
		urls.Path("reset/<uidb64>/<token>/", auth.LoginNotRequired(http.HandlerFunc(s.passwordResetConfirm)), "password_reset_confirm"),
		urls.Path("reset/done/", auth.LoginNotRequired(http.HandlerFunc(s.passwordResetComplete)), "password_reset_complete"),
	)
}

// passwordResetContext returns the template context of the password reset
// page view: the context of every admin page, the login URL of the admin and
// the ExtraContext values of view.
func (s *AdminSite) passwordResetContext(r *http.Request, view string) map[string]any {
	ctx := s.EachContext(r)
	ctx["login_url"] = s.loginURL()
	maps.Copy(ctx, s.extraContext(r, view))
	return ctx
}

// passwordReset serves the page that asks for the email address.
func (s *AdminSite) passwordReset(w http.ResponseWriter, r *http.Request) {
	v := &auth.PasswordResetView{
		DB:           s.db,
		Templates:    s.engine,
		SuccessURL:   s.prefix() + "/password_reset/done/",
		ExtraContext: s.passwordResetContext(r, "password_reset"),
	}
	v.ServeHTTP(w, r.WithContext(templates.WithCurrentApp(r.Context(), s.siteName())))
}

// passwordResetDone serves the page after the email is sent.
func (s *AdminSite) passwordResetDone(w http.ResponseWriter, r *http.Request) {
	v := &auth.PasswordResetDoneView{
		Templates:    s.engine,
		ExtraContext: s.passwordResetContext(r, "password_reset_done"),
	}
	v.ServeHTTP(w, r.WithContext(templates.WithCurrentApp(r.Context(), s.siteName())))
}

// passwordResetConfirm serves the link of the email and the new password
// form.
func (s *AdminSite) passwordResetConfirm(w http.ResponseWriter, r *http.Request) {
	v := &auth.PasswordResetConfirmView{
		DB:           s.db,
		Templates:    s.engine,
		SuccessURL:   s.prefix() + "/reset/done/",
		ExtraContext: s.passwordResetContext(r, "password_reset_confirm"),
	}
	v.ServeHTTP(w, r.WithContext(templates.WithCurrentApp(r.Context(), s.siteName())))
}

// passwordResetComplete serves the page after the new password is set.
func (s *AdminSite) passwordResetComplete(w http.ResponseWriter, r *http.Request) {
	v := &auth.PasswordResetCompleteView{
		Templates:    s.engine,
		ExtraContext: s.passwordResetContext(r, "password_reset_complete"),
	}
	v.ServeHTTP(w, r.WithContext(templates.WithCurrentApp(r.Context(), s.siteName())))
}
