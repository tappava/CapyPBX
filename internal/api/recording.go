package api

import (
	"context"
	"io"
	"net/http"
	"os"
	"strconv"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/store"
)

type RecordingSettingsOut struct{ Body store.RecordingSettings }
type RecordingSettingsIn struct{ Body store.RecordingSettings }

func (a *API) registerRecording() {
	const tag = "Call recording"
	huma.Register(a.huma, op(http.MethodGet, "/recording/settings", "get-recording-settings", "Call recording settings", tag, "admin"),
		func(ctx context.Context, _ *struct{}) (*RecordingSettingsOut, error) {
			r, err := a.Store.RecordingSettings(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &RecordingSettingsOut{Body: r}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/recording/settings", "set-recording-settings", "Change call recording settings", tag, "admin"),
		func(ctx context.Context, in *RecordingSettingsIn) (*RecordingSettingsOut, error) {
			r := in.Body
			if err := a.Store.SetRecordingSettings(ctx, r); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "recording", "", "mode="+r.Mode+" on_demand="+strconv.FormatBool(r.OnDemand)+" retention_days="+strconv.Itoa(r.RetentionDays))
			if a.SIP != nil {
				go a.SIP.PurgeRecordings(context.WithoutCancel(ctx))
			}
			return &RecordingSettingsOut{Body: r}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/call-records/{id}/recording", "get-call-recording", "Listen to a call recording (stereo WAV: caller left, called party right)", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*huma.StreamResponse, error) {
			f, name, err := a.openRecording(ctx, in.ID)
			if err != nil {
				return nil, err
			}
			a.audit(ctx, "play", "recording", strconv.FormatInt(in.ID, 10), "")
			return &huma.StreamResponse{Body: func(hc huma.Context) {
				defer f.Close()
				hc.SetHeader("Content-Type", "audio/wav")
				hc.SetHeader("Content-Disposition", `inline; filename="`+name+`"`)
				if st, err := f.Stat(); err == nil {
					hc.SetHeader("Content-Length", strconv.FormatInt(st.Size(), 10))
				}
				_, _ = io.Copy(hc.BodyWriter(), f)
			}}, nil
		})

	huma.Register(a.huma, op(http.MethodDelete, "/call-records/{id}/recording", "delete-call-recording", "Delete a call recording", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			r, err := a.Store.GetCallRecording(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.recording_not_found")
			}
			if a.SIP != nil {
				if p, ok := a.SIP.RecordingPath(r.Path); ok {
					if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
						return nil, a.storeErr(ctx, err, "")
					}
				}
			}
			if err := a.Store.ClearCallRecording(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "delete", "recording", strconv.FormatInt(in.ID, 10), r.FromNumber+">"+r.ToNumber)
			return &Empty{}, nil
		})
}

// openRecording opens the file of a call record's recording.
func (a *API) openRecording(ctx context.Context, id int64) (*os.File, string, error) {
	r, err := a.Store.GetCallRecording(ctx, id)
	if err != nil {
		return nil, "", a.storeErr(ctx, err, "api.error.recording_not_found")
	}
	if a.SIP == nil {
		return nil, "", a.errorf(ctx, http.StatusNotFound, "api.error.recording_not_found")
	}
	p, ok := a.SIP.RecordingPath(r.Path)
	if !ok {
		return nil, "", a.errorf(ctx, http.StatusNotFound, "api.error.recording_not_found")
	}
	f, err := os.Open(p)
	if err != nil {
		return nil, "", a.errorf(ctx, http.StatusNotFound, "api.error.recording_not_found")
	}
	name := "recording-" + r.StartedAt.Local().Format("2006-01-02-1504") + "-" + r.FromNumber + "-" + r.ToNumber + ".wav"
	return f, sanitizeFileName(name), nil
}

func sanitizeFileName(n string) string {
	b := []byte(n)
	for i, c := range b {
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_' || c == '.' || c == '+') {
			b[i] = '_'
		}
	}
	return string(b)
}
