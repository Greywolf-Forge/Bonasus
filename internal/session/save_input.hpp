#pragma once
#include "init_save.h"
#include "../gamecore/environment.hpp"
#include "CvGameCoreDLL.h"
#include "FDataStreamBase.h"
#include "../gamecore/stream.hpp"
#include <cstdlib>
#include <cstring>
#include <limits>
#include <memory>
#include <stdexcept>

namespace x5save {
class Input final : public x5abi::Stream {
    uintptr_t owner_;
    void unsupported() override {throw std::runtime_error("unexpected SDK save stream method");}
    void transfer(void *dest, size_t bytes, bool writing, bool booleans) override {
        if (writing) unsupported();
        x5abi::HostCallback host;
        if (!x5_save_bytes(owner_,dest,bytes,booleans)) throw std::runtime_error("SDK primitive read failed");
    }
    template<class S> unsigned field(S& out,bool wide) {
        void *data{};
        size_t n{};
        uint32_t units{};
        {
            x5abi::HostCallback host;
            if (!x5_save_string(owner_,wide,&data,&n,&units)) throw std::runtime_error("SDK string read failed");
        }
        std::unique_ptr<void,decltype(&std::free)> release(data,std::free);
        out.resize(n);
        if (n) std::memcpy(out.data(),data,n*sizeof(typename S::value_type));
        return units;
    }
    template<class S> unsigned strings(int count,S *out,bool wide) {
        if (count<0 || (count && !out)) unsupported();
        uint64_t total{};
        for (int i=0;i<count;++i) total+=field(out[i],wide);
        if (total>std::numeric_limits<unsigned>::max()) throw std::runtime_error("SDK string array wire length overflow");
        return static_cast<unsigned>(total);
    }
public:
    explicit Input(uintptr_t owner):owner_(owner){}
    char* ReadString() override {
        std::string text;
        field(text,false);
        auto buffer=std::make_unique<char[]>(text.size()+1);
        std::memcpy(buffer.get(),text.c_str(),text.size()+1);
        return buffer.release();
    }
    wchar_t *ReadWideString() override {
        std::wstring text;
        field(text,true);
        auto buffer=std::make_unique<wchar_t[]>(text.size()+1);
        std::memcpy(buffer.get(),text.c_str(),(text.size()+1)*sizeof(wchar_t));
        return buffer.release();
    }
    unsigned ReadString(std::string& out) override {return field(out,false);}
    unsigned ReadString(std::wstring& out) override {return field(out,true);}
    unsigned ReadString(int n,std::string out[]) override {return strings(n,out,false);}
    unsigned ReadString(int n,std::wstring out[]) override {return strings(n,out,true);}
    void contribute(const CvWString& v) {
        x5abi::HostCallback host;
        auto *data=reinterpret_cast<x5_wide*>(const_cast<wchar_t*>(v.data()));
        if (!x5_save_wide_field(owner_,data,v.size())) throw std::runtime_error("SDK checksum contribution failed");
    }
};
}
