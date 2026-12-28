//go:build libgodot && cgo

// SPDX-License-Identifier: MIT
#include "font_windows.h"
#define WIN32_LEAN_AND_MEAN
#define NOMINMAX
#include <windows.h>
#include <dwrite.h>
#include <wrl/client.h>
#include <cstring>

namespace {
using Microsoft::WRL::ComPtr;

struct DeviceFont {
    HDC dc = CreateCompatibleDC(nullptr);
    HFONT font = nullptr;
    HGDIOBJ previous = nullptr;
    ~DeviceFont() {
        if (previous) SelectObject(dc, previous);
        if (font) DeleteObject(font);
        if (dc) DeleteDC(dc);
    }
};




HRESULT resolve(HDC dc, x5_font_match &out) {
    ComPtr<IDWriteFactory> factory;
    HRESULT hr = DWriteCreateFactory(DWRITE_FACTORY_TYPE_SHARED, __uuidof(IDWriteFactory),
                                     reinterpret_cast<IUnknown **>(factory.GetAddressOf()));
    if (FAILED(hr)) return hr;
    ComPtr<IDWriteGdiInterop> interop;
    if (FAILED(hr = factory->GetGdiInterop(&interop))) return hr;
    ComPtr<IDWriteFontFace> face;
    if (FAILED(hr = interop->CreateFontFaceFromHdc(dc, &face))) return hr;
    UINT32 count = 0;
    if (FAILED(hr = face->GetFiles(&count, nullptr))) return hr;
    if (count != 1) return DWRITE_E_FILEFORMAT;
    ComPtr<IDWriteFontFile> file;
    if (FAILED(hr = face->GetFiles(&count, file.GetAddressOf()))) return hr;
    ComPtr<IDWriteFontFileLoader> loader;
    if (FAILED(hr = file->GetLoader(&loader))) return hr;
    ComPtr<IDWriteLocalFontFileLoader> local;
    if (FAILED(hr = loader.As(&local))) return hr;
    const void *key = nullptr;
    UINT32 bytes = 0, length = 0;
    if (FAILED(hr = file->GetReferenceKey(&key, &bytes))) return hr;
    if (FAILED(hr = local->GetFilePathLengthFromKey(key, bytes, &length))) return hr;
    if (!length || length >= ARRAYSIZE(out.file)) return HRESULT_FROM_WIN32(ERROR_BAD_PATHNAME);
    static_assert(sizeof(WCHAR) == sizeof(uint16_t) && LF_FACESIZE == X5_FONT_FAMILY);
    if (FAILED(hr = local->GetFilePathFromKey(key, bytes, reinterpret_cast<WCHAR *>(out.file), length + 1))) return hr;
    LOGFONTW physical{};
    if (FAILED(hr = interop->ConvertFontFaceToLOGFONT(face.Get(), &physical))) return hr;
    std::memcpy(out.family, physical.lfFaceName, sizeof(out.family));
    out.index = face->GetIndex();
    const auto simulated = face->GetSimulations();
    out.bold = physical.lfWeight >= FW_BOLD && !(simulated & DWRITE_FONT_SIMULATIONS_BOLD);
    out.italic = physical.lfItalic && !(simulated & DWRITE_FONT_SIMULATIONS_OBLIQUE);
    return S_OK;
}
}

extern "C" int32_t x5_device_font(const uint16_t *family, int32_t size, int32_t weight,
                                  int32_t italic, x5_font_match *out) {
    DeviceFont device;
    if (!device.dc) return E_FAIL;
    device.font = CreateFontW(-size, 0, 0, 0, weight, italic, FALSE, FALSE, ANSI_CHARSET,
                              OUT_TT_ONLY_PRECIS, CLIP_DEFAULT_PRECIS, DEFAULT_QUALITY,
                              DEFAULT_PITCH | FF_DONTCARE, reinterpret_cast<const WCHAR *>(family));
    if (!device.font) return E_FAIL;
    device.previous = SelectObject(device.dc, device.font);
    if (!device.previous) return E_FAIL;
    return resolve(device.dc, *out);
}
