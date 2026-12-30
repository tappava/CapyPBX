// Package tts generates prompts from text with the operating system's
// speech synthesis: on Windows the built-in Windows speech
// (System.Speech), on Linux pico2wave or espeak-ng if installed.
// Nothing is sent to the internet.
package tts

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"time"

	"capypbx/internal/media"
)

// ErrUnavailable: there is no speech synthesis on this system.
var ErrUnavailable = errors.New("no speech synthesis found on this system")

// Available reports whether text-to-speech is possible.
func Available() bool {
	if runtime.GOOS == "windows" {
		_, err := exec.LookPath("powershell.exe")
		return err == nil
	}
	for _, p := range []string{"pico2wave", "espeak-ng"} {
		if _, err := exec.LookPath(p); err == nil {
			return true
		}
	}
	return false
}

// Synthesize speaks text in language lang ("de" or "en").
func Synthesize(ctx context.Context, text, lang string) (media.Audio, error) {
	if text == "" {
		return nil, errors.New("no text")
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "tfa-tts")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	wav := filepath.Join(dir, "out.wav")
	if runtime.GOOS == "windows" {
		err = windows(ctx, dir, wav, text, lang)
	} else {
		err = unix(ctx, wav, text, lang)
	}
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(wav)
	if err != nil {
		return nil, err
	}
	a, err := media.Decode(raw)
	if err != nil {
		return nil, err
	}
	return media.Normalize(a), nil
}

func unix(ctx context.Context, wav, text, lang string) error {
	if _, err := exec.LookPath("pico2wave"); err == nil {
		voice := "de-DE"
		if lang == "en" {
			voice = "en-GB"
		}
		return exec.CommandContext(ctx, "pico2wave", "-l", voice, "-w", wav, text).Run()
	}
	if _, err := exec.LookPath("espeak-ng"); err == nil {
		return exec.CommandContext(ctx, "espeak-ng", "-v", lang, "-w", wav, text).Run()
	}
	return ErrUnavailable
}

// windows uses System.Speech via PowerShell. The text is passed via a
// file so that it cannot be evaluated as a command.
func windows(ctx context.Context, dir, wav, text, lang string) error {
	txt := filepath.Join(dir, "in.txt")
	if err := os.WriteFile(txt, []byte(text), 0o600); err != nil {
		return err
	}
	culture := "de-DE"
	if lang == "en" {
		culture = "en-US"
	}
	script := `Add-Type -AssemblyName System.Speech
$s = New-Object System.Speech.Synthesis.SpeechSynthesizer
$v = $s.GetInstalledVoices() | Where-Object { $_.VoiceInfo.Culture.Name -eq $env:TFA_CULTURE } | Select-Object -First 1
if ($v) { $s.SelectVoice($v.VoiceInfo.Name) }
$fmt = New-Object System.Speech.AudioFormat.SpeechAudioFormatInfo(16000, [System.Speech.AudioFormat.AudioBitsPerSample]::Sixteen, [System.Speech.AudioFormat.AudioChannel]::Mono)
$s.SetOutputToWaveFile($env:TFA_OUT, $fmt)
$s.Speak([System.IO.File]::ReadAllText($env:TFA_IN, [System.Text.Encoding]::UTF8))
$s.Dispose()`
	cmd := exec.CommandContext(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "TFA_CULTURE="+culture, "TFA_OUT="+wav, "TFA_IN="+txt)
	if out, err := cmd.CombinedOutput(); err != nil {
		return errors.New("windows speech: " + err.Error() + ": " + string(out))
	}
	return nil
}
