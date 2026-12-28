// SPDX-License-Identifier: MIT
#pragma once
#if !defined(__x86_64__)
#error The SDK trampoline requires the AMD64 instruction set
#endif




static_assert(sizeof(void *) == 8);
#if defined(_WIN32)
#define X5_TRAMPOLINE(table, name, index) \
    asm(".text\n.globl " #name "\n.def " #name "; .scl 2; .type 32; .endef\n" \
        #name ":\n jmp *" #table "+" #index "*8(%rip)\n");
#elif defined(__ELF__)
#define X5_TRAMPOLINE(table, name, index) \
    asm(".pushsection .text\n.hidden " #name "\n.globl " #name "\n.type " #name ",@function\n" \
        #name ":\n jmp *" #table "+" #index "*8(%rip)\n.size " #name ", .-" #name "\n.popsection");
#else
#error Missing object format for AMD64 SDK trampoline
#endif
