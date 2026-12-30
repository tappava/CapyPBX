// Package prompts contains the PBX's built-in system prompts in
// German and English. They were generated in advance and are embedded as G.722
// (tools/promptgen). Both voices are synthetic:
//
// German was spoken by Qwen3-TTS (Apache 2.0) with a voice that was designed
// from a text description and imitates no real person, see
// tools/promptgen/german.py. English was spoken by the text-to-speech engine
// Piper with the voice "cori" (high), trained from scratch on LibriVox
// recordings (public domain).
//
// Before changing a voice, read its licence, also that of the voice it was
// fine-tuned from: some free models come from recordings that are licensed for
// research only.
package prompts

import "strconv"

// Languages are the languages of the system prompts.
var Languages = []string{"de", "en"}

// Text is a system prompt with its text per language.
type Text struct {
	Key string
	DE  string
	EN  string
}

// Texts are all system prompts.
var Texts = []Text{
	{"vm_greeting", "Der Teilnehmer ist zurzeit nicht erreichbar. Bitte hinterlassen Sie nach dem Signalton eine Nachricht. Zum Beenden drücken Sie die Rautetaste oder legen auf.", "The person you are calling is not available. Please leave a message after the tone. When you are finished, press the hash key or hang up."},
	{"vm_saved", "Ihre Nachricht wurde gespeichert. Auf Wiederhören.", "Your message has been saved. Goodbye."},
	{"vm_enter_mailbox", "Bitte geben Sie die Nummer Ihrer Mailbox ein, gefolgt von der Rautetaste.", "Please enter your mailbox number, followed by the hash key."},
	{"vm_enter_pin", "Bitte geben Sie Ihre PIN ein, gefolgt von der Rautetaste.", "Please enter your PIN, followed by the hash key."},
	{"vm_wrong_pin", "Die PIN ist falsch.", "That PIN is incorrect."},
	{"vm_you_have", "Sie haben", "You have"},
	{"vm_new_messages", "neue Nachrichten.", "new messages."},
	{"vm_new_message", "neue Nachricht.", "new message."},
	{"vm_no_new_messages", "Sie haben keine neuen Nachrichten.", "You have no new messages."},
	{"vm_message", "Nachricht", "Message"},
	{"vm_message_menu", "Zum Wiederholen drücken Sie die 1, zum Löschen die 7, für die nächste Nachricht die 9.", "To repeat, press 1. To delete, press 7. For the next message, press 9."},
	{"vm_deleted", "Die Nachricht wurde gelöscht.", "The message has been deleted."},
	{"vm_no_more", "Keine weiteren Nachrichten.", "No more messages."},
	{"vm_main_menu", "Zum Abhören Ihrer Nachrichten drücken Sie die 1, zum Aufnehmen Ihrer Begrüßung die 2.", "To listen to your messages, press 1. To record your greeting, press 2."},
	{"queue_welcome", "Bitte haben Sie einen Moment Geduld. Sie werden gleich verbunden.", "Please hold. You will be connected shortly."},
	{"queue_position", "Sie sind in der Warteschlange an Position", "Your position in the queue is"},
	{"queue_unavailable", "Leider ist zurzeit niemand erreichbar.", "Unfortunately, nobody is available right now."},
	{"ivr_invalid", "Diese Eingabe ist ungültig.", "That is not a valid choice."},
	{"ivr_no_input", "Wir haben keine Eingabe erhalten.", "We did not receive your input."},
	{"connecting", "Sie werden verbunden.", "Please hold while we connect you."},
	{"not_found", "Diese Rufnummer ist nicht vergeben.", "This number does not exist."},
	{"agent_logged_in", "Sie sind in der Warteschlange angemeldet.", "You are logged in to the queue."},
	{"agent_logged_out", "Sie sind von der Warteschlange abgemeldet.", "You are logged out of the queue."},
	{"agent_paused", "Pause eingeschaltet.", "Pause is on."},
	{"agent_unpaused", "Pause beendet.", "Pause is off."},
	{"rec_enter_prompt", "Bitte geben Sie die Nummer der Ansage ein, gefolgt von der Rautetaste.", "Please enter the announcement number, followed by the hash key."},
	{"rec_after_tone", "Bitte sprechen Sie nach dem Signalton. Zum Beenden drücken Sie die Rautetaste.", "Please speak after the tone. When you are finished, press the hash key."},
	{"rec_menu", "Zum Anhören drücken Sie die 1, zum Speichern die 2, zum neu Aufnehmen die 3.", "To listen, press 1. To save, press 2. To record again, press 3."},
	{"saved", "Gespeichert.", "Saved."},
	{"fwd_always_on", "Rufumleitung eingeschaltet.", "Call forwarding is on."},
	{"fwd_always_off", "Rufumleitung ausgeschaltet.", "Call forwarding is off."},
	{"fwd_noanswer_on", "Rufumleitung bei Nichtmelden eingeschaltet.", "Forwarding when unanswered is on."},
	{"fwd_noanswer_off", "Rufumleitung bei Nichtmelden ausgeschaltet.", "Forwarding when unanswered is off."},
	{"fwd_busy_on", "Rufumleitung bei Besetzt eingeschaltet.", "Forwarding when busy is on."},
	{"fwd_busy_off", "Rufumleitung bei Besetzt ausgeschaltet.", "Forwarding when busy is off."},
	{"dnd_on", "Nicht stören ist eingeschaltet.", "Do not disturb is on."},
	{"dnd_off", "Nicht stören ist ausgeschaltet.", "Do not disturb is off."},
	{"hide_on", "Ihre Rufnummer wird ab jetzt unterdrückt.", "Your number is now withheld."},
	{"hide_off", "Ihre Rufnummer wird wieder angezeigt.", "Your number is shown again."},
	{"invalid_target", "Dieses Ziel ist nicht gültig.", "That target is not valid."},
	{"blocked", "Dieser Anschluss nimmt Ihren Anruf nicht an.", "This line does not accept your call."},
	{"anonymous_rejected", "Bitte rufen Sie mit Rufnummernübermittlung an.", "Please call again without withholding your number."},
	{"caller_blocked", "Die Rufnummer wurde gesperrt.", "The number has been blocked."},
	{"no_caller", "Es gibt keinen Anrufer, der gesperrt werden kann.", "There is no caller to block."},
	{"parked_at", "Das Gespräch ist geparkt auf", "The call is parked on"},
	{"park_full", "Alle Parkplätze sind belegt.", "All parking spaces are taken."},
	{"rec_notice", "Dieses Gespräch wird aufgezeichnet.", "This call is being recorded."},
	{"conf_enter_pin", "Bitte geben Sie die PIN des Konferenzraums ein, gefolgt von der Rautetaste.", "Please enter the conference PIN, followed by the hash key."},
	{"conf_first", "Sie sind der erste Teilnehmer der Konferenz.", "You are the first participant in the conference."},
	{"conf_full", "Der Konferenzraum ist voll.", "The conference room is full."},
	{"conf_participants", "Teilnehmer in der Konferenz:", "Participants in the conference:"},
	{"conf_muted", "Stummgeschaltet.", "You are muted."},
	{"conf_unmuted", "Stummschaltung aufgehoben.", "You are no longer muted."},
	{"conf_wait_leader", "Die Konferenz beginnt, sobald die Leitung da ist.", "The conference will start when the host joins."},
	{"conf_locked", "Die Konferenz ist beendet.", "The conference has ended."},
	{"goodbye", "Auf Wiederhören.", "Goodbye."},
	{"error", "Es ist ein Fehler aufgetreten.", "Sorry, an error occurred."},
}

