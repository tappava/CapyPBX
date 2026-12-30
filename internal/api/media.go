package api

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/events"
	"capypbx/internal/media"
	"capypbx/internal/prompts"
	"capypbx/internal/store"
	"capypbx/internal/tts"
)

// maxUpload limits uploaded audio files.
const maxUpload = 60 << 20

// PromptFields describes a prompt.
type PromptFields struct {
	Name  string `json:"name" minLength:"1" maxLength:"100" example:"Main menu greeting"`
	Usage string `json:"usage,omitempty" required:"false" maxLength:"200" doc:"What the prompt is meant for"`
}

type PromptListOut struct{ Body []store.Prompt }
type PromptOut struct{ Body store.Prompt }
type PromptCreateIn struct{ Body PromptFields }
type PromptUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body PromptFields
}

// PromptLangPath is {id}/{lang}.
type PromptLangPath struct {
	ID   int64  `path:"id" minimum:"1"`
	Lang string `path:"lang" enum:"de,en"`
}

// PromptUploadIn: WAV or MP3 as raw data.
type PromptUploadIn struct {
	ID      int64  `path:"id" minimum:"1"`
	Lang    string `path:"lang" enum:"de,en"`
	RawBody []byte `contentType:"application/octet-stream" doc:"WAV or MP3 file"`
}

// PromptTTSIn creates the prompt from text.
type PromptTTSIn struct {
	ID   int64  `path:"id" minimum:"1"`
	Lang string `path:"lang" enum:"de,en"`
	Body struct {
		Text string `json:"text" minLength:"1" maxLength:"2000" example:"Welcome to Example Ltd."`
	}
}

// AudioOut is a WAV file.
type AudioOut struct {
	ContentType        string `header:"Content-Type"`
	ContentDisposition string `header:"Content-Disposition"`
	Body               []byte
}

func wavOut(name string, b []byte) *AudioOut {
	return &AudioOut{ContentType: "audio/wav", ContentDisposition: `inline; filename="` + name + `.wav"`, Body: b}
}

// MediaInfo describes the media features.
type MediaInfo struct {
	TTSAvailable   bool              `json:"tts_available" doc:"Text-to-speech is available on this machine"`
	Languages      []string          `json:"languages"`
	SystemPrompts  []SystemPrompt    `json:"system_prompts"`
	HoldPlaylistID *int64            `json:"hold_playlist_id,omitempty" doc:"Music on hold (empty = built-in music)"`
	FeatureCodes   map[string]string `json:"feature_codes"`
}

// SystemPrompt is a built-in prompt.
type SystemPrompt struct {
	Key string `json:"key"`
	DE  string `json:"de"`
	EN  string `json:"en"`
}

type MediaInfoOut struct{ Body MediaInfo }

// MediaSettingsIn changes the music on hold.
type MediaSettingsIn struct {
	Body struct {
		HoldPlaylistID *int64 `json:"hold_playlist_id,omitempty" required:"false" doc:"empty or 0 = built-in music"`
	}
}

// PlaylistFields describes a hold music playlist.
type PlaylistFields struct {
	Name              string  `json:"name" minLength:"1" maxLength:"100"`
	Shuffle           bool    `json:"shuffle" required:"false"`
	InterjectPromptID *int64  `json:"interject_prompt_id,omitempty" required:"false" doc:"Interjection prompt"`
	InterjectSeconds  int     `json:"interject_seconds,omitempty" required:"false" minimum:"10" maximum:"3600" default:"60"`
	Items             []int64 `json:"items,omitempty" required:"false" doc:"Order of the tracks (IDs); missing ones are deleted. Omit = unchanged"`
}

type PlaylistListOut struct{ Body []store.Playlist }
type PlaylistOut struct{ Body store.Playlist }
type PlaylistCreateIn struct{ Body PlaylistFields }
type PlaylistUpdateIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body PlaylistFields
}

// PlaylistUploadIn appends a track.
type PlaylistUploadIn struct {
	ID      int64  `path:"id" minimum:"1"`
	Name    string `query:"name" maxLength:"200" doc:"Track name (e.g. file name)"`
	RawBody []byte `contentType:"application/octet-stream" doc:"WAV or MP3 file"`
}

type PlaylistItemPath struct {
	ID     int64 `path:"id" minimum:"1"`
	ItemID int64 `path:"item" minimum:"1"`
}

