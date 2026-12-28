//go:build cgo

// SPDX-License-Identifier: MIT
#define NOMINMAX
#include <windows.h>
#include <mmdeviceapi.h>
#include <wrl/client.h>
#include <initguid.h>
#include <functiondiscoverykeys_devpkey.h>
#include <memory>
#include <string>
#include <vector>
#include "endpoints.h"

using Microsoft::WRL::ComPtr;
static_assert(sizeof(wchar_t) == sizeof(uint16_t));

struct x5_endpoints {
    struct endpoint {
        std::wstring id, description;
        bool primary;
    };
    std::vector<endpoint> rows[2];
};

namespace {
HRESULT device_id(IMMDevice *d, std::wstring &id) {
    LPWSTR raw{};
    HRESULT hr = d->GetId(&raw);
    if (FAILED(hr)) return hr;
    std::unique_ptr<WCHAR, decltype(&CoTaskMemFree)> guard(raw, CoTaskMemFree);
    if (!raw || !*raw) return E_UNEXPECTED;
    id.assign(raw);
    return S_OK;
}
HRESULT default_id(IMMDeviceEnumerator *list, EDataFlow flow, std::wstring &id) {
    ComPtr<IMMDevice> current;
    HRESULT hr = list->GetDefaultAudioEndpoint(flow, eMultimedia, current.GetAddressOf());
    if (hr == HRESULT_FROM_WIN32(ERROR_NOT_FOUND)) return S_OK;
    return FAILED(hr) ? hr : device_id(current.Get(), id);
}
struct property {
    PROPVARIANT value{};
    ~property() { PropVariantClear(&value); }
};
HRESULT capture_direction(IMMDeviceEnumerator *list, EDataFlow flow, std::vector<x5_endpoints::endpoint> &rows) {
    std::wstring before, after;
    HRESULT hr = default_id(list, flow, before);
    if (FAILED(hr)) return hr;
    ComPtr<IMMDeviceCollection> devices;
    hr = list->EnumAudioEndpoints(flow, DEVICE_STATE_ACTIVE, devices.GetAddressOf());
    if (FAILED(hr)) return hr;
    UINT count{};
    if (FAILED(hr = devices->GetCount(&count))) return hr;
    bool found_default = false;
    for (UINT i = 0; i < count; ++i) {
        ComPtr<IMMDevice> d;
        if (FAILED(hr = devices->Item(i, d.GetAddressOf()))) return hr;
        std::wstring id;
        if (FAILED(hr = device_id(d.Get(), id))) return hr;
        ComPtr<IPropertyStore> props;
        if (FAILED(hr = d->OpenPropertyStore(STGM_READ, props.GetAddressOf()))) return hr;
        property name;
        if (FAILED(hr = props->GetValue(PKEY_Device_FriendlyName, &name.value))) return hr;
        if (name.value.vt != VT_LPWSTR || !name.value.pwszVal || !*name.value.pwszVal) return E_UNEXPECTED;
        for (auto &row : rows) if (row.id == id) return E_UNEXPECTED;
        found_default |= before == id;
        rows.push_back({id, name.value.pwszVal, before == id});
    }
    if (FAILED(hr = default_id(list, flow, after))) return hr;
    if (before != after || (!before.empty() && !found_default)) return HRESULT_FROM_WIN32(ERROR_RETRY);
    return S_OK;
}

HRESULT capture_endpoints(x5_endpoints **out) {
    auto snapshot = std::make_unique<x5_endpoints>();
    ComPtr<IMMDeviceEnumerator> list;
    HRESULT hr = CoCreateInstance(__uuidof(MMDeviceEnumerator), nullptr, CLSCTX_INPROC_SERVER,
                                  IID_PPV_ARGS(list.GetAddressOf()));
    if (FAILED(hr)) return hr;
    if (FAILED(hr = capture_direction(list.Get(), eRender, snapshot->rows[0]))) return hr;
    if (FAILED(hr = capture_direction(list.Get(), eCapture, snapshot->rows[1]))) return hr;
    *out = snapshot.release();
    return S_OK;
}
}


int32_t x5_audio_endpoints(x5_endpoints **out) {
    HRESULT init = CoInitializeEx(nullptr, COINIT_APARTMENTTHREADED);
    if (FAILED(init) && init != RPC_E_CHANGED_MODE) return init;
    HRESULT hr;
    try { hr = capture_endpoints(out); }
    catch (...) { hr = E_OUTOFMEMORY; }
    if (SUCCEEDED(init)) CoUninitialize();
    return hr;
}
uint32_t x5_audio_count(const x5_endpoints *d, int32_t capture) {
    return static_cast<uint32_t>(d->rows[capture].size());
}
void x5_audio_endpoint(const x5_endpoints *d, int32_t capture, uint32_t i, x5_endpoint *out) {
    const auto &row = d->rows[capture][i];
    out->id = reinterpret_cast<const uint16_t *>(row.id.data());
    out->description = reinterpret_cast<const uint16_t *>(row.description.data());
    out->id_units = static_cast<uint32_t>(row.id.size());
    out->description_units = static_cast<uint32_t>(row.description.size());
    out->is_default = row.primary;
}
void x5_audio_release_endpoints(x5_endpoints *d) { delete d; }




int32_t x5_audio_default_render(void) {
    ComPtr<IMMDeviceEnumerator> list;
    HRESULT hr = CoCreateInstance(__uuidof(MMDeviceEnumerator), nullptr, CLSCTX_INPROC_SERVER,
                                  IID_PPV_ARGS(list.GetAddressOf()));
    if (FAILED(hr)) return hr;
    ComPtr<IMMDevice> current;
    return list->GetDefaultAudioEndpoint(eRender, eMultimedia, current.GetAddressOf());
}
