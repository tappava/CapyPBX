package sip

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/emiago/sipgo/sip"
	"golang.org/x/crypto/bcrypt"

	"capypbx/internal/events"
	"capypbx/internal/mail"
	"capypbx/internal/media"
	"capypbx/internal/prompts"
	"capypbx/internal/security"
	"capypbx/internal/store"
)

// runVoicemail: the caller leaves a message.
func (as *appSession) runVoicemail(m store.Mailbox) {
	s := as.s
	// a custom greeting can be skipped with a key
	if _, err := as.sess.PlayAll(as.ctx, true, as.prompt(m.GreetingPromptID, "vm_greeting")); err != nil {
		return
	}
	as.sess.ClearDigits()
	if !as.say(media.Beep()) {
		return
	}
	max := time.Duration(max(m.MaxSeconds, 10)) * time.Second
	rec, key := as.sess.Record(as.ctx, max, 10*time.Second)
	if key != 0 {
		rec = media.TrimTail(rec, 200*time.Millisecond)
	}
	if rec.Duration() < time.Second {
		as.log.Info("no message recorded")
		if as.ctx.Err() == nil {
			as.say(as.sys("goodbye"))
		}
		return
	}
	v := store.Voicemail{MailboxID: m.ID, CallerNumber: as.caller.Number, CallerName: as.caller.Name, DurationS: int(rec.Duration().Round(time.Second).Seconds())}
	wav := media.EncodeWAV(rec)
	if err := s.st.AddVoicemail(context.Background(), &v, wav); err != nil {
		as.log.Error("save message", "err", err)
		as.say(as.sys("error"))
		return
	}
	as.log.Info("message saved", "mailbox", m.Number, "seconds", v.DurationS)
	s.voicemailChanged(m)
	s.bus.Publish(events.VoicemailNew, map[string]any{"mailbox": m.Number, "voicemail": v})
	go s.mailVoicemail(m, v, wav)
	if as.ctx.Err() == nil {
		as.say(as.sys("vm_saved"))
	}
}

// voicemailChanged switches the message waiting lamp and reports the change.
func (s *Server) voicemailChanged(m store.Mailbox) {
	s.bus.Publish(events.VoicemailChanged, map[string]any{"mailbox": m.Number})
	if m.ExtensionID != nil {
		go s.SendMWI(m.Number)
	}
}

// VoicemailChanged is called by the API after changes (read, delete).
func (s *Server) VoicemailChanged(ctx context.Context, mailboxID int64) {
	if m, err := s.st.GetMailbox(ctx, mailboxID); err == nil {
		s.voicemailChanged(m)
	}
}

// mailSettings reads the SMTP settings.
func (s *Server) mailSettings(ctx context.Context) mail.Settings {
	get := func(k string) string { v, _ := s.st.GetSetting(ctx, "mail."+k, ""); return v }
	port, _ := strconv.Atoi(get("port"))
	ms := mail.Settings{Host: get("host"), Port: port, Security: get("security"), Username: get("username"), From: get("from")}
	if enc := get("password"); enc != "" {
		if s.openSecret != nil {
			ms.Password, _ = s.openSecret(enc)
		} else {
			ms.Password = enc
		}
	}
	return ms
}

// mailVoicemail sends a new message by email.
func (s *Server) mailVoicemail(m store.Mailbox, v store.Voicemail, wav []byte) {
	if m.Email == "" {
		return
	}
	ctx := context.Background()
	ms := s.mailSettings(ctx)
	if !ms.Configured() {
		s.log.Warn("voicemail email: no mail server configured", "mailbox", m.Number)
		return
	}
	lang := s.defaultLang
	if m.ExtensionID != nil {
		if e, err := s.st.GetExtension(ctx, *m.ExtensionID); err == nil {
			lang = prompts.Lang(e.Language)
		}
	}
	from := v.CallerNumber
	if v.CallerName != "" && v.CallerName != v.CallerNumber {
		from = strings.TrimSpace(v.CallerName + " " + v.CallerNumber)
	}
	if from == "" {
		from = map[string]string{"de": "unbekannt", "en": "unknown"}[lang]
	}
	when := v.CreatedAt.Local().Format("02.01.2006 15:04")
	box := m.Number
	if m.Name != "" {
		box = m.Name + " (" + m.Number + ")"
	}
	msg := mail.Message{To: []string{m.Email}}
	if lang == "en" {
		msg.Subject = fmt.Sprintf("New voicemail from %s (%d s)", from, v.DurationS)
		msg.Body = fmt.Sprintf("New message in mailbox %s.\n\nFrom: %s\nTime: %s\nLength: %d seconds\n\n-- \nCapyPBX\n", box, from, when, v.DurationS)
	} else {
		msg.Subject = fmt.Sprintf("Neue Sprachnachricht von %s (%d s)", from, v.DurationS)
		msg.Body = fmt.Sprintf("Neue Nachricht auf dem Anrufbeantworter %s.\n\nVon: %s\nZeit: %s\nLänge: %d Sekunden\n\n-- \nCapyPBX\n", box, from, when, v.DurationS)
	}
	if m.AttachAudio {
		msg.Attachments = []mail.Attachment{{Name: fmt.Sprintf("voicemail-%s-%d.wav", m.Number, v.ID), ContentType: "audio/wav", Data: wav}}
	}
	if err := mail.Send(ctx, ms, msg); err != nil {
		s.log.Warn("voicemail email failed", "mailbox", m.Number, "err", err)
		return
	}
	s.log.Info("message sent by email", "mailbox", m.Number, "to", m.Email)
	yes := true
	_ = s.st.MarkVoicemail(ctx, v.ID, nil, &yes)
	if m.DeleteAfterEmail {
		_ = s.st.DeleteVoicemail(ctx, v.ID)
	}
	s.voicemailChanged(m)
}

