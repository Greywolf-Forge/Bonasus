#ifndef X5_GAMECORE_ABI_H
#define X5_GAMECORE_ABI_H
#include <stdint.h>
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif


#ifdef _WIN32
typedef uintptr_t x5_file;
#else
typedef int x5_file;
#endif
typedef struct x5_core x5_core;
typedef struct {
    uint16_t host_cw, sdk_cw, callback_cw, restored_cw;
    uint32_t host_mxcsr, callback_mxcsr, restored_mxcsr;
} x5_fpu;
typedef struct {
    uint64_t major, minor, inode;
} x5_mapping;
x5_core *x5_v1_open(x5_file fd, x5_mapping *mapped, char *error, size_t size);
void *x5_v1_handle(x5_core *);
void *x5_v1_base(x5_core *);
int x5_v1_random_create(x5_core *, char *, size_t);
int x5_v1_random_read(x5_core *, uintptr_t, x5_fpu *, char *, size_t);
int x5_v1_random_seed(x5_core *, uint32_t *, char *, size_t);
int x5_v1_random_write(x5_core *, uintptr_t, x5_fpu *, char *, size_t);
int x5_v1_close(x5_core *, char *, size_t);
int x5GoTransfer(uintptr_t token, void *bytes, size_t length, int writing);
#ifdef __cplusplus
}
#endif
#endif
