package httpapi

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"slices"
	"time"

	"github.com/helmedeiros/catchkeep/backend/internal/app"
	"github.com/helmedeiros/catchkeep/backend/internal/domain"
)

const sessionCookie = "ck_session"

type tokenKey struct{}

// readSessionCookie puts the session token, if any, into the request context.
func readSessionCookie(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(sessionCookie); err == nil && c.Value != "" {
			r = r.WithContext(context.WithValue(r.Context(), tokenKey{}, c.Value))
		}
		next.ServeHTTP(w, r)
	})
}

type deviceKey struct{}

// markDevice notes the address a request comes from, which sign-in limits
// wrong PINs by. Forwarded headers are ignored: anyone could set them.
func markDevice(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		if err != nil {
			host = r.RemoteAddr
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), deviceKey{}, host)))
	})
}

func device(ctx context.Context) string {
	d, _ := ctx.Value(deviceKey{}).(string)
	return d
}

type adminKey struct{}

// markAdmin marks requests made on the host itself and addressed to it as
// localhost: only the computer running CatchKeep may create profiles and
// reset PINs (OD-07, decided). A forwarded request is never admin.
func markAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		host, _, err := net.SplitHostPort(r.RemoteAddr)
		ip := net.ParseIP(host)
		if err == nil && ip != nil && ip.IsLoopback() && slices.Contains(loopbackNames, hostName(r.Host)) && r.Header.Get("X-Forwarded-For") == "" {
			r = r.WithContext(context.WithValue(r.Context(), adminKey{}, true))
		}
		next.ServeHTTP(w, r)
	})
}

func isAdmin(ctx context.Context) bool {
	admin, _ := ctx.Value(adminKey{}).(bool)
	return admin
}

func adminOnly() Error {
	return errorBody(codeAdminOnly, "Only the computer running CatchKeep can do this.")
}

func (s *server) GetHost(ctx context.Context, _ GetHostRequestObject) (GetHostResponseObject, error) {
	out := GetHost200JSONResponse{Admin: isAdmin(ctx), Addresses: []string{}}
	if out.Admin && s.services.Addresses != nil {
		out.Addresses = append(out.Addresses, s.services.Addresses()...)
	}
	return out, nil
}

func (s *server) ResetPin(ctx context.Context, req ResetPinRequestObject) (ResetPinResponseObject, error) {
	if !isAdmin(ctx) {
		return ResetPin403JSONResponse{ErrorJSONResponse(adminOnly())}, nil
	}
	err := s.services.Sessions.ResetPIN(ctx, device(ctx), domain.TrainerID(req.ProfileId), req.Body.Pin)
	switch {
	case errors.Is(err, domain.ErrInvalidPIN):
		return ResetPin422JSONResponse(errorBody(codeValidationFailed, err.Error())), nil
	case errors.Is(err, domain.ErrTrainerNotFound):
		return ResetPin404JSONResponse(errorBody(codeNotFound, "No such profile.")), nil
	case err != nil:
		return nil, err
	}
	return ResetPin204Response{}, nil
}

func tokenFrom(ctx context.Context) string {
	token, _ := ctx.Value(tokenKey{}).(string)
	return token
}

func (s *server) sessionCookie(value string, maxAge int) string {
	// Secure follows the serving scheme: the host serves plain HTTP on its
	// network (OD-04, decided), so it is off unless configured.
	c := &http.Cookie{ //nolint:gosec // Secure is set from config, see above
		Name:     sessionCookie,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   s.services.SecureCookies,
		SameSite: http.SameSiteStrictMode,
	}
	return c.String()
}

func toProfile(p app.ProfileSummary) ProfileSummary {
	return ProfileSummary{Id: string(p.ID), DisplayName: p.DisplayName}
}

func (s *server) ListProfiles(ctx context.Context, _ ListProfilesRequestObject) (ListProfilesResponseObject, error) {
	list, err := s.services.Profiles.List(ctx)
	if err != nil {
		return nil, err
	}
	out := make(ListProfiles200JSONResponse, 0, len(list))
	for _, p := range list {
		out = append(out, toProfile(p))
	}
	return out, nil
}