// --- checking via *97 ---

// checkVoicemail: listen to messages (own mailbox or number).
func (as *appSession) checkVoicemail(number string) {
	s := as.s
	ctx := as.ctx
	var m store.Mailbox
	var err error
	switch {
	case number != "":
		m, err = s.st.GetMailboxByNumber(ctx, number)
	case as.ext != nil:
		m, err = s.st.GetMailboxByExtension(ctx, as.ext.ID)
	default:
		err = store.ErrNotFound
	}
	if err != nil {
		digits, e := as.askDigits(as.sys("vm_enter_mailbox"), 8)
		if e != nil {
			return
		}
		if m, err = s.st.GetMailboxByNumber(ctx, digits); err != nil {
			as.say(as.sys("not_found"), as.sys("goodbye"))
			return
		}
	}
	own := as.ext != nil && m.ExtensionID != nil && *m.ExtensionID == as.ext.ID
	if m.PINHash != "" || !own {
		ok := false
		for try := 0; try < 3 && !ok; try++ {
			pin, e := as.askDigits(as.sys("vm_enter_pin"), 12)
			if e != nil {
				return
			}
			if m.PINHash != "" && bcrypt.CompareHashAndPassword([]byte(m.PINHash), []byte(pin)) == nil {
				ok = true
				s.guard.Success(security.ScopeVoicemail, as.source)
				break
			}
			if s.guard.Fail(context.Background(), security.ScopeVoicemail, as.source, "wrong mailbox pin "+m.Number) {
				return // banned
			}
			if !as.say(as.sys("vm_wrong_pin")) {
				return
			}
		}
		if !ok {
			as.say(as.sys("goodbye"))
			return
		}
	}
	as.log.Info("mailbox check", "mailbox", m.Number)
	for ctx.Err() == nil {
		list, _ := s.st.ListVoicemails(ctx, m.ID)
		fresh := 0
		for _, v := range list {
			if !v.Read {
				fresh++
			}
		}
		summary := []media.Audio{as.sys("vm_no_new_messages")}
		if fresh > 0 {
			word := "vm_new_messages"
			if fresh == 1 {
				word = "vm_new_message"
			}
			summary = []media.Audio{as.sys("vm_you_have"), prompts.Number(as.lang, fresh), as.sys(word)}
		}
		d, err := as.ask(6*time.Second, append(summary, as.sys("vm_main_menu"))...)
		if err != nil {
			return
		}
		switch d {
		case '1':
			as.playMessages(m, list)
		case '2':
			as.recordGreeting(m)
		case 0:
			as.say(as.sys("goodbye"))
			return
		}
	}
}

func (as *appSession) playMessages(m store.Mailbox, list []store.Voicemail) {
	s := as.s
	for i := 0; i < len(list); i++ {
		v, wav, err := s.st.GetVoicemail(as.ctx, list[i].ID)
		if err != nil {
			continue
		}
		audio, _ := media.Decode(wav)
	replay:
		if _, err := as.sess.PlayAll(as.ctx, true, as.sys("vm_message"), prompts.Number(as.lang, i+1)); err != nil {
			return
		}
		as.sess.ClearDigits()
		d, err := as.sess.PlayAll(as.ctx, true, audio)
		if err != nil {
			return
		}
		if !v.Read {
			yes := true
			_ = s.st.MarkVoicemail(context.Background(), v.ID, &yes, nil)
			v.Read = true
			s.voicemailChanged(m)
		}
		if d == 0 {
			if d, err = as.ask(5*time.Second, as.sys("vm_message_menu")); err != nil {
				return
			}
		}
		switch d {
		case '1':
			goto replay
		case '7':
			_ = s.st.DeleteVoicemail(context.Background(), v.ID)
			s.voicemailChanged(m)
			if !as.say(as.sys("vm_deleted")) {
				return
			}
		}
	}
	as.say(as.sys("vm_no_more"))
}

// recordGreeting records the mailbox greeting.
func (as *appSession) recordGreeting(m store.Mailbox) {
	s := as.s
	rec, ok := as.recordReviewed()
	if !ok {
		return
	}
	id := m.GreetingPromptID
	if id == nil {
		p := store.Prompt{Name: "Mailbox " + m.Number + " greeting", Usage: "voicemail"}
		if err := s.st.SavePrompt(context.Background(), &p); err != nil {
			// name already taken: add a timestamp
			p.Name += " " + time.Now().Format("20060102-150405")
			if err := s.st.SavePrompt(context.Background(), &p); err != nil {
				as.say(as.sys("error"))
				return
			}
		}
		id = &p.ID
		_ = s.st.SetMailboxGreeting(context.Background(), m.ID, id)
	}
	if err := s.st.PutPromptAudio(context.Background(), *id, as.lang, store.SourcePhone, "", int(rec.Duration().Milliseconds()), media.EncodeWAV(rec)); err != nil {
		as.say(as.sys("error"))
		return
	}
	as.say(as.sys("saved"))
}

