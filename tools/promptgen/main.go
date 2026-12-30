// promptgen generates the built-in system prompts and stores them as G.722 in
// internal/prompts/data. It needs ffmpeg on the PATH.
//
// English is spoken by the text-to-speech engine Piper:
//
//	go run ./tools/promptgen -lang en -en en_GB-cori-high.onnx
//
// German is spoken by Qwen3-TTS (german.py, which explains the steps) and read
// from a folder with one WAV file per prompt:
//
//	go run ./tools/promptgen -lang de -wav wav/
//
// See internal/prompts/texts.go for the voices and licences.
package main

import (
	"flag"
	"fmt"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"capypbx/internal/media"
	"capypbx/internal/prompts"
)

// trimSilence cuts silence at both ends, so that prompts that are joined, such
// as "Sie haben" and "drei", follow each other without a gap.
const trimSilence = ",silenceremove=start_periods=1:start_threshold=-45dB:start_silence=0.04,areverse," +
	"silenceremove=start_periods=1:start_threshold=-45dB:start_silence=0.08,areverse"

// maxRate is the fastest speech in characters per second; WAV files that are
// faster are slowed down.
const maxRate = 17.0

// convert applies an ffmpeg filter, with proper band-limited resampling to
// 16 kHz for G.722.
func convert(raw, wav, filter string) media.Audio {
	out, err := exec.Command("ffmpeg", "-loglevel", "error", "-y", "-i", raw, "-ac", "1", "-ar", "16000", "-af", filter, wav).CombinedOutput()
	if err != nil {
		panic(fmt.Sprintf("%s: ffmpeg: %v %s", raw, err, out))
	}
	data, err := os.ReadFile(wav)
	if err != nil {
		panic(err)
	}
	a, err := media.Decode(data)
	if err != nil {
		panic(err)
	}
	return a
}

// level gives all prompts the same loudness: -15 dBFS on average over the
// spoken parts, less if a peak would be clipped.
func level(a media.Audio) media.Audio {
	const frame = 320
	var powers []float64
	var loudest, peak float64
	for i := 0; i+frame <= len(a); i += frame {
		var sum float64
		for _, v := range a[i : i+frame] {
			sum += float64(v) * float64(v)
			peak = max(peak, math.Abs(float64(v)))
		}
		powers = append(powers, sum/frame)
		loudest = max(loudest, sum/frame)
	}
	var sum, n float64
	for _, p := range powers {
		if p > loudest/100 {
			sum += p
			n++
		}
	}
	if n == 0 {
		return a
	}
	gain := min(32768*math.Pow(10, -15.0/20)/math.Sqrt(sum/n), 30000/peak)
	out := make(media.Audio, len(a))
	for i, v := range a {
		out[i] = int16(max(-32768, min(32767, float64(v)*gain)))
	}
	return out
}

func main() {
	piper := flag.String("piper", "piper", "piper executable")
	voiceDE := flag.String("de", "", "German voice model for Piper")
	voiceEN := flag.String("en", "en_GB-cori-high.onnx", "English voice model")
	speed := flag.String("length-scale", "1.05", "speaking pace, above 1 is slower")
	onlyLang := flag.String("lang", "", "generate only this language (de or en)")
	only := flag.String("only", "", "generate only this prompt key")
	wavDir := flag.String("wav", "", "folder with <key>.wav files to use instead of Piper")
	list := flag.String("list", "", "only print key and text of all prompts in this language (de or en)")
	flag.Parse()

	if *list != "" {
		for _, t := range prompts.All() {
			fmt.Printf("%s\t%s\n", t.Key, prompts.TextOf(t.Key, *list))
		}
		return
	}
	if *wavDir != "" && *onlyLang == "" {
		panic("-wav needs -lang")
	}

	tmp, err := os.MkdirTemp("", "promptgen")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(tmp)
	n := 0
	for _, t := range prompts.All() {
		if *only != "" && t.Key != *only {
			continue
		}
		for _, lang := range prompts.Languages {
			if *onlyLang != "" && lang != *onlyLang {
				continue
			}
			text, model := t.DE, *voiceDE
			if lang == "en" {
				text, model = t.EN, *voiceEN
			}
			raw := filepath.Join(tmp, "raw.wav")
			wav := filepath.Join(tmp, "p.wav")
			filter := "highpass=f=70"
			if *wavDir != "" {
				raw = filepath.Join(*wavDir, t.Key+".wav")
				filter += trimSilence
			} else {
				if model == "" {
					panic("no voice model for " + lang + ", see -de, -en and -wav")
				}
				cmd := exec.Command(*piper, "-m", model, "-f", raw, "--length-scale", *speed, "--sentence-silence", "0.25")
				cmd.Stdin = strings.NewReader(text)
				if out, err := cmd.CombinedOutput(); err != nil {
					panic(fmt.Sprintf("%s: %v %s", t.Key, err, out))
				}
			}
			a := convert(raw, wav, filter)
			if rate := float64(len([]rune(text))) / a.Duration().Seconds(); *wavDir != "" && len(text) > 20 && rate > maxRate {
				a = convert(raw, wav, filter+fmt.Sprintf(",atempo=%.3f", max(maxRate/rate, 0.8)))
			}
			if *wavDir != "" {
				a = level(a)
			} else {
				a = media.Normalize(a)
			}
			a = media.Concat(a, media.Silence(150_000_000))
			enc := media.NewCodec("g722", 9).Encode(a[:len(a)/2*2])
			dir := filepath.Join("internal/prompts/data", lang)
			_ = os.MkdirAll(dir, 0o755)
			if err := os.WriteFile(filepath.Join(dir, t.Key+".g722"), enc, 0o644); err != nil {
				panic(err)
			}
			n++
		}
	}
	fmt.Println("done:", n, "prompts")
}
