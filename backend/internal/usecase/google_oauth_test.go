package usecase

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"mahasigma/backend/internal/auth"
	"mahasigma/backend/internal/entity"
	"mahasigma/backend/internal/platform/googleoauth"
)

const testCodeVerifier = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"

type fakeGoogleClient struct {
	configured     bool
	authURL        string
	authErr        error
	token          googleoauth.Token
	exchangeErr    error
	info           googleoauth.UserInfo
	userInfoErr    error
	exchangeCode   string
	exchangeVerify string
	authChallenge  string
	userInfoToken  string
	exchangeCalls  int
	userInfoCalls  int
}

func (f *fakeGoogleClient) Configured() bool { return f.configured }

func (f *fakeGoogleClient) AuthCodeURL(state, codeChallenge string) (string, error) {
	f.authChallenge = codeChallenge
	if f.authErr != nil {
		return "", f.authErr
	}
	base := f.authURL
	if base == "" {
		base = googleoauth.DefaultAuthURL
	}
	return base + "?state=" + state + "&code_challenge=" + codeChallenge + "&code_challenge_method=S256", nil
}

func (f *fakeGoogleClient) Exchange(_ context.Context, code, codeVerifier string) (googleoauth.Token, error) {
	f.exchangeCalls++
	f.exchangeCode = code
	f.exchangeVerify = codeVerifier
	if f.exchangeErr != nil {
		return googleoauth.Token{}, f.exchangeErr
	}
	return f.token, nil
}

func (f *fakeGoogleClient) UserInfo(_ context.Context, accessToken string) (googleoauth.UserInfo, error) {
	f.userInfoCalls++
	f.userInfoToken = accessToken
	if f.userInfoErr != nil {
		return googleoauth.UserInfo{}, f.userInfoErr
	}
	return f.info, nil
}

func newGoogleTestAuth(client GoogleOAuthClient) (*Auth, *testAuthRepository) {
	service, repo, _ := newTestAuth()
	if client != nil {
		service.google = client
	}
	return service, repo
}

func TestGoogleOAuthNotConfigured(t *testing.T) {
	service, _ := newGoogleTestAuth(nil)
	if service.GoogleOAuthConfigured() {
		t.Fatal("GoogleOAuthConfigured() = true without client")
	}
	if _, err := service.GoogleAuthURL("state-1", "challenge-1"); !errors.Is(err, ErrGoogleNotConfigured) {
		t.Fatalf("GoogleAuthURL() error = %v, want ErrGoogleNotConfigured", err)
	}
	if _, err := service.LoginWithGoogle(context.Background(), "code-1", testCodeVerifier); !errors.Is(err, ErrGoogleNotConfigured) {
		t.Fatalf("LoginWithGoogle() error = %v, want ErrGoogleNotConfigured", err)
	}

	unconfigured := &fakeGoogleClient{configured: false}
	service, _ = newGoogleTestAuth(unconfigured)
	if service.GoogleOAuthConfigured() {
		t.Fatal("GoogleOAuthConfigured() = true for unconfigured client")
	}
	if _, err := service.LoginWithGoogle(context.Background(), "code-1", testCodeVerifier); !errors.Is(err, ErrGoogleNotConfigured) {
		t.Fatalf("LoginWithGoogle() error = %v, want ErrGoogleNotConfigured", err)
	}
	if unconfigured.exchangeCalls != 0 {
		t.Fatalf("unconfigured client Exchange calls = %d, want 0", unconfigured.exchangeCalls)
	}
}

func TestGoogleAuthURLPassesPKCEChallenge(t *testing.T) {
	client := &fakeGoogleClient{configured: true, authURL: "https://accounts.google.com/o/oauth2/v2/auth"}
	service, _ := newGoogleTestAuth(client)
	if !service.GoogleOAuthConfigured() {
		t.Fatal("GoogleOAuthConfigured() = false, want true")
	}
	challenge := googleoauth.CodeChallengeS256(testCodeVerifier)
	got, err := service.GoogleAuthURL("state-abc", challenge)
	if err != nil {
		t.Fatalf("GoogleAuthURL() error = %v", err)
	}
	if !strings.HasPrefix(got, "https://accounts.google.com/o/oauth2/v2/auth") || !strings.Contains(got, "state=state-abc") || !strings.Contains(got, "code_challenge="+challenge) || !strings.Contains(got, "code_challenge_method=S256") {
		t.Fatalf("GoogleAuthURL() = %q, want authorization URL with state and PKCE S256 challenge", got)
	}
	if client.authChallenge != challenge {
		t.Fatalf("client AuthCodeURL challenge = %q, want %q", client.authChallenge, challenge)
	}

	client.authErr = googleoauth.ErrNotConfigured
	if _, err := service.GoogleAuthURL("state-abc", challenge); !errors.Is(err, ErrGoogleOAuthFailed) {
		t.Fatalf("GoogleAuthURL() client error = %v, want ErrGoogleOAuthFailed", err)
	}
}

