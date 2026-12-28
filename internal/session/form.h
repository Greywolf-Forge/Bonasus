#include "sdk_wide.h"
#pragma once
#include "popup.h"
#ifdef __cplusplus
extern "C" {
#endif
enum {X5_FORM_HEADER,X5_FORM_BODY,X5_FORM_STYLE,X5_FORM_TYPE,X5_FORM_BUTTON,
      X5_FORM_SEPARATOR,X5_FORM_IMAGE,X5_FORM_LAUNCH,X5_FORM_DYING,X5_FORM_CANCEL,X5_FORM_EDIT,
      X5_FORM_CHECKS,X5_FORM_CHECK_TEXT,X5_FORM_CHECK_STATE};
typedef struct {
    int op, id, flags, layout, widget, data1, data2, option;
    const x5_wide *text,*help;
    size_t count,help_count;
    const char *art,*name;
} x5_form_field;
int x5_form_write(uintptr_t,void*,x5_form_field*);
void* x5_form_info(uintptr_t,size_t);
int x5_form_immediate(uintptr_t,void*,void*,int);
int x5_immediate_copy(void*,void*,void*,x5_popup_call*,x5_failure*);
int x5_make_menu_v1(void*,void*,x5_popup_call*,x5_failure*);
int x5_form_launch_v1(void*,void*,x5_popup_call*,int*,x5_failure*);
int x5_active_minimize_popups(void*,void*,int*,x5_failure*);
int x5_form_focus_v1(void*,void*,x5_popup_call*,x5_failure*);
typedef struct { int32_t group; size_t length; } x5_form_edit_v1;
typedef struct { int32_t group,bits; } x5_form_check_v1;
int x5_form_reply_v3(void*,void*,x5_popup_call*,int32_t,const x5_form_edit_v1*,size_t,
                     const x5_wide*,size_t,const x5_form_check_v1*,size_t,x5_failure*);
#ifdef __cplusplus
}
#endif