// recordReviewed: recording with listen/save/record again.
func (as *appSession) recordReviewed() (media.Audio, bool) {
	for as.ctx.Err() == nil {
		if !as.say(as.sys("rec_after_tone"), media.Beep()) {
			return nil, false
		}
		as.sess.ClearDigits()
		rec, key := as.sess.Record(as.ctx, 3*time.Minute, 0)
		if key != 0 {
			rec = media.TrimTail(rec, 200*time.Millisecond)
		}
		rec = media.Normalize(rec)
		for as.ctx.Err() == nil {
			d, err := as.ask(8*time.Second, as.sys("rec_menu"))
			if err != nil {
				return nil, false
			}
			switch d {
			case '1':
				as.say(rec)
				continue
			case '2':
				return rec, true
			case '3':
			default:
				if d == 0 {
					return nil, false
				}
				continue
			}
			break
		}
	}
	return nil, false
}

// askDigits asks for a digit sequence (ending with #).
func (as *appSession) askDigits(prompt media.Audio, max int) (string, error) {
	as.sess.ClearDigits()
	first, err := as.sess.PlayAll(as.ctx, true, prompt)
	if err != nil {
		return "", err
	}
	return as.sess.ReadDigits(as.ctx, first, max, 10*time.Second, 4*time.Second)
}

// --- *98: record a prompt on the phone ---

func (as *appSession) recordPrompt(arg string) {
	s := as.s
	if as.ext == nil {
		as.say(as.sys("error"))
		return
	}
	num := arg
	if num == "" {
		var err error
		if num, err = as.askDigits(as.sys("rec_enter_prompt"), 8); err != nil {
			return
		}
	}
	id, _ := strconv.ParseInt(num, 10, 64)
	p, err := s.st.GetPrompt(as.ctx, id)
	if err != nil {
		as.say(as.sys("not_found"), as.sys("goodbye"))
		return
	}
	rec, ok := as.recordReviewed()
	if !ok {
		return
	}
	if err := s.st.PutPromptAudio(context.Background(), p.ID, as.lang, store.SourcePhone, "", int(rec.Duration().Milliseconds()), media.EncodeWAV(rec)); err != nil {
		as.say(as.sys("error"))
		return
	}
	as.log.Info("prompt recorded on the phone", "prompt", p.Name, "lang", as.lang, "by", as.ext.Number)
	s.bus.Publish(events.PromptChanged, map[string]any{"id": p.ID})
	as.say(as.sys("saved"), as.sys("goodbye"))
}

// --- message waiting indicator (MWI, RFC 3842) ---

// SendMWI sends all phones of an extension the state of their mailbox
// (unsolicited NOTIFY with Event: message-summary).
func (s *Server) SendMWI(number string) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, sub := range s.subsFor(number, "message-summary") {
		go s.notifySub(sub, false)
	}
	ext, err := s.st.GetExtensionByNumber(ctx, number)
	if err != nil {
		return
	}
	m, err := s.st.GetMailboxByExtension(ctx, ext.ID)
	if err != nil {
		return
	}
	waiting := "no"
	if m.New > 0 {
		waiting = "yes"
	}
	for _, b := range s.Bindings(number) {
		host := s.localIPFor(b.Source)
		body := fmt.Sprintf("Messages-Waiting: %s\r\nMessage-Account: sip:%s@%s\r\nVoice-Message: %d/%d (0/0)\r\n", waiting, m.Number, host, m.New, m.Total-m.New)
		req := sip.NewRequest(sip.NOTIFY, *b.contact.Clone())
		req.SetTransport(b.Transport)
		req.SetDestination(b.Source)
		from := &sip.FromHeader{Address: sip.Uri{Scheme: "sip", User: number, Host: host}, Params: sip.NewParams()}
		from.Params.Add("tag", newID())
		req.AppendHeader(from)
		req.AppendHeader(&sip.ToHeader{Address: sip.Uri{Scheme: "sip", User: number, Host: host}, Params: sip.NewParams()})
		req.AppendHeader(sip.NewHeader("Event", "message-summary"))
		req.AppendHeader(sip.NewHeader("Subscription-State", "active"))
		req.AppendHeader(sip.NewHeader("Content-Type", "application/simple-message-summary"))
		ct := s.contactFor(b.Source, b.Transport)
		req.AppendHeader(&ct)
		req.SetBody([]byte(body))
		res, err := s.cli.Do(ctx, req)
		if err != nil {
			s.log.Debug("mwi", "number", number, "err", err)
			continue
		}
		s.log.Debug("mwi", "number", number, "new", m.New, "code", res.StatusCode)
	}
}