func TestLoginWithGoogleCreatesVerifiedUserAndUsesFallbacks(t *testing.T) {
	client := &fakeGoogleClient{
		configured: true,
		token:      googleoauth.Token{AccessToken: "fake-access-token"},
		info: googleoauth.UserInfo{
			Sub:           "  google-sub-new  ",
			Email:         " New.User@Gmail.COM ",
			EmailVerified: true,
			Name:          "  Google User  ",
		},
	}
	service, repo := newGoogleTestAuth(client)

	user, err := service.LoginWithGoogle(context.Background(), "  auth-code-1  ", "  "+testCodeVerifier+"  ")
	if err != nil {
		t.Fatalf("LoginWithGoogle() error = %v", err)
	}
	if client.exchangeCode != "auth-code-1" || client.exchangeVerify != testCodeVerifier || client.userInfoToken != "fake-access-token" {
		t.Fatalf("client calls = code %q verifier %q token %q, want trimmed code/verifier and exchanged token", client.exchangeCode, client.exchangeVerify, client.userInfoToken)
	}
	if user.Email != "new.user@gmail.com" || user.Name != "Google User" || user.Role != "user" || !user.IsActive || user.EmailVerifiedAt == nil {
		t.Fatalf("created Google user = %+v, want normalized verified active role=user", user)
	}
	if !strings.HasPrefix(user.PasswordHash, "$2") || auth.CheckPassword("", user.PasswordHash) || auth.CheckPassword("anything", user.PasswordHash) {
		t.Fatal("Google-created user does not have an unusable bcrypt placeholder password hash")
	}

	// Same google_sub logs into the same account even if Google reports another (non-Gmail) email.
	client.info.Email = "changed@example.com"
	sameUser, err := service.LoginWithGoogle(context.Background(), "auth-code-2", testCodeVerifier)
	if err != nil || sameUser.ID != user.ID || len(repo.users) != 1 {
		t.Fatalf("second Google login = (%+v, %v), users=%d, want same user", sameUser, err, len(repo.users))
	}

	// Missing Google name falls back to the local part of the normalized email.
	client.info = googleoauth.UserInfo{Sub: "google-sub-fallback", Email: "Fallback.Name@Googlemail.com", EmailVerified: true, Name: "   "}
	fallbackUser, err := service.LoginWithGoogle(context.Background(), "auth-code-3", testCodeVerifier)
	if err != nil {
		t.Fatalf("fallback LoginWithGoogle() error = %v", err)
	}
	if fallbackUser.Name != "fallback.name" {
		t.Fatalf("fallback name = %q, want local part %q", fallbackUser.Name, "fallback.name")
	}
}

