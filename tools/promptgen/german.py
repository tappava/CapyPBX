"""Speak the German system prompts with Qwen3-TTS (Apache 2.0).

The voice does not belong to a real person. It was designed from a text
description with Qwen3-TTS-12Hz-1.7B-VoiceDesign:

    Female, mid twenties, soft smiling voice, natural relaxed pace, clear
    standard German pronunciation, sympathetic and professional.

voice-de.wav is that voice speaking the prompt "vm_greeting". This script lets
Qwen3-TTS-12Hz-1.7B-Base speak all other prompts in the same voice. It needs
"pip install qwen-tts" and works without a graphics card:

    go run ./tools/promptgen -list de > prompts.tsv
    python tools/promptgen/german.py prompts.tsv wav/
    go run ./tools/promptgen -lang de -wav wav/

Short prompts are spoken together, several at a time, and cut apart at the
pauses: spoken alone, their pitch differs too much from prompt to prompt.

The results vary a little with the seed. Listen to them before using them, and
speak single prompts again with --only and another --seed.
"""

import argparse
import pathlib
import shutil

import numpy as np
import soundfile
import torch
from qwen_tts import Qwen3TTSModel

HERE = pathlib.Path(__file__).parent

p = argparse.ArgumentParser()
p.add_argument("prompts", help="tab separated file with key and text")
p.add_argument("out", type=pathlib.Path, help="folder for the WAV files")
p.add_argument("--model", default="Qwen/Qwen3-TTS-12Hz-1.7B-Base")
p.add_argument("--seed", type=int, default=1)
p.add_argument("--group", type=int, default=5, help="short prompts spoken together")
p.add_argument("--only", default="", help="prompt keys, separated by commas")
args = p.parse_args()

with open(args.prompts, encoding="utf-8") as f:
    texts = dict(line.rstrip("\n").split("\t") for line in f if line.strip())
only = [k for k in args.only.split(",") if k] or list(texts)
args.out.mkdir(parents=True, exist_ok=True)

reference = HERE / "voice-de.wav"
model = Qwen3TTSModel.from_pretrained(args.model, device_map="cpu", dtype=torch.bfloat16)
voice = model.create_voice_clone_prompt(ref_audio=str(reference), ref_text=texts["vm_greeting"])


def split(audio, rate, parts):
    """Cut the audio in the middle of its longest pauses."""
    step = rate // 100
    frames = audio[: len(audio) // step * step].reshape(-1, step)
    loud = np.sqrt((frames**2).mean(axis=1)) > 0.01 * np.abs(audio).max()
    voiced = np.flatnonzero(loud)
    gaps = sorted(((b - a, a, b) for a, b in zip(voiced, voiced[1:])), reverse=True)[: parts - 1]
    if len(gaps) < parts - 1 or any(g[0] < 12 for g in gaps):
        return None
    cuts = [0] + sorted((a + b) // 2 * step for _, a, b in gaps) + [len(audio)]
    return [audio[a:b] for a, b in zip(cuts, cuts[1:])]


def speak(keys, seed):
    torch.manual_seed(seed)
    text = " ".join(texts[k][0].upper() + texts[k][1:].rstrip(".:") + "." for k in keys)
    if len(keys) == 1:
        text = texts[keys[0]]
    # 12.5 tokens are one second; the limit stops a prompt that does not end
    wavs, rate = model.generate_voice_clone(
        text=text, language="German", voice_clone_prompt=voice, max_new_tokens=60 + 2 * len(text)
    )
    return split(wavs[0], rate, len(keys)), rate


groups, short = [], []
for key in only:
    if key == "vm_greeting":
        shutil.copy(reference, args.out / (key + ".wav"))
    elif len(texts[key]) > 50 or ". " in texts[key]:
        groups.append([key])
    else:
        short.append(key)
groups += [short[i : i + args.group] for i in range(0, len(short), args.group)]
for keys in groups:
    for attempt in range(4):
        parts, rate = speak(keys, args.seed + 100 * attempt)
        if parts:
            break
    else:
        raise SystemExit("no clear pauses, try another --seed: " + ",".join(keys))
    for key, part in zip(keys, parts):
        soundfile.write(args.out / (key + ".wav"), part, rate)
    print(" ".join(keys), "done", flush=True)