// MaxNumber is the largest number available as a prompt.
const MaxNumber = 30

var numDE = []string{"null", "eins", "zwei", "drei", "vier", "fünf", "sechs", "sieben", "acht", "neun", "zehn",
	"elf", "zwölf", "dreizehn", "vierzehn", "fünfzehn", "sechzehn", "siebzehn", "achtzehn", "neunzehn", "zwanzig",
	"einundzwanzig", "zweiundzwanzig", "dreiundzwanzig", "vierundzwanzig", "fünfundzwanzig", "sechsundzwanzig",
	"siebenundzwanzig", "achtundzwanzig", "neunundzwanzig", "dreißig"}

var numEN = []string{"zero", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten",
	"eleven", "twelve", "thirteen", "fourteen", "fifteen", "sixteen", "seventeen", "eighteen", "nineteen", "twenty",
	"twenty-one", "twenty-two", "twenty-three", "twenty-four", "twenty-five", "twenty-six", "twenty-seven",
	"twenty-eight", "twenty-nine", "thirty"}

// All returns all prompts including numbers (keys num_0 … num_30).
func All() []Text {
	out := append([]Text{}, Texts...)
	for i := 0; i <= MaxNumber; i++ {
		out = append(out, Text{"num_" + strconv.Itoa(i), numDE[i], numEN[i]})
	}
	return out
}

// TextOf returns a prompt's text in a language.
func TextOf(key, lang string) string {
	for _, t := range All() {
		if t.Key == key {
			if lang == "en" {
				return t.EN
			}
			return t.DE
		}
	}
	return ""
}
