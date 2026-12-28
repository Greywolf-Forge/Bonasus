#pragma once
#include "window.h"
#ifdef __cplusplus
extern "C" {
#endif
int x5_cursor_image(x5_window *, int, int, int, int, const uint32_t *,
                    uint64_t *, x5_win_error *);
int x5_cursor_sequence(x5_window *, const uint64_t *, const uint32_t *, int,
                       const char *, uint64_t *, x5_win_error *);
int x5_cursor_define(x5_window *, uint64_t, x5_win_error *);
int x5_cursor_hidden(x5_window *, int, x5_win_error *);
typedef struct {
  int x, y;
  uint16_t width, height, xhot, yhot;
  const unsigned long *pixels;
  void *storage;
} x5_cursor_reading;
int x5_cursor_read(x5_window *, x5_cursor_reading *, x5_win_error *);
void x5_cursor_read_free(void *);
int x5_cursor_free(x5_window *, uint64_t);
#ifdef __cplusplus
}
#endif
