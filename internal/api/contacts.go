package api

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"capypbx/internal/events"
	"capypbx/internal/phonebook"
	"capypbx/internal/store"
)

const maxImport = 16 << 20

var speedDialRE = regexp.MustCompile(`^[0-9]{1,3}$`)

// ContactFields are the editable fields of a phonebook entry.
type ContactFields struct {
	Name      string `json:"name" minLength:"1" maxLength:"200" example:"Example Ltd. reception"`
	Company   string `json:"company,omitempty" maxLength:"200"`
	Phone     string `json:"phone,omitempty" maxLength:"40" example:"+49 30 1234567"`
	Mobile    string `json:"mobile,omitempty" maxLength:"40"`
	Other     string `json:"other,omitempty" maxLength:"40"`
	Email     string `json:"email,omitempty" maxLength:"200"`
	Category  string `json:"category,omitempty" maxLength:"100" example:"Customers"`
	SpeedDial string `json:"speed_dial,omitempty" maxLength:"3" example:"12" doc:"1 to 3 digits, dialed as *0 followed by them"`
	VIPType   string `json:"vip_type,omitempty" enum:",extension,group,chain,queue,ivr,voicemail,external" doc:"Calls from this contact go to this target instead of the normal routing"`
	VIPTarget string `json:"vip_target,omitempty" maxLength:"64" doc:"Extension number, ID of the group/chain/queue/IVR/mailbox, or external number"`
}

type ContactOut struct{ Body store.Contact }

func (a *API) contactFrom(ctx context.Context, id int64, f ContactFields) (store.Contact, error) {
	c := store.Contact{ID: id, Name: strings.TrimSpace(f.Name), Company: strings.TrimSpace(f.Company), Phone: strings.TrimSpace(f.Phone),
		Mobile: strings.TrimSpace(f.Mobile), Other: strings.TrimSpace(f.Other), Email: strings.TrimSpace(f.Email),
		Category: strings.TrimSpace(f.Category), SpeedDial: strings.TrimSpace(f.SpeedDial), VIPType: f.VIPType, VIPTarget: strings.TrimSpace(f.VIPTarget)}
	if c.Phone == "" && c.Mobile == "" && c.Other == "" {
		return c, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.contact_number_required")
	}
	if c.SpeedDial != "" && !speedDialRE.MatchString(c.SpeedDial) {
		return c, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.speed_dial_invalid")
	}
	if c.VIPType == "" {
		c.VIPTarget = ""
	} else if err := a.checkTarget(ctx, c.VIPType, c.VIPTarget); err != nil {
		return c, err
	}
	return c, nil
}

func (a *API) saveContactErr(ctx context.Context, err error) error {
	if errors.Is(err, store.ErrConflict) {
		return a.errorf(ctx, http.StatusConflict, "api.error.speed_dial_taken")
	}
	return a.storeErr(ctx, err, "api.error.contact_not_found")
}

