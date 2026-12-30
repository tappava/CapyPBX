package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/netip"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/events"
	"capypbx/internal/provision"
	"capypbx/internal/security"
	"capypbx/internal/store"
)

const maxFirmware = 256 << 20

var macRE = regexp.MustCompile(`^[0-9a-f]{12}$`)

// provHost is the address phones reach the PBX at, derived from the
// address the browser used (loopback and names fall back to the LAN address).
func (a *API) provHost(ctx context.Context) string {
	h, _ := ctx.Value(keyHost).(string)
	if hh, _, err := net.SplitHostPort(h); err == nil {
		h = hh
	}
	h = strings.Trim(h, "[]")
	if ip, err := netip.ParseAddr(h); err == nil && !ip.IsLoopback() && !ip.IsUnspecified() {
		return h
	}
	return a.SIP.LANAddress()
}

// DeviceFields are the editable fields of a phone.
type DeviceFields struct {
	MAC         *string `json:"mac,omitempty" example:"805ec0123456" doc:"MAC address (any notation); required on create"`
	Model       *string `json:"model,omitempty" maxLength:"32" example:"T46U"`
	Label       *string `json:"label,omitempty" maxLength:"100" example:"Reception"`
	ExtensionID *int64  `json:"extension_id,omitempty" minimum:"0" doc:"Assigned extension, 0 = none"`
	TemplateID  *int64  `json:"template_id,omitempty" minimum:"0" doc:"Assigned named configuration template, 0 = none"`
}

// ProvisioningInfo is the provisioning setup.
type ProvisioningInfo struct {
	provision.Options
	URL           string `json:"url" readOnly:"true" doc:"Provisioning URL for DHCP option 66 or the phone's auto-provisioning page"`
	Token         string `json:"token" readOnly:"true"`
	AdminPassword string `json:"admin_password" readOnly:"true" doc:"Password of the admin account on provisioned phones"`
}

// ModelOut is a phone model with its firmware and extra configuration.
type ModelOut struct {
	provision.Model
	Firmware *store.Firmware `json:"firmware,omitempty"`
	Extra    string          `json:"extra" doc:"Additional configuration lines (key = value) appended to the generated file"`
	Devices  int             `json:"devices" doc:"Number of known phones of this model"`
}

type ModelPath struct {
	Model string `path:"model" pattern:"^[A-Za-z0-9*_.-]{1,32}$" doc:"Model name, * = all models"`
}

// BLFOut lists the keys of an extension.
type BLFOut struct {
	Body []store.BLFKey
}

type BLFIn struct {
	ID   int64 `path:"id" minimum:"1"`
	Body []store.BLFKey
}

func (a *API) deviceList(ctx context.Context) ([]Device, error) {
	devs, err := a.Store.ListDevices(ctx)
	if err != nil {
		return nil, a.storeErr(ctx, err, "")
	}
	nums := map[int64]string{}
	if exts, err := a.Store.ListExtensions(ctx); err == nil {
		for _, e := range exts {
			nums[e.ID] = e.Number
		}
	}
	out := []Device{}
	for _, d := range devs {
		o := deviceOut(d)
		if d.ExtensionID != nil {
			o.Extension = nums[*d.ExtensionID]
		}
		out = append(out, o)
	}
	return out, nil
}

func (a *API) deviceOne(ctx context.Context, d store.Device) Device {
	o := deviceOut(d)
	if d.ExtensionID != nil {
		if e, err := a.Store.GetExtension(ctx, *d.ExtensionID); err == nil {
			o.Extension = e.Number
		}
	}
	return o
}

// checkSync sends check-sync to a phone; it needs a registration.
func (a *API) checkSync(ctx context.Context, d store.Device, reboot bool) (int, error) {
	if d.ExtensionID == nil {
		return 0, a.errorf(ctx, http.StatusConflict, "api.error.device_not_registered")
	}
	e, err := a.Store.GetExtension(ctx, *d.ExtensionID)
	if err != nil {
		return 0, a.storeErr(ctx, err, "api.error.extension_not_found")
	}
	ip := d.LastIP
	if ip == "" {
		ip = d.ProvisionIP
	}
	n := a.SIP.CheckSync(ctx, e.Number, security.HostOnly(ip), reboot)
	if n == 0 {
		return 0, a.errorf(ctx, http.StatusConflict, "api.error.device_not_registered")
	}
	return n, nil
}