type PlaylistItemOut struct{ Body store.PlaylistItem }

func (a *API) decodeAudio(ctx context.Context, raw []byte) (media.Audio, error) {
	audio, err := media.Decode(raw)
	if err != nil || len(audio) == 0 {
		return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_audio")
	}
	return audio, nil
}

func (a *API) promptChanged(id int64) {
	a.Bus.Publish(events.PromptChanged, map[string]any{"id": id})
}

func (a *API) registerMedia() {
	const tag = "Prompts and music"
	huma.Register(a.huma, op(http.MethodGet, "/media/info", "media-info", "System prompts, feature codes, text-to-speech", tag, "read"),
		func(ctx context.Context, _ *struct{}) (*MediaInfoOut, error) {
			info := MediaInfo{TTSAvailable: tts.Available(), Languages: prompts.Languages, SystemPrompts: []SystemPrompt{},
				FeatureCodes: map[string]string{}}
			if codes, err := a.Store.FeatureCodes(ctx); err == nil {
				for f, c := range store.FeatureCodeMap(codes) {
					info.FeatureCodes[c] = f
				}
			}
			for _, t := range prompts.Texts {
				info.SystemPrompts = append(info.SystemPrompts, SystemPrompt{t.Key, t.DE, t.EN})
			}
			if v, _ := a.Store.GetSetting(ctx, "media.hold_playlist_id", ""); v != "" {
				if id, err := strconv.ParseInt(v, 10, 64); err == nil {
					info.HoldPlaylistID = &id
				}
			}
			return &MediaInfoOut{Body: info}, nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/media/settings", "media-settings", "Choose music on hold", tag, "admin"),
		func(ctx context.Context, in *MediaSettingsIn) (*Empty, error) {
			v := ""
			if id := in.Body.HoldPlaylistID; id != nil && *id != 0 {
				if _, err := a.Store.GetPlaylist(ctx, *id); err != nil {
					return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_reference")
				}
				v = strconv.FormatInt(*id, 10)
			}
			if err := a.Store.SetSetting(ctx, "media.hold_playlist_id", v); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "media_settings", "", "hold_playlist_id="+v)
			return &Empty{}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/media/system-prompts/{lang}/{key}", "get-system-prompt", "Listen to a built-in prompt (WAV)", tag, "read"),
		func(ctx context.Context, in *struct {
			Lang string `path:"lang" enum:"de,en"`
			Key  string `path:"key"`
		}) (*AudioOut, error) {
			au := prompts.System(in.Lang, in.Key)
			if au == nil {
				return nil, a.errorf(ctx, http.StatusNotFound, "api.error.prompt_not_found")
			}
			return wavOut(in.Key, media.EncodeWAV(au)), nil
		})

	// --- prompts ---
	huma.Register(a.huma, op(http.MethodGet, "/prompts", "list-prompts", "Prompts with files per language", tag, "read"),
		func(ctx context.Context, _ *struct{}) (*PromptListOut, error) {
			list, err := a.Store.ListPrompts(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &PromptListOut{Body: list}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/prompts/{id}", "get-prompt", "Get a prompt", tag, "read"),
		func(ctx context.Context, in *IDPath) (*PromptOut, error) {
			p, err := a.Store.GetPrompt(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.prompt_not_found")
			}
			return &PromptOut{Body: p}, nil
		})
	pc := op(http.MethodPost, "/prompts", "create-prompt", "Create prompt", tag, "admin")
	pc.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, pc, func(ctx context.Context, in *PromptCreateIn) (*PromptOut, error) {
		p := store.Prompt{Name: strings.TrimSpace(in.Body.Name), Usage: strings.TrimSpace(in.Body.Usage)}
		if err := a.Store.SavePrompt(ctx, &p); err != nil {
			return nil, a.storeErr(ctx, err, "")
		}
		a.audit(ctx, "create", "prompt", strconv.FormatInt(p.ID, 10), p.Name)
		a.promptChanged(p.ID)
		return &PromptOut{Body: p}, nil
	})
	huma.Register(a.huma, op(http.MethodPut, "/prompts/{id}", "update-prompt", "Rename prompt", tag, "admin"),
		func(ctx context.Context, in *PromptUpdateIn) (*PromptOut, error) {
			p := store.Prompt{ID: in.ID, Name: strings.TrimSpace(in.Body.Name), Usage: strings.TrimSpace(in.Body.Usage)}
			if err := a.Store.SavePrompt(ctx, &p); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.prompt_not_found")
			}
			a.audit(ctx, "update", "prompt", strconv.FormatInt(p.ID, 10), p.Name)
			a.promptChanged(p.ID)
			p, _ = a.Store.GetPrompt(ctx, in.ID)
			return &PromptOut{Body: p}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/prompts/{id}", "delete-prompt", "Delete prompt", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if used, err := a.Store.PromptUsedBy(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "")
			} else if used != "" {
				_, name, _ := strings.Cut(used, ":")
				return nil, a.errorf(ctx, http.StatusConflict, "api.error.in_use", "name", name)
			}
			if err := a.Store.DeletePrompt(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.prompt_not_found")
			}
			a.audit(ctx, "delete", "prompt", strconv.FormatInt(in.ID, 10), "")
			a.promptChanged(in.ID)
			return &Empty{}, nil
		})
	up := op(http.MethodPut, "/prompts/{id}/files/{lang}", "upload-prompt-file", "Upload prompt (WAV or MP3)", tag, "admin")
	up.MaxBodyBytes = maxUpload
	up.Description += " The file is converted to 16 kHz mono."
	huma.Register(a.huma, up, func(ctx context.Context, in *PromptUploadIn) (*PromptOut, error) {
		au, err := a.decodeAudio(ctx, in.RawBody)
		if err != nil {
			return nil, err
		}
		if err := a.Store.PutPromptAudio(ctx, in.ID, in.Lang, store.SourceUpload, "", int(au.Duration().Milliseconds()), media.EncodeWAV(au)); err != nil {
			return nil, a.storeErr(ctx, err, "api.error.prompt_not_found")
		}
		a.audit(ctx, "upload", "prompt", strconv.FormatInt(in.ID, 10), in.Lang)
		a.promptChanged(in.ID)
		p, _ := a.Store.GetPrompt(ctx, in.ID)
		return &PromptOut{Body: p}, nil
	})
	huma.Register(a.huma, op(http.MethodPost, "/prompts/{id}/files/{lang}/tts", "tts-prompt-file", "Generate prompt from text", tag, "admin"),
		func(ctx context.Context, in *PromptTTSIn) (*PromptOut, error) {
			if _, err := a.Store.GetPrompt(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.prompt_not_found")
			}
			text := strings.TrimSpace(in.Body.Text)
			au, err := tts.Synthesize(ctx, text, in.Lang)
			if err != nil {
				a.Log.Warn("text-to-speech", "err", err)
				return nil, a.errorf(ctx, http.StatusServiceUnavailable, "api.error.tts_unavailable")
			}
			if err := a.Store.PutPromptAudio(ctx, in.ID, in.Lang, store.SourceTTS, text, int(au.Duration().Milliseconds()), media.EncodeWAV(au)); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.prompt_not_found")
			}
			a.audit(ctx, "tts", "prompt", strconv.FormatInt(in.ID, 10), in.Lang)
			a.promptChanged(in.ID)
			p, _ := a.Store.GetPrompt(ctx, in.ID)
			return &PromptOut{Body: p}, nil
		})
	huma.Register(a.huma, op(http.MethodGet, "/prompts/{id}/files/{lang}", "get-prompt-file", "Listen to prompt (WAV)", tag, "read"),
		func(ctx context.Context, in *PromptLangPath) (*AudioOut, error) {
			b, err := a.Store.PromptAudio(ctx, in.ID, in.Lang)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.prompt_not_found")
			}
			return wavOut("prompt-"+strconv.FormatInt(in.ID, 10)+"-"+in.Lang, b), nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/prompts/{id}/files/{lang}", "delete-prompt-file", "Remove a prompt's language file", tag, "admin"),
		func(ctx context.Context, in *PromptLangPath) (*Empty, error) {
			if err := a.Store.DeletePromptAudio(ctx, in.ID, in.Lang); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.prompt_not_found")
			}
			a.audit(ctx, "delete", "prompt_file", strconv.FormatInt(in.ID, 10), in.Lang)
			a.promptChanged(in.ID)
			return &Empty{}, nil
		})

	// --- hold music ---
	huma.Register(a.huma, op(http.MethodGet, "/playlists", "list-playlists", "Playlists", tag, "read"),
		func(ctx context.Context, _ *struct{}) (*PlaylistListOut, error) {
			list, err := a.Store.ListPlaylists(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &PlaylistListOut{Body: list}, nil
		})
	plFrom := func(ctx context.Context, id int64, f PlaylistFields) (store.Playlist, error) {
		p := store.Playlist{ID: id, Name: strings.TrimSpace(f.Name), Shuffle: f.Shuffle, InterjectPromptID: f.InterjectPromptID, InterjectSeconds: f.InterjectSeconds}
		if p.InterjectSeconds == 0 {
			p.InterjectSeconds = 60
		}
		if p.InterjectPromptID != nil && *p.InterjectPromptID != 0 {
			if _, err := a.Store.GetPrompt(ctx, *p.InterjectPromptID); err != nil {
				return p, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_reference")
			}
		}
		for _, it := range f.Items {
			p.Items = append(p.Items, store.PlaylistItem{ID: it})
		}
		return p, nil
	}
	plc := op(http.MethodPost, "/playlists", "create-playlist", "Create playlist", tag, "admin")
	plc.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, plc, func(ctx context.Context, in *PlaylistCreateIn) (*PlaylistOut, error) {
		p, err := plFrom(ctx, 0, in.Body)
		if err != nil {
			return nil, err
		}
		if err := a.Store.SavePlaylist(ctx, &p, false); err != nil {
			return nil, a.storeErr(ctx, err, "")
		}
		a.audit(ctx, "create", "playlist", strconv.FormatInt(p.ID, 10), p.Name)
		p, _ = a.Store.GetPlaylist(ctx, p.ID)
		return &PlaylistOut{Body: p}, nil
	})
	huma.Register(a.huma, op(http.MethodPut, "/playlists/{id}", "update-playlist", "Update playlist", tag, "admin"),
		func(ctx context.Context, in *PlaylistUpdateIn) (*PlaylistOut, error) {
			p, err := plFrom(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SavePlaylist(ctx, &p, in.Body.Items != nil); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.playlist_not_found")
			}
			a.audit(ctx, "update", "playlist", strconv.FormatInt(p.ID, 10), p.Name)
			p, _ = a.Store.GetPlaylist(ctx, p.ID)
			return &PlaylistOut{Body: p}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/playlists/{id}", "delete-playlist", "Delete playlist", tag, "admin"),
		func(ctx context.Context, in *IDPath) (*Empty, error) {
			if err := a.Store.DeletePlaylist(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.playlist_not_found")
			}
			if v, _ := a.Store.GetSetting(ctx, "media.hold_playlist_id", ""); v == strconv.FormatInt(in.ID, 10) {
				_ = a.Store.SetSetting(ctx, "media.hold_playlist_id", "")
			}
			a.audit(ctx, "delete", "playlist", strconv.FormatInt(in.ID, 10), "")
			return &Empty{}, nil
		})
	pu := op(http.MethodPost, "/playlists/{id}/items", "add-playlist-item", "Upload track (WAV or MP3)", tag, "admin")
	pu.MaxBodyBytes = maxUpload
	pu.DefaultStatus = http.StatusCreated
	huma.Register(a.huma, pu, func(ctx context.Context, in *PlaylistUploadIn) (*PlaylistItemOut, error) {
		if _, err := a.Store.GetPlaylist(ctx, in.ID); err != nil {
			return nil, a.storeErr(ctx, err, "api.error.playlist_not_found")
		}
		au, err := a.decodeAudio(ctx, in.RawBody)
		if err != nil {
			return nil, err
		}
		name := strings.TrimSpace(in.Name)
		if name == "" {
			name = "Titel"
		}
		it, err := a.Store.AddPlaylistItem(ctx, in.ID, name, int(au.Duration().Milliseconds()), media.EncodeWAV(au))
		if err != nil {
			return nil, a.storeErr(ctx, err, "")
		}
		a.audit(ctx, "upload", "playlist", strconv.FormatInt(in.ID, 10), name)
		return &PlaylistItemOut{Body: it}, nil
	})
	huma.Register(a.huma, op(http.MethodGet, "/playlists/{id}/items/{item}", "get-playlist-item", "Listen to track (WAV)", tag, "read"),
		func(ctx context.Context, in *PlaylistItemPath) (*AudioOut, error) {
			b, err := a.Store.PlaylistItemAudio(ctx, in.ID, in.ItemID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.playlist_not_found")
			}
			return wavOut("titel-"+strconv.FormatInt(in.ItemID, 10), b), nil
		})
}