func (a *API) registerContacts() {
	huma.Register(a.huma, op(http.MethodGet, "/contacts", "list-contacts", "Phonebook", "Phonebook", "read"),
		func(ctx context.Context, in *struct {
			Q        string `query:"q" doc:"Search in name, company and numbers"`
			Category string `query:"category"`
		}) (*struct{ Body []store.Contact }, error) {
			l, err := a.Store.ListContacts(ctx, in.Q, in.Category)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			if l == nil {
				l = []store.Contact{}
			}
			return &struct{ Body []store.Contact }{Body: l}, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/contacts/categories", "list-contact-categories", "Categories in use", "Phonebook", "read"),
		func(ctx context.Context, _ *struct{}) (*struct{ Body []string }, error) {
			l, err := a.Store.ContactCategories(ctx)
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			if l == nil {
				l = []string{}
			}
			return &struct{ Body []string }{Body: l}, nil
		})

	type fileOut struct {
		ContentType        string `header:"Content-Type"`
		ContentDisposition string `header:"Content-Disposition"`
		Body               []byte
	}
	huma.Register(a.huma, op(http.MethodGet, "/contacts/export", "export-contacts", "Export the phonebook", "Phonebook", "read"),
		func(ctx context.Context, in *struct {
			Format string `query:"format" enum:"csv,vcard" default:"csv"`
		}) (*fileOut, error) {
			l, err := a.Store.ListContacts(ctx, "", "")
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			var b bytes.Buffer
			out := &fileOut{}
			if in.Format == "vcard" {
				err = phonebook.ExportVCard(&b, l)
				out.ContentType, out.ContentDisposition = "text/vcard; charset=utf-8", `attachment; filename="phonebook.vcf"`
			} else {
				err = phonebook.ExportCSV(&b, l)
				out.ContentType, out.ContentDisposition = "text/csv; charset=utf-8", `attachment; filename="phonebook.csv"`
			}
			if err != nil {
				return nil, a.storeErr(ctx, err, "")
			}
			out.Body = b.Bytes()
			return out, nil
		})

	type importOut struct {
		Body struct {
			Imported int `json:"imported"`
			Skipped  int `json:"skipped" doc:"Entries without a name or number"`
		}
	}
	imp := op(http.MethodPost, "/contacts/import", "import-contacts", "Import contacts from CSV or vCard", "Phonebook", "admin")
	imp.MaxBodyBytes = maxImport
	huma.Register(a.huma, imp,
		func(ctx context.Context, in *struct {
			Format  string `query:"format" enum:"auto,csv,vcard" default:"auto"`
			Replace bool   `query:"replace" doc:"Delete all existing contacts first"`
			RawBody []byte `contentType:"text/plain" doc:"CSV (comma or semicolon) or vCard file"`
		}) (*importOut, error) {
			format := in.Format
			if format == "auto" {
				format = "csv"
				if bytes.Contains(bytes.ToUpper(in.RawBody[:min(len(in.RawBody), 4096)]), []byte("BEGIN:VCARD")) {
					format = "vcard"
				}
			}
			var list []store.Contact
			var err error
			if format == "vcard" {
				list, err = phonebook.ImportVCard(bytes.NewReader(in.RawBody))
			} else {
				list, err = phonebook.ImportCSV(bytes.NewReader(in.RawBody))
			}
			if err != nil {
				return nil, a.errorf(ctx, http.StatusUnprocessableEntity, "api.error.import_invalid", "error", err.Error())
			}
			if in.Replace {
				if err := a.Store.DeleteAllContacts(ctx); err != nil {
					return nil, a.storeErr(ctx, err, "")
				}
			}
			out := &importOut{}
			for _, c := range list {
				c.ID = 0
				if strings.TrimSpace(c.Name) == "" || c.Phone == "" && c.Mobile == "" && c.Other == "" {
					out.Body.Skipped++
					continue
				}
				if !speedDialRE.MatchString(c.SpeedDial) {
					c.SpeedDial = ""
				}
				c.VIPType, c.VIPTarget = "", ""
				err := a.Store.SaveContact(ctx, &c)
				if errors.Is(err, store.ErrConflict) {
					c.SpeedDial = "" // speed dial already taken: keep the contact without it
					err = a.Store.SaveContact(ctx, &c)
				}
				if err != nil {
					return nil, a.storeErr(ctx, err, "")
				}
				out.Body.Imported++
			}
			a.audit(ctx, "import", "contacts", "", format+" "+strconv.Itoa(out.Body.Imported)+" replace="+strconv.FormatBool(in.Replace))
			a.Bus.Publish(events.ContactsChanged, map[string]any{"imported": out.Body.Imported})
			return out, nil
		})

	huma.Register(a.huma, op(http.MethodGet, "/contacts/{id}", "get-contact", "Phonebook entry", "Phonebook", "read"),
		func(ctx context.Context, in *IDPath) (*ContactOut, error) {
			c, err := a.Store.GetContact(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.contact_not_found")
			}
			return &ContactOut{Body: c}, nil
		})

	huma.Register(a.huma, op(http.MethodPost, "/contacts", "create-contact", "Create a phonebook entry", "Phonebook", "admin"),
		func(ctx context.Context, in *struct{ Body ContactFields }) (*ContactOut, error) {
			c, err := a.contactFrom(ctx, 0, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SaveContact(ctx, &c); err != nil {
				return nil, a.saveContactErr(ctx, err)
			}
			c, _ = a.Store.GetContact(ctx, c.ID)
			a.audit(ctx, "create", "contact", strconv.FormatInt(c.ID, 10), c.Name)
			a.Bus.Publish(events.ContactsChanged, c)
			return &ContactOut{Body: c}, nil
		})

	huma.Register(a.huma, op(http.MethodPut, "/contacts/{id}", "update-contact", "Change a phonebook entry", "Phonebook", "admin"),
		func(ctx context.Context, in *struct {
			ID   int64 `path:"id" minimum:"1"`
			Body ContactFields
		}) (*ContactOut, error) {
			c, err := a.contactFrom(ctx, in.ID, in.Body)
			if err != nil {
				return nil, err
			}
			if err := a.Store.SaveContact(ctx, &c); err != nil {
				return nil, a.saveContactErr(ctx, err)
			}
			c, _ = a.Store.GetContact(ctx, c.ID)
			a.audit(ctx, "update", "contact", strconv.FormatInt(c.ID, 10), c.Name)
			a.Bus.Publish(events.ContactsChanged, c)
			return &ContactOut{Body: c}, nil
		})

	huma.Register(a.huma, op(http.MethodDelete, "/contacts/{id}", "delete-contact", "Delete a phonebook entry", "Phonebook", "admin"),
		func(ctx context.Context, in *IDPath) (*struct{}, error) {
			c, err := a.Store.GetContact(ctx, in.ID)
			if err != nil {
				return nil, a.storeErr(ctx, err, "api.error.contact_not_found")
			}
			if err := a.Store.DeleteContact(ctx, in.ID); err != nil {
				return nil, a.storeErr(ctx, err, "api.error.contact_not_found")
			}
			a.audit(ctx, "delete", "contact", strconv.FormatInt(c.ID, 10), c.Name)
			a.Bus.Publish(events.ContactsChanged, map[string]any{"id": c.ID, "deleted": true})
			return nil, nil
		})
}
