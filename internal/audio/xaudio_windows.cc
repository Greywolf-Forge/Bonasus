//go:build milesaudio && bink && amd64 && cgo

// SPDX-License-Identifier: MIT
#define NOMINMAX
#include <windows.h>
#include <xaudio2.h>
#include <atomic>
#include <deque>
#include <memory>
#include <vector>
#include "xaudio.h"
#include "endpoints.h"



struct x5_xaudio final : IXAudio2EngineCallback {
    IXAudio2 *engine{};
    IXAudio2MasteringVoice *master{};
    std::atomic<HRESULT> error{S_OK};
    bool registered{};
    void STDMETHODCALLTYPE OnCriticalError(HRESULT hr) override { error = hr; }
    void STDMETHODCALLTYPE OnProcessingPassStart() override {}
    void STDMETHODCALLTYPE OnProcessingPassEnd() override {}
    ~x5_xaudio() {
        if (engine) {
            engine->StopEngine();
            if (master) master->DestroyVoice();
            if (registered) engine->UnregisterForCallbacks(this);
            engine->Release();
        }
    }
};

struct x5_voice final : IXAudio2VoiceCallback {
    IXAudio2SourceVoice *source{};
    x5_xaudio *device;
    WAVEFORMATEX format{};
    std::atomic<HRESULT> error{S_OK};
    bool paused = true;
    uint64_t submitted = 0;
    uint32_t available = 0;
    std::vector<BYTE> pending;
    std::deque<std::vector<BYTE>> active;

    explicit x5_voice(x5_xaudio *d) : device(d) {}
    ~x5_voice() { if (source) source->DestroyVoice(); }
    void STDMETHODCALLTYPE OnVoiceError(void *, HRESULT hr) override { error = hr; }
    void STDMETHODCALLTYPE OnBufferStart(void *) override {}
    void STDMETHODCALLTYPE OnBufferEnd(void *) override {}
    void STDMETHODCALLTYPE OnStreamEnd() override {}
    void STDMETHODCALLTYPE OnVoiceProcessingPassStart(UINT32) override {}
    void STDMETHODCALLTYPE OnVoiceProcessingPassEnd() override {}
    void STDMETHODCALLTYPE OnLoopEnd(void *) override {}



    HRESULT submit() {
        if (pending.empty()) return S_OK;
        try {
            active.emplace_back(std::move(pending));
        } catch (...) { return E_OUTOFMEMORY; }
        XAUDIO2_BUFFER buf{};
        buf.AudioBytes = static_cast<UINT32>(active.back().size());
        buf.pAudioData = active.back().data();
        HRESULT hr = source->SubmitSourceBuffer(&buf, nullptr);
        if (FAILED(hr)) {
            pending = std::move(active.back());
            active.pop_back();
            return hr;
        }

        submitted += buf.AudioBytes / format.nBlockAlign;
        return S_OK;
    }

    HRESULT check(bool flush, x5_progress &out) {
        HRESULT hr = device->error.load();
        if (FAILED(hr)) return hr;
        hr = error.load();
        if (FAILED(hr)) return hr;
        if (flush && FAILED(hr = submit())) return hr;
        XAUDIO2_VOICE_STATE state{};
        source->GetState(&state, 0);
        out.played = state.SamplesPlayed;
        out.submitted = submitted;
        out.queued = state.BuffersQueued;
        out.active = active.size();
        if (state.BuffersQueued > active.size() || state.SamplesPlayed > submitted)
            return E_UNEXPECTED;
        while (active.size() > state.BuffersQueued) active.pop_front();
        out.paused = paused;


        uint64_t frames = submitted - state.SamplesPlayed + pending.size() / format.nBlockAlign;
        uint32_t target = format.nSamplesPerSec * 120 / 1000;
        available = frames >= target || state.BuffersQueued >= XAUDIO2_MAX_QUEUED_BUFFERS
            ? 0 : static_cast<uint32_t>(target - frames) * format.nBlockAlign;
        out.writable = available;
        return S_OK;
    }
};

