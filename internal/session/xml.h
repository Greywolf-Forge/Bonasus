#pragma once
#include "bridge.h"
#ifdef __cplusplus
class CvDLLXmlIFaceBase;
CvDLLXmlIFaceBase *x5_xml_interface_create(uintptr_t owner);
void x5_xml_interface_destroy(CvDLLXmlIFaceBase *iface);
extern "C" {
#endif
int x5_load_defines_v1(void *module,void *base,char *filename,x5_failure *err);
int x5_get_define_int_v1(void *module,void *base,char *key,int32_t *value,x5_failure *err);
#ifdef __cplusplus
}
#endif
