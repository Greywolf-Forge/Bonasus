#pragma once
#include <stdint.h>
#include <stddef.h>
#ifdef __cplusplus
extern "C" {
#endif
uintptr_t x5_xml_create(uintptr_t owner);
void x5_xml_destroy(uintptr_t cursor);
int x5_xml_op(uintptr_t cursor, int operation, char *arg);
char *x5_xml_string(uintptr_t cursor, int kind);
int x5_xml_number(uintptr_t cursor, int kind, int64_t *integral, double *floating);
char *x5_enum_files(uintptr_t owner, char *pattern, size_t *length);
int x5_host_modular(uintptr_t owner);
void x5_sdk_message(uintptr_t owner, char *title, char *message, int modal);
#ifdef __cplusplus
}
#endif
enum x5_xml_operation { X5_LOAD=1, X5_LOCATE, X5_NEXT, X5_PREV, X5_CHILD, X5_PARENT,
  X5_CHILD_BY_TAG, X5_IS_COMMENT, X5_CHILD_COUNT, X5_SIBLING_COUNT, X5_FIRST_BY_TAG,
  X5_NEXT_BY_TAG, X5_CHILDREN_BY_TAG, X5_ELEMENTS_BY_TAG, X5_MAP_CHILDREN };
enum x5_xml_string_kind { X5_TEXT=1, X5_DATATYPE, X5_TAG, X5_RAW_TEXT, X5_NODE_TEXT };
enum x5_xml_number_kind { X5_INT=1, X5_UINT, X5_BOOL, X5_FLOAT };
