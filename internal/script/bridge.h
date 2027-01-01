#pragma once
#include <stdint.h>
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
struct x5_python;
enum { X5_TAB_ID, X5_TAB_VALUE_ID, X5_TAB_SECTION_ID, X5_TAB_SECTION_VALUE_ID, X5_TAB_FLOAT_ID };
typedef struct { char message[1024]; int script; } x5_python_failure;
struct x5_python *x5_python_start_v1(void *provider, void *base, const char *bootstrap, const char *application_executable, x5_python_failure *failure);
int x5_python_error_popup_v1(struct x5_python *p, const char *text, x5_python_failure *failure);
int x5_python_close_v1(struct x5_python *p, x5_python_failure *failure);
typedef struct { char *origin; void *data; size_t size; char *failure; } x5_python_source;
int x5_go_python_source(uintptr_t token, char *name, x5_python_source *out);
int x5_python_bind_v1(struct x5_python *p, uintptr_t resolver, const char *documents,
                      const char *script_cache, const char *fingerprint, x5_python_failure *failure);
enum { X5_PY_SCALAR,X5_PY_VECTOR,X5_PY_VOID,X5_PY_WIDE,X5_PY_RAW_WIDE,X5_PY_NARROW,X5_PY_BYTES,X5_PY_FLOATS };
typedef struct {int32_t kind,number; float real; const char *text; size_t length;} x5_contact_arg;
int x5_contact_args_v1(int32_t,const x5_contact_arg*,size_t,void**,x5_python_failure*);
int x5_map_index_args_v1(const int32_t*,size_t,void**,x5_python_failure*);
int x5_python_raw_wide_args_v1(struct x5_python*,const uint16_t*,size_t,void**,x5_python_failure*);
void x5_map_release_args_v1(void*);
enum { X5_CITY_NO_EVENT, X5_CITY_LOST, X5_CITY_ACQUIRED, X5_CITY_FOUNDED, X5_CITY_RESET };
typedef struct { void *city; int32_t event,x,y,previous,owner; } x5_city_event;
int x5_python_city_event_v1(void*,void*,void*,x5_city_event*,x5_python_failure*);
int x5_python_city_detach_v1(void*,void**,x5_python_failure*);
int x5_python_city_attach_v1(void*,void*,x5_python_failure*);
int x5_python_invoke_sdk_v1(struct x5_python*,const char*,const char*,void*,int,int*,int*,int32_t*,int32_t**,size_t*,x5_python_failure*);
int x5_python_module_exists_v1(struct x5_python*,const char*,int,int*,x5_python_failure*);
int x5_python_map_bind_v1(struct x5_python*,uintptr_t,x5_python_failure*);
int x5_go_map_default(uintptr_t);
int x5_go_progress_text(uintptr_t,char*);
int x5_python_log(uintptr_t,int,char*,size_t,char**);
int x5_scenario_phase_v1(struct x5_python*,const char*,const char*,x5_python_failure*);
int x5_python_scenario_read_v1(struct x5_python*,const char*,const void*,size_t,char**,x5_python_failure*);
int x5_python_state_v1(struct x5_python *,int,const void *,size_t,void **,size_t *,x5_python_failure *);
int x5_python_application_streams_v1(struct x5_python *,int,x5_python_failure*);
typedef struct { float zoom,turn,pitch; int32_t visibility,globe,no_tech_splash,city_tab,main_menu; } x5_view;
int x5_script_text_width(uintptr_t,char*,size_t,int32_t*,char**);
int x5_script_help(uintptr_t,char**,int32_t*,char**);
int x5_script_hud_query(uintptr_t,char*,int32_t,int32_t,int32_t*,int32_t*,char**);
int x5_script_view(uintptr_t,x5_view *);
int x5_script_key_down(uintptr_t,int32_t,uint32_t);
int x5_script_borrow_camera_zoom(uintptr_t,uintptr_t*,char**);
int x5_script_camera_zoom(uintptr_t,float,char**);
void x5_script_release_camera_zoom(uintptr_t);
int x5_script_set_visibility(uintptr_t,int32_t);
int x5_script_set_city_tab(uintptr_t,int32_t);
int x5_script_narrow(uintptr_t,char*,char**,char**);
int x5_script_globe_layers(uintptr_t,char**,char**);
int x5_script_globe_option_name(uintptr_t,int32_t,int32_t,char**,size_t*,char**);
int x5_script_selection_ready(uintptr_t,int);
int x5_python_view_bind_v1(struct x5_python*,uintptr_t,x5_python_failure*);
int x5_python_import_v1(struct x5_python *p, const char *module, x5_python_failure *failure);
enum { X5_TX_INT, X5_TX_STR, X5_TX_FLOAT };
typedef struct {int32_t kind,number; float real; const char *text; size_t size;} x5_pytext_arg;
int x5_go_python_object_text(uintptr_t,char*,int,int32_t,char**);
int x5_go_python_text(uintptr_t catalog, char *name, x5_pytext_arg *,size_t,int symbol,char **output);
int x5_python_text_bind_v1(struct x5_python *p, uintptr_t catalog,x5_python_failure *f);
int x5_python_text_read_v1(struct x5_python *p,const char *module,const char *instance,const char *key,x5_pytext_arg*,size_t,char **output,x5_python_failure *f);
enum {X5_UI_NONE,X5_UI_BOOL,X5_UI_INT,X5_UI_TEXT,X5_UI_ROWS,X5_UI_FLOAT,X5_UI_BYTES,X5_UI_UINT,X5_UI_PLOT};
typedef struct { int32_t x,y; float point[3]; } x5_gfc_plot;
typedef struct x5_gfc_arg { int kind; int32_t n; double real; const char *text; size_t size; const struct x5_gfc_arg *rows; } x5_gfc_arg;
int x5_script_focus_city(uintptr_t,int32_t,int32_t,char**);
enum { X5_AUDIO_PLAY2, X5_AUDIO_PLAY3, X5_AUDIO_IS2, X5_AUDIO_IS3,
       X5_AUDIO_VOLUME, X5_AUDIO_POSITION, X5_AUDIO_DESTROY };
int x5_script_audio(uintptr_t,int,int32_t,int32_t,float,float,float,int32_t*,char**);
int x5_script_soundtrack(uintptr_t,int32_t,char**);
int x5_go_tabs(uintptr_t token,uint64_t id,char *method,x5_gfc_arg *args,size_t count,uint64_t *result,double *real,char **value,char **error);
int x5_python_tabs_bind_v1(struct x5_python*,uintptr_t,const char*,const char*,x5_python_failure*);
int x5_python_profile_v1(struct x5_python *,const char *,uintptr_t,x5_python_failure *);
int x5_python_scalar_v1(struct x5_python *,const char *,const char *,const int64_t *,size_t,char **,x5_python_failure *);
int x5_python_member_v1(struct x5_python *p, const char *module, const char *attribute, const int64_t *values, size_t count, int call, int64_t *value, x5_python_failure *failure);
#ifdef __cplusplus
}
#endif