func TestLoginWithGoogleAutoLinksEligibleExistingEmailUser(t *testing.T) {
	cases := []struct {
		name           string
		existingEmail  string
		googleEmail    string
		hostedDomain   string
		wantEmail      string
		wantGoogleSub  bool
		wantVerified   bool
		wantRole       string
		wantPasswordOK bool
	}{
		{
			name:          "gmail existing admin auto-links",
			existingEmail: "admin@gmail.com",
			googleEmail:   "ADMIN@Gmail.com",
			wantEmail:     "admin@gmail.com",
			wantGoogleSub: true,
			wantVerified:  true,
			wantRole:      "admin",
		},
		{
			name:          "googlemail existing user auto-links",
			existingEmail: "person@googlemail.com",
			googleEmail:   "Person@GoogleMail.com",
			wantEmail:     "person@googlemail.com",
			wantGoogleSub: true,
			wantVerified:  true,
			wantRole:      "user",
		},
		{
			name:          "workspace hosted domain existing admin auto-links",
			existingEmail: "admin@sekolah.example",
			googleEmail:   "Admin@Sekolah.Example",
			hostedDomain:  "sekolah.example",
			wantEmail:     "admin@sekolah.example",
			wantGoogleSub: true,
			wantVerified:  true,
			wantRole:      "admin",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, repo := newGoogleTestAuth(&fakeGoogleClient{
				configured: true,
				token:      googleoauth.Token{AccessToken: "fake-access-token"},
				info: googleoauth.UserInfo{
					Sub:           "google-sub-existing",
					Email:         tc.googleEmail,
					EmailVerified: true,
					Name:          "Google Display Name",
					HD:            tc.hostedDomain,
				},
			})
			existingHash, err := auth.HashPassword("existing-password-123")
			if err != nil {
				t.Fatal(err)
			}
			existing := entityUserForTest(tc.existingEmail, existingHash, "Existing User", tc.wantRole, true, nil)
			repo.users[tc.existingEmail] = existing
			repo.nextID = 2

			user, err := service.LoginWithGoogle(context.Background(), "auth-code", testCodeVerifier)
			if err != nil {
				t.Fatalf("LoginWithGoogle() error = %v", err)
			}
			if user.ID != existing.ID || user.Role != tc.wantRole || user.Name != "Existing User" || user.PasswordHash != existingHash || user.EmailVerifiedAt == nil || !user.IsActive {
				t.Fatalf("auto-linked user = %+v, want preserved role/name/password with verified email", user)
			}
			if !auth.CheckPassword("existing-password-123", user.PasswordHash) {
				t.Fatal("existing password was changed by auto-link")
			}
			if _, linked := repo.googleSubs["google-sub-existing"]; linked != tc.wantGoogleSub {
				t.Fatalf("google sub linked = %v, want %v", linked, tc.wantGoogleSub)
			}
		})
	}
}

func TestLoginWithGoogleRejectsUnsafeAutoLinkForExistingNonWorkspaceEmail(t *testing.T) {
	for _, hostedDomain := range []string{"", "   "} {
		service, repo := newGoogleTestAuth(&fakeGoogleClient{
			configured: true,
			token:      googleoauth.Token{AccessToken: "fake-access-token"},
			info: googleoauth.UserInfo{
				Sub:           "google-sub-unsafe",
				Email:         "Person@Example.com",
				EmailVerified: true,
				Name:          "Google Person",
				HD:            hostedDomain,
			},
		})
		existingHash, err := auth.HashPassword("existing-password-123")
		if err != nil {
			t.Fatal(err)
		}
		repo.users["person@example.com"] = entityUserForTest("person@example.com", existingHash, "Existing Person", "user", true, nil)

		_, err = service.LoginWithGoogle(context.Background(), "auth-code", testCodeVerifier)
		if !errors.Is(err, ErrGoogleEmailNotSupported) {
			t.Fatalf("LoginWithGoogle() error = %v, want ErrGoogleEmailNotSupported", err)
		}
		if len(repo.googleSubs) != 0 {
			t.Fatal("non-Gmail/non-Workspace existing account was auto-linked")
		}
		user := repo.users["person@example.com"]
		if user.EmailVerifiedAt != nil || user.PasswordHash != existingHash || user.Role != "user" || user.Name != "Existing Person" {
			t.Fatalf("rejected auto-link mutated existing user: %+v", user)
		}
	}
}