// resyncExtension tells the phones of an extension to reload their configuration.
func (a *API) resyncExtension(ctx context.Context, extID int64) {
	if e, err := a.Store.GetExtension(ctx, extID); err == nil {
		go a.SIP.CheckSync(context.WithoutCancel(ctx), e.Number, "", false)
	}
}

// checkKeys validates and normalizes programmable keys.
func (a *API) checkKeys(ctx context.Context, keys []store.BLFKey) error {
	seen := map[int]bool{}
	for i, k := range keys {
		if seen[k.Position] {
			return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.blf_duplicate_position", "position", k.Position)
		}
		seen[k.Position] = true
		keys[i].Value = strings.TrimSpace(k.Value)
		keys[i].Label = strings.TrimSpace(k.Label)
		switch k.Type {
		case store.KeyBLF:
			if _, err := a.Store.GetExtensionByNumber(ctx, keys[i].Value); err != nil {
				// a conference room lights up while anyone is in it
				if _, err := a.Store.GetConferenceRoomByNumber(ctx, keys[i].Value); err != nil {
					return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.target_not_found", "target", k.Value)
				}
			}
		case store.KeyPark:
			if p, err := a.Store.GetParkSettings(ctx); err != nil || !p.Owns(keys[i].Value) || keys[i].Value == p.Number {
				return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.park_slot_invalid", "target", k.Value)
			}
		case store.KeySpeedDial, store.KeyForward:
			keys[i].Value = strings.NewReplacer(" ", "", "-", "", "/", "", "(", "", ")", "").Replace(keys[i].Value)
			if !forwardRE.MatchString(keys[i].Value) {
				return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.number_required")
			}
		default:
			keys[i].Value = ""
		}
	}
	return nil
}

// lineKeysOf returns the number of programmable keys of the largest model
// among the phones of an extension (0 = no phone of a known size).
func (a *API) lineKeysOf(ctx context.Context, extID int64) int {
	n := 0
	devs, _ := a.Store.DevicesOf(ctx, extID)
	for _, d := range devs {
		if d.Model != "" {
			n = max(n, provision.ModelInfo(d.Model).LineKeys)
		}
	}
	return n
}

// InheritedKeys are the keys an extension gets from its template.
type InheritedKeys struct {
	TemplateID   int64          `json:"template_id" doc:"Template of the extension, 0 = none"`
	TemplateName string         `json:"template_name"`
	Model        string         `json:"model" doc:"Model the template is laid out for"`
	LineKeys     int            `json:"line_keys" doc:"Number of keys of the largest phone of the extension (0 = unknown)"`
	Keys         []store.BLFKey `json:"keys"`
}

