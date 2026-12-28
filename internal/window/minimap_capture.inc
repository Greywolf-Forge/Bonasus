#include "minimap_capture.h"
extern "C" int x5_capture_ready(x5_window* w,void* viewport,int* out,x5_win_error* e) {
 return attempt(e,[&] {
   x5_window::Value rid(*w),mode(*w);
   w->run(viewport,"get_viewport_rid",nullptr,0,rid);
   const GDExtensionConstVariantPtr args[]{rid.data};
   w->run(w->service("RenderingServer"),"viewport_get_update_mode",args,1,mode);
   *out=int_result(*w,mode)==0;
 });
}
extern "C" int x5_capture_pixels(x5_window* w,void* viewport,int width,int height,
                  x5_capture_plane* plane,x5_win_error* e) {
 return attempt(e,[&] {
   require(plane && !plane->storage,"invalid viewport readback destination");
   require(width>0 && height>0 && size_t(width)<=SIZE_MAX/16/size_t(height),
       "invalid viewport readback extent");
   x5_window::Value loop(*w),root(*w),tex(*w),image(*w),iw(*w),ih(*w),original(*w),format(*w),converted(*w),actual(*w);


   if(!viewport) {
     w->run(w->service("Engine"),"get_main_loop",nullptr,0,loop);
     w->run(as_object(*w,loop),"get_root",nullptr,0,root);
     viewport=as_object(*w,root);
   }
   w->run(viewport,"get_texture",nullptr,0,tex);
   w->run(as_object(*w,tex),"get_image",nullptr,0,image);
   auto* im=as_object(*w,image);
   w->run(im,"get_width",nullptr,0,iw); w->run(im,"get_height",nullptr,0,ih);
   require(int_result(*w,iw)==width && int_result(*w,ih)==height,"viewport readback extent changed");
   w->run(im,"get_format",nullptr,0,original);
   const int original_format=int_result(*w,original);


   const int packed_format=(original_format==11 || original_format==15) ? 11 : 5;
   mesh_int(*w,format,packed_format);
   const GDExtensionConstVariantPtr convert[]{format.data};
   w->run(im,"convert",convert,1,converted);
   w->run(im,"get_format",nullptr,0,actual);
   require(int_result(*w,actual)==packed_format,"viewport image conversion failed");


   auto storage=std::make_unique<x5_window::Value>(*w);
   auto& bytes=*storage;
   w->run(im,"get_data",nullptr,0,bytes);
   require(w->type(bytes.data)==GDEXTENSION_VARIANT_TYPE_PACKED_BYTE_ARRAY,"Godot image has no packed pixel plane");
   x5_window::Name method(*w,"size");
   x5_window::Value count(*w);
   GDExtensionCallError err{};
   w->call(bytes.data,method.data,nullptr,0,count.data,&err);
   count.live=true;
   const size_t expected=size_t(width)*size_t(height)*(packed_format==11 ? 16 : 4);
   require(err.error==GDEXTENSION_CALL_OK && uint64_t(int_result(*w,count))==expected,"unexpected viewport image byte count");
   auto get=w->symbol<GDExtensionInterfaceVariantGetPtrInternalGetter>("variant_get_ptr_internal_getter")(GDEXTENSION_VARIANT_TYPE_PACKED_BYTE_ARRAY);
   require(get,"viewport image storage getter unavailable");
   auto source=w->symbol<GDExtensionInterfacePackedByteArrayOperatorIndexConst>("packed_byte_array_operator_index_const")(get(bytes.data),0);
   require(source,"empty viewport renderer readback");
   *plane={source,expected,original_format,packed_format,storage.release()};
 });
}

extern "C" void x5_capture_drop(x5_capture_plane* plane) {
 delete static_cast<x5_window::Value*>(plane->storage);
 *plane={};
}
