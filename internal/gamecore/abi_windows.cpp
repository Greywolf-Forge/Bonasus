//go:build windows && amd64 && cgo && bts319 && !x5modules



static_assert(sizeof(void*) == 8 && sizeof(long) == 4 && sizeof(wchar_t) == 2);
#include "abi.cc"
