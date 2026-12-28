//go:build bts319 && linux && amd64 && cgo

// SPDX-License-Identifier: MIT


#define _GNU_SOURCE
#include <stdint.h>
#include <stdlib.h>
#include <dlfcn.h>
#include <link.h>
#include <string.h>
#include "graphics_crt.h"

extern long x5_libc_random(void) __attribute__((noplt));
extern void x5_libc_srandom(unsigned) __attribute__((noplt));
__asm__(".symver x5_libc_random,random@GLIBC_2.2.5");
__asm__(".symver x5_libc_srandom,srandom@GLIBC_2.2.5");

static unsigned char armed;
static _Thread_local x5_crt_scope *owner;
#define X5_CRT_ENTRY __attribute__((visibility("default"),noinline,no_sanitize("address","thread","undefined")))
X5_CRT_ENTRY void srand(unsigned seed) {
	if (__atomic_load_n(&armed,__ATOMIC_RELAXED)) {
		x5_crt_scope *s=owner;
		uintptr_t pc=(uintptr_t)__builtin_extract_return_addr(__builtin_return_address(0));
		if (s && pc > s->getter && pc < s->end_pc) {
			s->seed=seed;
			s->phase = s->phase == X5_CRT_IDLE ? X5_CRT_SEEDED : X5_CRT_INVALID;
			return;
		}
	}
	x5_libc_srandom(seed);
}
X5_CRT_ENTRY int rand(void) {
	if (__atomic_load_n(&armed,__ATOMIC_RELAXED)) {
		x5_crt_scope *s=owner;
		uintptr_t pc=(uintptr_t)__builtin_extract_return_addr(__builtin_return_address(0));
		if (s && pc > s->getter && pc < s->end_pc) {
			if (s->phase != X5_CRT_SEEDED) {
				s->phase = X5_CRT_INVALID;
				return 0;
			}
			s->phase = X5_CRT_DRAWN;
			return x5_city_crt_seed_draw(s->token,s->seed);
		}
	}
	return (int)x5_libc_random();
}




static int imports(const struct link_map *map, const Elf64_Rela *rel, size_t bytes,
                   const Elf64_Sym *symbols, const char *names, unsigned *seen) {
	if ((!rel && bytes) || bytes % sizeof(*rel)) return 0;
	for (size_t i = 0; i < bytes / sizeof(*rel); ++i) {
		const unsigned type = ELF64_R_TYPE(rel[i].r_info);
		if (type != R_X86_64_JUMP_SLOT && type != R_X86_64_GLOB_DAT) continue;
		const char *name = names + symbols[ELF64_R_SYM(rel[i].r_info)].st_name;
		const int seed = !strcmp(name, "srand");
		if (!seed && strcmp(name, "rand")) continue;
		void *actual;
		memcpy(&actual, (const void *)(map->l_addr + rel[i].r_offset), sizeof(actual));
		if (actual != (seed ? (void *)srand : (void *)rand)) return 0;
		*seen |= seed ? 1u : 2u;
	}
	return 1;
}

static int sdk_imports(void *module, void *base) {
	struct link_map *map = NULL;
	if (dlinfo(module, RTLD_DI_LINKMAP, &map) || !map || map->l_addr != (uintptr_t)base) return 0;
	const Elf64_Sym *symbols = NULL;
	const char *names = NULL;
	const Elf64_Rela *rel = NULL, *plt = NULL;
	size_t bytes = 0, plt_bytes = 0;

	for (const Elf64_Dyn *d = map->l_ld; d->d_tag != DT_NULL; ++d) {
		switch (d->d_tag) {
		case DT_SYMTAB: symbols = (const Elf64_Sym *)d->d_un.d_ptr; break;
		case DT_STRTAB: names = (const char *)d->d_un.d_ptr; break;
		case DT_RELA: rel = (const Elf64_Rela *)d->d_un.d_ptr; break;
		case DT_RELASZ: bytes = d->d_un.d_val; break;
		case DT_JMPREL: plt = (const Elf64_Rela *)d->d_un.d_ptr; break;
		case DT_PLTRELSZ: plt_bytes = d->d_un.d_val; break;
		case DT_PLTREL: if (d->d_un.d_val != DT_RELA) return 0; break;
		}
	}
	unsigned seen = 0;
	return symbols && names && imports(map, rel, bytes, symbols, names, &seen) &&
	    imports(map, plt, plt_bytes, symbols, names, &seen) && seen == 3;
}

static int city_getter(void *base, uintptr_t getter, uintptr_t *end) {
	Dl_info info;
	void *extra = NULL;
	if (!getter || !dladdr1((void *)getter, &info, &extra, RTLD_DL_SYMENT) ||
	    info.dli_fbase != base || info.dli_saddr != (void *)getter || !info.dli_sname ||
	    strcmp(info.dli_sname, X5_CITY_EFFECT_GETTER) || !extra) return 0;
	const Elf64_Sym *sym = extra;
	if (ELF64_ST_TYPE(sym->st_info) != STT_FUNC || !sym->st_size ||
	    sym->st_size > UINTPTR_MAX - getter) return 0;
	*end = getter + sym->st_size;
	return 1;
}

int x5_crt_bound(void *module, void *base) {
	if (!module || !base) return 0;
	uintptr_t end;
	if (!city_getter(base, (uintptr_t)dlsym(module, X5_CITY_EFFECT_GETTER), &end)) return 0;
	Dl_info host, sd, rd, libc1, libc2;
	if (!dladdr((void *)x5_crt_enter, &host) || !dladdr((void *)srand, &sd) || !dladdr((void *)rand, &rd) ||
	    !dladdr((void *)x5_libc_srandom, &libc1) || !dladdr((void *)x5_libc_random, &libc2)) return 0;
	return sd.dli_fbase == host.dli_fbase && rd.dli_fbase == host.dli_fbase &&
	    libc1.dli_fbase == libc2.dli_fbase && libc1.dli_fbase != host.dli_fbase &&
	    dlvsym(RTLD_DEFAULT, "rand", "GLIBC_2.2.5") == (void *)rand &&
	    dlvsym(RTLD_DEFAULT, "srand", "GLIBC_2.2.5") == (void *)srand && sdk_imports(module, base);
}
int x5_crt_enter(x5_crt_scope *s, void *base, uintptr_t token) {
	if (!s || !base || !token || owner || !city_getter(base, s->getter, &s->end_pc) ||
	    __atomic_exchange_n(&armed, 1, __ATOMIC_ACQ_REL)) return 0;
	s->token = token;
	s->phase = X5_CRT_IDLE;
	owner=s;
	return 1;
}
int x5_crt_leave(x5_crt_scope *s) {
	if (!s || owner!=s) return 0;
	owner=NULL;
	__atomic_store_n(&armed,0,__ATOMIC_RELEASE);
	return s->phase == X5_CRT_IDLE || s->phase == X5_CRT_DRAWN;
}