func (a *API) registerProvisioning() {
	huma.Register(a.huma, op(http.MethodGet, "/devices", "list-devices", "Phones", "Devices", "read"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body []Device }, error) {
			l, err := a.deviceList(ctx)
			if err != nil {
				return nil, err
			}
			return &struct{ Body []Device }{Body: l}, nil
		})

	save := func(ctx context.Context, d *store.Device, f DeviceFields) error {
		if f.MAC != nil {
			mac := store.NormalizeMAC(*f.MAC)
			if !macRE.MatchString(mac) {
				return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_mac")
			}
			d.MAC = mac
		}
		if f.Model != nil {
			d.Model = strings.TrimSpace(*f.Model)
		}
		if f.Label != nil {
			d.Label = strings.TrimSpace(*f.Label)
		}
		if f.ExtensionID != nil {
			if *f.ExtensionID == 0 {
				d.ExtensionID = nil
			} else {
				if _, err := a.Store.GetExtension(ctx, *f.ExtensionID); err != nil {
					return a.storeErr(ctx, err, "api.error.extension_not_found")
				}
				id := *f.ExtensionID
				d.ExtensionID = &id
			}
		}
		if f.TemplateID != nil {
			if *f.TemplateID == 0 {
				d.TemplateID = nil
			} else {
				if _, err := a.Store.GetTemplate(ctx, *f.TemplateID); err != nil {
					return a.storeErr(ctx, err, "api.error.template_not_found")
				}
				id := *f.TemplateID
				d.TemplateID = &id
			}
		}
		if d.MAC == "" {
			return a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.invalid_mac")
		}
		if err := a.Store.SaveDevice(ctx, d); err != nil {
			return a.storeErr(ctx, err, "api.error.device_not_found")
		}
		return nil
	}

	huma.Register(a.huma, op(http.MethodPost, "/devices", "create-device", "Register a phone by MAC address in advance", "Devices", "admin"),
		func(ctx context.Context, in *struct{ Body DeviceFields }) (*struct{ Body Device }, error) {
			var d store.Device
			if err := save(ctx, &d, in.Body); err != nil {
				return nil, err
			}
			a.audit(ctx, "create", "device", d.MAC, d.Model)
			out := a.deviceOne(ctx, d)
			a.Bus.Publish(events.DeviceChanged, out)
			return &struct{ Body Device }{Body: out}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/devices/{id}", "update-device", "Change a phone (assign an extension)", "Devices", "admin"),
		func(ctx context.Context, in *struct {
			ID   int64 `path:"id" minimum:"1"`
			Body DeviceFields
		}) (*struct{ Body Device }, error) {
			d, err := a.Store.GetDevice(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.device_not_found")
			}
			old := d.ExtensionID
			if err := save(ctx, &d, in.Body); err != nil {
				return nil, err
			}
			details := ""
			if in.Body.TemplateID != nil && in.Body.ExtensionID == nil && d.ExtensionID != nil {
				a.resyncExtension(ctx, *d.ExtensionID)
			}
			if in.Body.ExtensionID != nil {
				details = "extension_id=" + strconv.FormatInt(*in.Body.ExtensionID, 10)
				// the phone of the old extension reloads its configuration and drops the account
				if old != nil && (d.ExtensionID == nil || *old != *d.ExtensionID) {
					if e, err := a.Store.GetExtension(ctx, *old); err == nil {
						ip := security.HostOnly(d.LastIP)
						go a.SIP.CheckSync(context.WithoutCancel(ctx), e.Number, ip, true)
					}
				}
			}
			a.audit(ctx, "update", "device", d.MAC, details)
			out := a.deviceOne(ctx, d)
			a.Bus.Publish(events.DeviceChanged, out)
			return &struct{ Body Device }{Body: out}, nil
		})

	huma.Register(a.huma, op(http.MethodDelete, "/devices/{id}", "delete-device", "Remove a phone", "Devices", "admin"),
		func(ctx context.Context, in *IDPath) (*struct{}, error) {
			d, err := a.Store.GetDevice(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.device_not_found")
			}
			if err := a.Store.DeleteDevice(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.device_not_found")
			}
			a.audit(ctx, "delete", "device", d.MAC, "")
			a.Bus.Publish(events.DeviceChanged, map[string]any{"id": d.ID, "deleted": true})
			return nil, nil
		})

	type syncOut struct {
		Body struct {
			Reached int `json:"reached" doc:"Number of phones that accepted the request"`
		}
	}
	for _, reboot := range []bool{false, true} {
		path, id, sum := "/devices/{id}/resync", "resync-device", "Reload the configuration on the phone"
		if reboot {
			path, id, sum = "/devices/{id}/reboot", "reboot-device", "Restart the phone"
		}
		huma.Register(a.huma, op(http.MethodPost, path, id, sum, "Devices", "admin"),
			func(ctx context.Context, in *IDPath) (*syncOut, error) {
				d, err := a.Store.GetDevice(ctx, in.ID)
				if err != nil {
					return nil, a.storeErr(ctx, err, "api.error.device_not_found")
				}
				n, err := a.checkSync(ctx, d, reboot)
				if err != nil {
					return nil, err
				}
				a.audit(ctx, strings.TrimPrefix(path, "/devices/{id}/"), "device", d.MAC, "")
				out := &syncOut{}
				out.Body.Reached = n
				return out, nil
			})
	}

	type extraIn struct {
		Extra string `json:"extra" maxLength:"65536" doc:"Lines in the form key = value; they override the generated values"`
	}
	huma.Register(a.huma, op(http.MethodGet, "/devices/{id}/extra", "get-device-extra", "Extra configuration lines of a single phone", "Devices", "admin"),
		func(ctx context.Context, in *IDPath) (*struct{ Body extraIn }, error) {
			d, err := a.Store.GetDevice(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.device_not_found")
			}
			x, _ := a.Store.ProvisionExtra(ctx, provision.DeviceTemplate(d.MAC))
			return &struct{ Body extraIn }{Body: extraIn{Extra: x}}, nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/devices/{id}/extra", "set-device-extra", "Set extra configuration lines for a single phone", "Devices", "admin"),
		func(ctx context.Context, in *struct {
			ID   int64 `path:"id" minimum:"1"`
			Body extraIn
		}) (*struct{}, error) {
			d, err := a.Store.GetDevice(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.device_not_found")
			}
			if err := a.Store.SetProvisionExtra(ctx, provision.DeviceTemplate(d.MAC), in.Body.Extra); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "provisioning_template", d.MAC, "")
			return nil, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/devices/{id}/config", "device-config", "Preview the configuration file of a phone", "Devices", "admin"),
		func(ctx context.Context, in *IDPath) (*struct {
			ContentType string `header:"Content-Type"`
			Body        []byte
		}, error) {
			d, err := a.Store.GetDevice(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.device_not_found")
			}
			cfg, err := a.Prov.ConfigFor(ctx, d, a.provHost(ctx))
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.device_not_found")
			}
			return &struct {
				ContentType string `header:"Content-Type"`
				Body        []byte
			}{ContentType: "text/plain; charset=utf-8", Body: []byte(cfg)}, nil
		})

	huma.Register(a.huma, op(http.MethodPost, "/devices/{id}/config/preview", "preview-device-config", "Preview the configuration file of a phone with unsaved extra lines", "Devices", "admin"),
		func(ctx context.Context, in *struct {
			ID   int64 `path:"id" minimum:"1"`
			Body provision.Draft
		}) (*struct {
			ContentType string `header:"Content-Type"`
			Body        []byte
		}, error) {
			d, err := a.Store.GetDevice(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.device_not_found")
			}
			cfg, err := a.Prov.ConfigFor(ctx, d, a.provHost(ctx), in.Body)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.device_not_found")
			}
			return &struct {
				ContentType string `header:"Content-Type"`
				Body        []byte
			}{ContentType: "text/plain; charset=utf-8", Body: []byte(cfg)}, nil
		})

	// --- provisioning settings ---

	info := func(ctx context.Context) ProvisioningInfo {
		return ProvisioningInfo{Options: a.Prov.Options(ctx), URL: a.Prov.URL(ctx, a.provHost(ctx)), Token: a.Prov.Token(ctx), AdminPassword: a.Prov.AdminPassword(ctx)}
	}
	huma.Register(a.huma, op(http.MethodGet, "/provisioning/settings", "get-provisioning", "Provisioning settings and URL", "Provisioning", "admin"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body ProvisioningInfo }, error) {
			return &struct{ Body ProvisioningInfo }{Body: info(ctx)}, nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/provisioning/settings", "set-provisioning", "Change the provisioning settings", "Provisioning", "admin"),
		func(ctx context.Context, in *struct{ Body provision.Options }) (*struct{ Body ProvisioningInfo }, error) {
			if err := a.Prov.SetOptions(ctx, in.Body); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "provisioning", "", "")
			return &struct{ Body ProvisioningInfo }{Body: info(ctx)}, nil
		})
	huma.Register(a.huma, op(http.MethodPost, "/provisioning/token", "new-provisioning-token", "Generate a new provisioning URL (phones must be pointed at it again)", "Provisioning", "admin"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body ProvisioningInfo }, error) {
			if err := a.Prov.NewToken(ctx); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "provisioning_token", "", "")
			return &struct{ Body ProvisioningInfo }{Body: info(ctx)}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/provisioning/models", "list-models", "Phone models with firmware and extra configuration", "Provisioning", "admin"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body []ModelOut }, error) {
			fws, err := a.Store.ListFirmware(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			devs, _ := a.Store.ListDevices(ctx)
			names := []string{}
			for _, m := range provision.Models {
				names = append(names, m.Name)
			}
			add := func(n string) {
				if n != "" && !slices.ContainsFunc(names, func(x string) bool { return strings.EqualFold(x, n) }) {
					names = append(names, n)
				}
			}
			for _, f := range fws {
				add(f.Model)
			}
			for _, d := range devs {
				add(d.Model)
			}
			sort.SliceStable(names[len(provision.Models):], func(i, j int) bool {
				return names[len(provision.Models)+i] < names[len(provision.Models)+j]
			})
			all, _ := a.Store.ProvisionExtra(ctx, "*")
			out := []ModelOut{{Model: provision.Model{Name: "*"}, Extra: all, Devices: len(devs)}}
			for _, n := range names {
				m := ModelOut{Model: provision.ModelInfo(n)}
				for i := range fws {
					if strings.EqualFold(fws[i].Model, n) {
						m.Firmware = &fws[i]
					}
				}
				m.Extra, _ = a.Store.ProvisionExtra(ctx, n)
				for _, d := range devs {
					if strings.EqualFold(d.Model, n) {
						m.Devices++
					}
				}
				out = append(out, m)
			}
			return &struct{ Body []ModelOut }{Body: out}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/provisioning/models/{model}/config", "set-model-config", "Set extra configuration lines for a model (* = all)", "Provisioning", "admin"),
		func(ctx context.Context, in *struct {
			ModelPath
			Body struct {
				Extra string `json:"extra" maxLength:"65536" doc:"Lines in the form key = value"`
			}
		}) (*struct{}, error) {
			if err := a.Store.SetProvisionExtra(ctx, in.Model, in.Body.Extra); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "provisioning_template", in.Model, "")
			return nil, nil
		})

	fw := op(http.MethodPut, "/provisioning/models/{model}/firmware", "upload-firmware", "Upload the firmware file for a model", "Provisioning", "admin")
	fw.MaxBodyBytes = maxFirmware
	huma.Register(a.huma, fw,
		func(ctx context.Context, in *struct {
			ModelPath
			FileName string `query:"file_name" maxLength:"200" example:"T46U-108.86.0.75.rom" doc:"Original file name (the version is read from it)"`
			RawBody  []byte `contentType:"application/octet-stream"`
		}) (*struct{ Body store.Firmware }, error) {
			if in.Model == "*" || len(in.RawBody) == 0 {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.firmware_invalid")
			}
			f, err := a.Prov.SaveFirmware(ctx, in.Model, in.FileName, in.RawBody)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "firmware", in.Model, f.FileName)
			return &struct{ Body store.Firmware }{Body: f}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/provisioning/models/{model}/firmware", "delete-firmware", "Remove the firmware of a model", "Provisioning", "admin"),
		func(ctx context.Context, in *ModelPath) (*struct{}, error) {
			if err := a.Prov.DeleteFirmware(ctx, in.Model); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.firmware_not_found")
			}
			a.audit(ctx, "delete", "firmware", in.Model, "")
			return nil, nil
		})

	// --- line keys (BLF) ---

	huma.Register(a.huma, op(http.MethodGet, "/extensions/{id}/blf-keys", "list-blf-keys", "Line keys of an extension's phone", "Provisioning", "read"),
		func(ctx context.Context, in *IDPath) (*BLFOut, error) {
			if _, err := a.Store.GetExtension(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.extension_not_found")
			}
			k, err := a.Store.ListBLFKeys(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			if k == nil {
				k = []store.BLFKey{}
			}
			return &BLFOut{Body: k}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/extensions/{id}/blf-keys", "set-blf-keys", "Set the line keys of an extension's phone", "Provisioning", "admin"),
		func(ctx context.Context, in *BLFIn) (*BLFOut, error) {
			e, err := a.Store.GetExtension(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.extension_not_found")
			}
			if err := a.checkKeys(ctx, in.Body); err != nil {
				return nil, err
			}
			if err := a.Store.SetBLFKeys(ctx, in.ID, in.Body); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "update", "blf_keys", e.Number, strconv.Itoa(len(in.Body)))
			a.resyncExtension(ctx, in.ID)
			k, _ := a.Store.ListBLFKeys(ctx, in.ID)
			if k == nil {
				k = []store.BLFKey{}
			}
			return &BLFOut{Body: k}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/extensions/{id}/inherited-keys", "inherited-blf-keys", "Keys an extension inherits from its template (its own keys override them)", "Provisioning", "read"),
		func(ctx context.Context, in *IDPath) (*struct{ Body InheritedKeys }, error) {
			e, err := a.Store.GetExtension(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.extension_not_found")
			}
			out := InheritedKeys{LineKeys: a.lineKeysOf(ctx, e.ID), Keys: []store.BLFKey{}}
			if e.TemplateID != nil {
				if t, err := a.Store.GetTemplate(ctx, *e.TemplateID); err == nil {
					out.TemplateID, out.TemplateName, out.Model, out.Keys = t.ID, t.Name, t.Model, t.Keys
				}
			}
			return &struct{ Body InheritedKeys }{Body: out}, nil
		})

	huma.Register(a.huma, op(http.MethodPost, "/extensions/{id}/blf-keys/from-groups", "suggest-blf-keys", "Suggest line keys from the members of the extension's groups (not saved)", "Provisioning", "read"),
		func(ctx context.Context, in *IDPath) (*BLFOut, error) {
			e, err := a.Store.GetExtension(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.extension_not_found")
			}
			ids, err := a.Store.GroupsOf(ctx, e.Number)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			keys := []store.BLFKey{{Position: 1, Type: store.KeyLine}}
			seen := map[string]bool{e.Number: true}
			for _, id := range ids {
				g, err := a.Store.GetGroup(ctx, id)
				if err != nil {
					continue
				}
				for _, m := range g.Members {
					if seen[m] {
						continue
					}
					seen[m] = true
					label := m
					if x, err := a.Store.GetExtensionByNumber(ctx, m); err == nil {
						label = x.Name
					}
					keys = append(keys, store.BLFKey{Position: len(keys) + 1, Type: store.KeyBLF, Value: m, Label: label})
				}
			}
			return &BLFOut{Body: keys}, nil
		})

	// --- named configuration templates ---

	type tplFields struct {
		Name        string         `json:"name" minLength:"1" maxLength:"100" example:"Reception"`
		Description string         `json:"description,omitempty" maxLength:"500"`
		Model       string         `json:"model,omitempty" required:"false" maxLength:"32" example:"T46U" doc:"Model the key layout is drawn for"`
		Extra       string         `json:"extra,omitempty" required:"false" maxLength:"65536" doc:"Lines in the form key = value; they override the model template"`
		Keys        []store.BLFKey `json:"keys,omitempty" required:"false" maxItems:"100" doc:"Programmable keys; omitted = keep the stored keys"`
	}
	tplFrom := func(ctx context.Context, id int64, f tplFields) (store.ConfigTemplate, error) {
		t := store.ConfigTemplate{ID: id, Name: strings.TrimSpace(f.Name), Description: f.Description, Model: strings.TrimSpace(f.Model), Extra: f.Extra, Keys: f.Keys}
		if t.Keys != nil {
			if err := a.checkKeys(ctx, t.Keys); err != nil {
				return t, err
			}
		}
		return t, nil
	}
	type tplOut struct{ Body store.ConfigTemplate }
	tplUsers := func(ctx context.Context, id int64) []int64 {
		var out []int64
		devs, _ := a.Store.ListDevices(ctx)
		for _, d := range devs {
			if d.TemplateID != nil && *d.TemplateID == id && d.ExtensionID != nil && !slices.Contains(out, *d.ExtensionID) {
				out = append(out, *d.ExtensionID)
			}
		}
		exts, _ := a.Store.ListExtensions(ctx)
		for _, e := range exts {
			if e.TemplateID != nil && *e.TemplateID == id && !slices.Contains(out, e.ID) {
				out = append(out, e.ID)
			}
		}
		return out
	}
	tplChanged := func(ctx context.Context, id int64) {
		for _, e := range tplUsers(ctx, id) {
			a.resyncExtension(ctx, e)
		}
	}

	huma.Register(a.huma, op(http.MethodGet, "/provisioning/templates", "list-templates", "Named configuration templates", "Provisioning", "admin"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body []store.ConfigTemplate }, error) {
			l, err := a.Store.ListTemplates(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			return &struct{ Body []store.ConfigTemplate }{Body: l}, nil
		})
	huma.Register(a.huma, op(http.MethodPost, "/provisioning/templates", "create-template", "Create a named configuration template", "Provisioning", "admin"),
		func(ctx context.Context, in *struct{ Body tplFields }) (*tplOut, error) {
			t, err := tplFrom(ctx, 0, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SaveTemplate(ctx, &t); err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "create", "config_template", t.Name, "")
			t, _ = a.Store.GetTemplate(ctx, t.ID)
			return &tplOut{Body: t}, nil
		})
	huma.Register(a.huma, op(http.MethodPut, "/provisioning/templates/{id}", "update-template", "Change a named configuration template", "Provisioning", "admin"),
		func(ctx context.Context, in *struct {
			ID   int64 `path:"id" minimum:"1"`
			Body tplFields
		}) (*tplOut, error) {
			t, err := tplFrom(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SaveTemplate(ctx, &t); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.template_not_found")
			}
			a.audit(ctx, "update", "config_template", t.Name, "")
			tplChanged(ctx, t.ID)
			t, _ = a.Store.GetTemplate(ctx, t.ID)
			return &tplOut{Body: t}, nil
		})
	huma.Register(a.huma, op(http.MethodPost, "/provisioning/templates/{id}/copy", "copy-template", "Copy a named configuration template", "Provisioning", "admin"),
		func(ctx context.Context, in *struct {
			ID   int64 `path:"id" minimum:"1"`
			Body struct {
				Name string `json:"name,omitempty" maxLength:"100" doc:"Name of the copy; empty = original name with a suffix"`
			}
		}) (*tplOut, error) {
			src, err := a.Store.GetTemplate(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.template_not_found")
			}
			t := store.ConfigTemplate{Name: strings.TrimSpace(in.Body.Name), Description: src.Description, Model: src.Model, Extra: src.Extra, Keys: src.Keys}
			if t.Keys == nil {
				t.Keys = []store.BLFKey{}
			}
			base := t.Name
			if base == "" {
				base = src.Name + " " + a.I18n.T(lang(ctx), "prov.copy_suffix")
			}
			for i := 1; ; i++ {
				t.Name = base
				if i > 1 {
					t.Name = base + " " + strconv.Itoa(i)
				}
				err = a.Store.SaveTemplate(ctx, &t)
				if err == nil || in.Body.Name != "" || !errors.Is(err, store.ErrConflict) || i > 50 {
					break
				}
				t.ID = 0
			}
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			a.audit(ctx, "create", "config_template", t.Name, "copy of "+src.Name)
			t, _ = a.Store.GetTemplate(ctx, t.ID)
			return &tplOut{Body: t}, nil
		})
	huma.Register(a.huma, op(http.MethodDelete, "/provisioning/templates/{id}", "delete-template", "Delete a named configuration template (its phones keep working without it)", "Provisioning", "admin"),
		func(ctx context.Context, in *IDPath) (*struct{}, error) {
			t, err := a.Store.GetTemplate(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.template_not_found")
			}
			users := tplUsers(ctx, t.ID)
			if err := a.Store.DeleteTemplate(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.template_not_found")
			}
			for _, e := range users {
				a.resyncExtension(ctx, e)
			}
			a.audit(ctx, "delete", "config_template", t.Name, "")
			return nil, nil
		})
}