func (s *server) CreateProfile(ctx context.Context, req CreateProfileRequestObject) (CreateProfileResponseObject, error) {
	if !isAdmin(ctx) {
		return CreateProfile403JSONResponse{ErrorJSONResponse(adminOnly())}, nil
	}
	p, err := s.services.Profiles.Create(ctx, device(ctx), req.Body.DisplayName, req.Body.Pin)
	switch {
	case errors.Is(err, domain.ErrInvalidDisplayName), errors.Is(err, domain.ErrInvalidPIN):
		return CreateProfile422JSONResponse(errorBody(codeValidationFailed, err.Error())), nil
	case errors.Is(err, domain.ErrDisplayNameTaken):
		return CreateProfile409JSONResponse(errorBody(codeNameTaken, err.Error())), nil
	case err != nil:
		return nil, err
	}
	return CreateProfile201JSONResponse(toProfile(p)), nil
}

func (s *server) SignIn(ctx context.Context, req SignInRequestObject) (SignInResponseObject, error) {
	if err := domain.ValidatePIN(req.Body.Pin); err != nil {
		return SignIn422JSONResponse(errorBody(codeValidationFailed, err.Error())), nil
	}
	token, me, err := s.services.Sessions.SignIn(ctx, device(ctx), domain.TrainerID(req.Body.ProfileId), req.Body.Pin)
	var locked *domain.LockedOutError
	switch {
	case errors.As(err, &locked):
		slog.WarnContext(ctx, "sign-in refused: too many wrong PINs", "device", device(ctx), "profile", req.Body.ProfileId, "until", locked.Until)
		body := errorBody(codeRateLimited, "Too many wrong PINs. Try again later.")
		body.Error.Details = &map[string]any{"retryAfter": locked.Until.UTC().Format(time.RFC3339)}
		return SignIn429JSONResponse(body), nil
	case errors.Is(err, domain.ErrWrongPIN):
		return SignIn401JSONResponse{ErrorJSONResponse(errorBody(codePINInvalid, "Wrong PIN."))}, nil
	case err != nil:
		return nil, err
	}
	cookie := s.sessionCookie(token, int(domain.SessionIdleTimeout.Seconds()))
	return SignIn200JSONResponse{
		Body:    Me(toProfile(me)),
		Headers: SignIn200ResponseHeaders{SetCookie: &cookie},
	}, nil
}

func (s *server) SignOut(ctx context.Context, _ SignOutRequestObject) (SignOutResponseObject, error) {
	token := tokenFrom(ctx)
	if token == "" {
		return SignOut401JSONResponse{ErrorJSONResponse(errorBody(codeUnauthenticated, "Not signed in."))}, nil
	}
	if err := s.services.Sessions.SignOut(ctx, token); err != nil {
		return nil, err
	}
	cookie := s.sessionCookie("", -1)
	return SignOut204Response{Headers: SignOut204ResponseHeaders{SetCookie: &cookie}}, nil
}

func (s *server) GetMe(ctx context.Context, _ GetMeRequestObject) (GetMeResponseObject, error) {
	me, err := s.services.Sessions.Resolve(ctx, tokenFrom(ctx))
	if errors.Is(err, domain.ErrNoSession) {
		return GetMe401JSONResponse{ErrorJSONResponse(errorBody(codeUnauthenticated, "Not signed in."))}, nil
	}
	if err != nil {
		return nil, err
	}
	return GetMe200JSONResponse(toProfile(me)), nil
}

func (s *server) GetAutostart(ctx context.Context, _ GetAutostartRequestObject) (GetAutostartResponseObject, error) {
	if !isAdmin(ctx) {
		return GetAutostart403JSONResponse{ErrorJSONResponse(adminOnly())}, nil
	}
	state, err := s.services.Autostart.State()
	if err != nil {
		return nil, err
	}
	return GetAutostart200JSONResponse{Supported: state.Supported, Enabled: state.Enabled}, nil
}

func (s *server) SetAutostart(ctx context.Context, req SetAutostartRequestObject) (SetAutostartResponseObject, error) {
	if !isAdmin(ctx) {
		return SetAutostart403JSONResponse{ErrorJSONResponse(adminOnly())}, nil
	}
	state, err := s.services.Autostart.Set(req.Body.Enabled)
	switch {
	case errors.Is(err, app.ErrAutostartUnsupported):
		return SetAutostart409JSONResponse(errorBody(codeNoAutostart, "This computer can't start CatchKeep at login from here.")), nil
	case err != nil:
		return nil, err
	}
	return SetAutostart200JSONResponse{Supported: state.Supported, Enabled: state.Enabled}, nil
}

