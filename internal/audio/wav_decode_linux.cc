//go:build milesaudio && bink && amd64 && cgo

// SPDX-License-Identifier: MIT
#define X3_AUDIO_WITH_FFMPEG 1
#include "audio/wav_decode.cpp"