func TestLoginWithGoogleRejectsInvalidProfilesAndProviderErrors(t *testing.T) {
	cases := []struct {
		name      string
		client    *fakeGoogleClient
		verifier  string
		wantErr   error
		wantText  string
		wantNoNet bool
	}{
		{
			name: "exchange failure",
			client: &fakeGoogleClient{
				configured:  true,
				exchangeErr: errors.New("token endpoint returned HTTP 500"),
			},
			wantErr:  ErrGoogleOAuthFailed,
			wantText: "token endpoint returned HTTP 500",
		},
		{
			name: "userinfo failure",
			client: &fakeGoogleClient{
				configured:  true,
				token:       googleoauth.Token{AccessToken: "fake-access-token"},
				userInfoErr: errors.New("userinfo endpoint returned HTTP 401"),
			},
			wantErr:  ErrGoogleOAuthFailed,
			wantText: "userinfo endpoint returned HTTP 401",
		},
		{
			name: "empty code",
			client: &fakeGoogleClient{
				configured: true,
			},
			wantErr: ErrGoogleOAuthFailed,
		},
		{
			name: "missing code verifier",
			client: &fakeGoogleClient{
				configured: true,
			},
			verifier:  "   ",
			wantErr:   ErrGoogleOAuthFailed,
			wantText:  "missing code verifier",
			wantNoNet: true,
		},
		{
			name: "missing subject",
			client: &fakeGoogleClient{
				configured: true,
				info:       googleoauth.UserInfo{Sub: " ", Email: "person@gmail.com", EmailVerified: true},
			},
			wantErr: ErrGoogleOAuthFailed,
		},
		{
			name: "email not verified",
			client: &fakeGoogleClient{
				configured: true,
				info:       googleoauth.UserInfo{Sub: "sub-1", Email: "person@gmail.com", EmailVerified: false},
			},
			wantErr: ErrGoogleEmailUnverified,
		},
		{
			name: "email missing",
			client: &fakeGoogleClient{
				configured: true,
				info:       googleoauth.UserInfo{Sub: "sub-1", Email: " ", EmailVerified: true},
			},
			wantErr: ErrGoogleEmailUnverified,
		},
		{
			name: "email invalid",
			client: &fakeGoogleClient{
				configured: true,
				info:       googleoauth.UserInfo{Sub: "sub-1", Email: "not-an-email", EmailVerified: true},
			},
			wantErr: ErrGoogleEmailUnverified,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			service, repo := newGoogleTestAuth(tc.client)
			verifier := tc.verifier
			if verifier == "" {
				verifier = testCodeVerifier
			}
			_, err := service.LoginWithGoogle(context.Background(), "auth-code", verifier)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("LoginWithGoogle() error = %v, want %v", err, tc.wantErr)
			}
			if tc.wantText != "" && !strings.Contains(err.Error(), tc.wantText) {
				t.Fatalf("LoginWithGoogle() error = %q, want substring %q", err.Error(), tc.wantText)
			}
			if tc.wantNoNet && tc.client.exchangeCalls != 0 {
				t.Fatalf("Exchange calls = %d, want 0", tc.client.exchangeCalls)
			}
			if len(repo.users) != 0 {
				t.Fatalf("rejected Google login created %d users, want 0", len(repo.users))
			}
		})
	}
}

func TestLoginWithGoogleInactiveUserIsDeniedWithoutLink(t *testing.T) {
	service, repo := newGoogleTestAuth(&fakeGoogleClient{
		configured: true,
		token:      googleoauth.Token{AccessToken: "fake-access-token"},
		info: googleoauth.UserInfo{
			Sub:           "google-sub-inactive",
			Email:         "inactive@gmail.com",
			EmailVerified: true,
			Name:          "Inactive User",
		},
	})
	repo.users["inactive@gmail.com"] = entityUserForTest("inactive@gmail.com", "hash", "Inactive User", "user", false, nil)

	if _, err := service.LoginWithGoogle(context.Background(), "auth-code", testCodeVerifier); !errors.Is(err, ErrGoogleUserInactive) {
		t.Fatalf("LoginWithGoogle() error = %v, want ErrGoogleUserInactive", err)
	}
	if len(repo.googleSubs) != 0 {
		t.Fatalf("inactive user was linked to %d google subjects, want 0", len(repo.googleSubs))
	}
	if repo.users["inactive@gmail.com"].EmailVerifiedAt != nil {
		t.Fatal("inactive user was marked verified by rejected Google login")
	}
}

func TestGoogleAutoLinkAllowedPolicy(t *testing.T) {
	cases := []struct {
		email string
		hd    string
		want  bool
	}{
		{email: "user@gmail.com", want: true},
		{email: "user@googlemail.com", want: true},
		{email: "user@GMAIL.COM", want: true},
		{email: "user@sekolah.example", hd: "sekolah.example", want: true},
		{email: "user@gmail.com", hd: "sekolah.example", want: true},
		{email: "user@sekolah.example", hd: "   ", want: false},
		{email: "user@example.com", want: false},
		{email: "user@outlook.com", hd: "", want: false},
		{email: "user@gmail.com.evil.example", want: false},
		{email: "not-an-email", want: false},
	}
	for _, tc := range cases {
		if got := googleAutoLinkAllowed(tc.email, tc.hd); got != tc.want {
			t.Errorf("googleAutoLinkAllowed(%q, %q) = %v, want %v", tc.email, tc.hd, got, tc.want)
		}
	}
}

func entityUserForTest(email, passwordHash, name, role string, active bool, verifiedAt *time.Time) entity.User {
	now := time.Date(2026, time.December, 18, 12, 0, 0, 0, time.UTC)
	return entity.User{
		ID:              1,
		Email:           email,
		PasswordHash:    passwordHash,
		Name:            name,
		Role:            role,
		IsActive:        active,
		EmailVerifiedAt: verifiedAt,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
}
