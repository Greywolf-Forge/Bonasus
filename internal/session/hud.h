#include "sdk_wide.h"
#pragma once
#include "bridge.h"
#include <stddef.h>
#ifdef __cplusplus
#include "CvGameCoreDLL.h"
class CvTalkingHeadMessage;
void x5_add_log_head(uintptr_t, void*, void*, PlayerTypes, const CvWString&, InterfaceMessageTypes, int);
void x5_show_head(uintptr_t, void *, void *, const CvTalkingHeadMessage &);
void x5_add_head(uintptr_t, void *, void *, PlayerTypes, bool, int,
                 const CvWString &, const char *, InterfaceMessageTypes,
                 const char *, ColorTypes, int, int, bool, bool, bool historyOnly=false, int questId=0);
extern "C" {
#endif
enum {
  X5_HUD_FORCE_READ,
  X5_HUD_FORCE_WRITE,
  X5_HUD_CLEAR_POPUPS,
  X5_HUD_FLUSH,
  X5_HUD_DIRTY_LOG,
  X5_HUD_TOGGLE_LOG,
  X5_HUD_SHOW_LOG,
  X5_HUD_CLEAR_EVENTS
};
typedef struct {
  int32_t recipient, force, turn, length, type, color, x, y, offscreen,
      onscreen;
  const x5_wide *text;
  size_t count;
  const char *sound, *icon;
} x5_hud_message;
typedef struct {
  x5_hud_message message;
  int32_t sender, target;
} x5_log_entry;
typedef struct { x5_log_entry *rows; size_t count; } x5_turn_log;
typedef struct {
  int32_t valid, duration;
  float x, y, plotSize;
} x5_hud_target_point;
int x5_hud_plot_v1(void *, void *, int, int, x5_hud_target_point *, x5_failure *);
int x5_turn_log_v2(void*,void*,int,x5_turn_log*,x5_failure*);
void x5_release_turn_log(x5_log_entry*);
enum { X5_HUD_ARCHIVE = 1, X5_HUD_SHOWN = 2 };
int x5_hud_target(uintptr_t, int, int, int, size_t, int);
int x5_hud_add(uintptr_t, x5_hud_message *, int, int, int, int);
int x5_hud_control(uintptr_t, int, int);
void x5_hud_show(uintptr_t, x5_hud_message *);
#ifdef __cplusplus
}
#endif
