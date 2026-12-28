#pragma once
#include "text.h"
#include "text_contract.hpp"
#include "../gamecore/environment.hpp"
#include <cstdlib>
#include <memory>
#include <vector>

inline int32_t x5_typed_text(uintptr_t owner,const x3textabi::Request *r) noexcept {
    using namespace x3textabi;
    auto reject=[owner](const char *reason,Status status) noexcept {
        x5abi::HostCallback host;
        x5_text_reject(owner,const_cast<char*>(reason));
        return static_cast<int32_t>(status);
    };
    if (!r || reinterpret_cast<uintptr_t>(r)%alignof(Request) || r->abi!=version || r->bytes!=sizeof(Request))
        return reject("invalid native text request layout",bad_contract);
    if ((!r->key && r->key_length) || reinterpret_cast<uintptr_t>(r->key)%alignof(wchar_t) || r->key_length>max_units)
        return reject("invalid native text key span",bad_request);
    if (r->count>max_arguments || (r->count && (!r->arguments || reinterpret_cast<uintptr_t>(r->arguments)%alignof(Argument))))
        return reject("invalid native text argument span",bad_request);
    if (!r->output || !r->write || r->output_limit>max_units || (r->flags & ~printf_literal))
        return reject("invalid native text output contract",bad_request);
    try {
        std::vector<x5_text_arg> arguments;
        arguments.reserve(r->count);
        uint64_t units=0;
        for (uint32_t i=0;i<r->count;i++) {
            const auto &arg=r->arguments[i];
            if (arg.reserved || (arg.flags & ~null_string))
                return reject("invalid SDK text argument flags",bad_contract);
            if (arg.kind==integer) {
                if (arg.flags || arg.data || arg.length) return reject("invalid SDK integer payload",bad_type);
            } else if (arg.kind==wide || arg.kind==latin1) {
                if (arg.value || arg.length>max_units-units || (!arg.data && arg.length) ||
                    ((arg.flags & null_string) && (arg.data || arg.length)) ||
                    (arg.kind==wide && reinterpret_cast<uintptr_t>(arg.data)%alignof(wchar_t)))
                    return reject("invalid SDK string span",bad_type);
                units+=arg.length;
            } else return reject("unrecognized SDK text argument kind",bad_type);
            arguments.push_back({arg.kind,arg.flags,arg.value,arg.data,arg.length});
        }
        x5_wide *result{};
        size_t length{};
        {
            x5abi::HostCallback host;
            auto *key=reinterpret_cast<x5_wide*>(const_cast<wchar_t*>(r->key ? r->key : L""));
            if (!x5_text_format(owner,key,r->key_length,arguments.data(),arguments.size(),r->flags,r->output_limit,&result,&length))
                return format_error;
        }
        std::unique_ptr<x5_wide,decltype(&std::free)> owned(result,std::free);
        if (r->write(r->output,reinterpret_cast<wchar_t*>(result),length)!=ok)
            return reject("SDK rejected translated text",output_failure);
        return ok;
    } catch (...) {return reject("native text marshalling failed",output_failure);}
}