func (s *server) GetSignIns(ctx context.Context, _ GetSignInsRequestObject) (GetSignInsResponseObject, error) {
	if !isAdmin(ctx) {
		return GetSignIns403JSONResponse{ErrorJSONResponse(adminOnly())}, nil
	}
	records, err := s.services.Sessions.SignIns(ctx)
	if err != nil {
		return nil, err
	}
	out := GetSignIns200JSONResponse{Entries: make([]SignInEntry, 0, len(records))}
	for _, r := range records {
		e := SignInEntry{Kind: SignInEntryKind(r.Kind), Device: r.Device, At: r.At}
		if r.ProfileName != "" {
			id, name := r.TrainerID, r.ProfileName
			e.ProfileId, e.ProfileName = (*ProfileId)(&id), &name
		}
		out.Entries = append(out.Entries, e)
	}
	return out, nil
}

func (s *server) GetBackup(ctx context.Context, req GetBackupRequestObject) (GetBackupResponseObject, error) {
	var trainer domain.TrainerID
	if req.Params.Scope != nil && *req.Params.Scope == All {
		if !isAdmin(ctx) {
			return GetBackup403JSONResponse(adminOnly()), nil
		}
	} else {
		var err error
		if trainer, err = s.trainer(ctx); errors.Is(err, errNotSignedIn) {
			return GetBackup401JSONResponse{unauthenticated()}, nil
		} else if err != nil {
			return nil, err
		}
	}
	var out bytes.Buffer
	name, _, err := s.services.Backups.Export(ctx, &out, trainer)
	if err != nil {
		return nil, err
	}
	disposition := `attachment; filename="` + name + `"`
	return GetBackup200ApplicationzipResponse{
		Body: &out, ContentLength: int64(out.Len()),
		Headers: GetBackup200ResponseHeaders{ContentDisposition: &disposition},
	}, nil
}

// maxBackupBytes bounds uploaded backups.
const maxBackupBytes = 256 << 20

func (s *server) RestoreBackup(ctx context.Context, req RestoreBackupRequestObject) (RestoreBackupResponseObject, error) {
	if !isAdmin(ctx) {
		return RestoreBackup403JSONResponse{ErrorJSONResponse(adminOnly())}, nil
	}
	backup, err := io.ReadAll(io.LimitReader(req.Body, maxBackupBytes+1))
	if tooLarge(err) || len(backup) > maxBackupBytes {
		return RestoreBackup413JSONResponse(errorBody(codePayloadTooLarge, "The file is larger than 256 MB.")), nil
	}
	if err != nil {
		return nil, fmt.Errorf("read backup: %w", err)
	}
	confirm := req.Params.Confirm != nil && *req.Params.Confirm
	restore := s.services.Backups.Preview
	if confirm {
		restore = s.services.Backups.Restore
	}
	p, err := restore(ctx, backup)
	var taken *domain.ProfileNameTakenError
	switch {
	case errors.Is(err, domain.ErrBackupInvalid):
		return RestoreBackup422JSONResponse(errorBody(codeBackupInvalid, "This isn't a CatchKeep backup, or it is damaged.")), nil
	case errors.Is(err, domain.ErrBackupTooNew):
		return RestoreBackup422JSONResponse(errorBody(codeBackupTooNew, "This backup comes from a newer CatchKeep. Update CatchKeep, then restore it.")), nil
	case errors.As(err, &taken):
		return RestoreBackup409JSONResponse(errorBody(codeNameTaken, "Another profile here is already called "+taken.DisplayName+". Rename it, then restore.")), nil
	case err != nil:
		return nil, err
	}
	if confirm {
		slog.InfoContext(ctx, "backup restored", "profiles", len(p.Profiles), "made by", p.Manifest.AppVersion)
	}
	out := RestoreBackup200JSONResponse{
		Restored: confirm, AppVersion: p.Manifest.AppVersion, CreatedAt: p.Manifest.CreatedAt,
		SchemaVersion: p.Manifest.SchemaVersion, Profiles: make([]RestoreProfile, 0, len(p.Profiles)),
	}
	for _, rp := range p.Profiles {
		r := RestoreProfile{Id: ProfileId(rp.ID), DisplayName: rp.DisplayName, Pokemon: rp.Pokemon, Replaces: rp.Replaces}
		if rp.Replaces {
			current := rp.CurrentPokemon
			r.CurrentPokemon = &current
		}
		out.Profiles = append(out.Profiles, r)
	}
	return out, nil
}