static HRESULT open_engine(x5_xaudio **out, int32_t *stereo) {
    std::unique_ptr<x5_xaudio> d(new(std::nothrow) x5_xaudio);
    if (!d) return E_OUTOFMEMORY;
    HRESULT hr = XAudio2Create(&d->engine, 0, XAUDIO2_DEFAULT_PROCESSOR);
    if (FAILED(hr)) return hr;
    if (FAILED(hr = d->engine->RegisterForCallbacks(d.get()))) return hr;
    d->registered = true;
    if (FAILED(hr = d->engine->CreateMasteringVoice(&d->master, XAUDIO2_DEFAULT_CHANNELS,
            XAUDIO2_DEFAULT_SAMPLERATE, 0, nullptr, nullptr, AudioCategory_GameEffects))) return hr;
    if (FAILED(hr = d->engine->StartEngine())) return hr;
    XAUDIO2_VOICE_DETAILS details{};
    d->master->GetVoiceDetails(&details);
    DWORD mask{};
    if (FAILED(hr = d->master->GetChannelMask(&mask))) return hr;
    if (!details.InputChannels || !details.InputSampleRate) return E_UNEXPECTED;
    *stereo = details.InputChannels == 2 && mask == (SPEAKER_FRONT_LEFT | SPEAKER_FRONT_RIGHT);
    *out = d.release();
    return S_OK;
}
int32_t x5_xaudio_open(x5_xaudio **out, int32_t *stereo) {
    HRESULT hr = CoInitializeEx(nullptr, COINIT_MULTITHREADED);
    if (FAILED(hr)) return hr;
    hr = x5_audio_default_render();
    if (SUCCEEDED(hr)) hr = open_engine(out, stereo);
    if (FAILED(hr)) CoUninitialize();
    return hr;
}
void x5_xaudio_close(x5_xaudio *d) { delete d; CoUninitialize(); }
int32_t x5_xaudio_check(x5_xaudio *d) { return d->error.load(); }

int32_t x5_voice_open(x5_xaudio *d, uint32_t rate, uint32_t channels, int32_t floating,
                      float gain, int32_t paused, x5_voice **out) {
    if (rate < XAUDIO2_MIN_SAMPLE_RATE || rate > XAUDIO2_MAX_SAMPLE_RATE ||
        (channels != 1 && channels != 2)) return E_INVALIDARG;
    std::unique_ptr<x5_voice> v;
    try { v = std::make_unique<x5_voice>(d); } catch (...) { return E_OUTOFMEMORY; }
    WAVEFORMATEX &fmt = v->format;
    fmt.wFormatTag = floating ? WAVE_FORMAT_IEEE_FLOAT : WAVE_FORMAT_PCM;
    fmt.nChannels = static_cast<WORD>(channels);
    fmt.nSamplesPerSec = rate;
    fmt.wBitsPerSample = floating ? 32 : 16;
    fmt.nBlockAlign = fmt.nChannels * fmt.wBitsPerSample / 8;
    fmt.nAvgBytesPerSec = rate * fmt.nBlockAlign;
    HRESULT hr = d->engine->CreateSourceVoice(&v->source, &fmt, 0, XAUDIO2_DEFAULT_FREQ_RATIO,
                                               v.get(), nullptr, nullptr);
    if (FAILED(hr)) return hr;
    XAUDIO2_VOICE_DETAILS details{};
    v->source->GetVoiceDetails(&details);
    if (details.InputChannels != channels || details.InputSampleRate != rate) return E_UNEXPECTED;
    if (FAILED(hr = x5_voice_gain(v.get(), gain))) return hr;
    if (FAILED(hr = x5_voice_pause(v.get(), paused))) return hr;
    *out = v.release();
    return S_OK;
}
int32_t x5_voice_check(x5_voice *v, int32_t submit, x5_progress *out) {
    return v->check(submit, *out);
}
int32_t x5_voice_write(x5_voice *v, const void *data, uint32_t bytes) {
    if (!data || !bytes || bytes > v->available || bytes % v->format.nBlockAlign) return E_INVALIDARG;
    const auto *src = static_cast<const BYTE *>(data);
    try { v->pending.insert(v->pending.end(), src, src + bytes); }
    catch (...) { return E_OUTOFMEMORY; }
    v->available -= bytes;
    return S_OK;
}
int32_t x5_voice_pause(x5_voice *v, int32_t paused) {
    if (v->paused == bool(paused)) return S_OK;
    HRESULT hr = v->submit();
    if (FAILED(hr)) return hr;
    hr = paused ? v->source->Stop(0, XAUDIO2_COMMIT_NOW) : v->source->Start(0, XAUDIO2_COMMIT_NOW);
    if (SUCCEEDED(hr)) v->paused = paused;
    return hr;
}
int32_t x5_voice_gain(x5_voice *v, float gain) {
    HRESULT hr = v->source->SetVolume(gain, XAUDIO2_COMMIT_NOW);
    if (FAILED(hr)) return hr;
    float level{};
    v->source->GetVolume(&level);
    return level == gain ? S_OK : E_UNEXPECTED;
}
void x5_voice_close(x5_voice *v) { delete v; }
