int formField(CvPopup *popup,x5_form_field f) {
    x5abi::HostCallback host;
    return x5_form_write(owner,popup,&f);
}
void formText(CvPopup *popup,int op,const CvWString &text,unsigned flags,const char *name=nullptr,const CvWString *help=nullptr) {
    x5_form_field f{}; f.op=op; f.flags=flags; f.name=name;
    f.text=reinterpret_cast<const x5_wide*>(text.c_str()); f.count=text.size();
    if(help){f.help=reinterpret_cast<const x5_wide*>(help->c_str());f.help_count=help->size();}
    formField(popup,f);
}
void formButton(CvPopup *popup,const CvWString &text,const char *art,int id,int type,int a,int b,bool option,int layout,unsigned flags){
    x5_form_field f{};f.op=X5_FORM_BUTTON;f.id=id;f.widget=type;f.data1=a;f.data2=b;
    f.option=option;f.layout=layout;f.flags=flags;f.art=art;
    f.text=reinterpret_cast<const x5_wide*>(text.c_str());f.count=text.size();
    formField(popup,f);
}
int formValue(CvPopup*popup,int op,int id=0,const char *name=nullptr,int flags=0,int option=0) {
    x5_form_field f{};f.op=op;f.id=id;f.name=name;f.flags=flags;f.option=option;
    return formField(popup,f);
}

void formImage(CvPopup *popup,const char *art,int width,int height,const CvWString &help) {
    x5_form_field f{};f.op=X5_FORM_IMAGE;f.art=art;f.data1=width;f.data2=height;
    f.help=reinterpret_cast<const x5_wide*>(help.c_str());f.help_count=help.size();
    formField(popup,f);
}

void formChecks(CvPopup *popup,int count,int group,int widget,int layout) {
    x5_form_field f{};
    f.op=X5_FORM_CHECKS; f.id=group; f.data1=count; f.widget=widget; f.layout=layout;
    formField(popup,f);
}
void formCheckText(CvPopup *popup,int index,const CvWString &text,int group,const CvWString &help) {
    x5_form_field f{};
    f.op=X5_FORM_CHECK_TEXT; f.id=group; f.data1=index;
    f.text=reinterpret_cast<const x5_wide*>(text.c_str()); f.count=text.size();
    f.help=reinterpret_cast<const x5_wide*>(help.c_str()); f.help_count=help.size();
    formField(popup,f);
}
void formCheckState(CvPopup *popup,int index,bool checked,int group) {
    x5_form_field f{};
    f.op=X5_FORM_CHECK_STATE; f.id=group; f.data1=index; f.option=checked;
    formField(popup,f);
}

void formEdit(CvPopup *popup, const CvWString &text, const CvWString &help,
              int group, int widget, int layout, unsigned preferred, unsigned maximum) {
    x5_form_field f{};
    f.op=X5_FORM_EDIT; f.id=group; f.widget=widget; f.layout=layout;
    f.data1=preferred; f.data2=maximum;
    f.text=reinterpret_cast<const x5_wide*>(text.c_str()); f.count=text.size();
    f.help=reinterpret_cast<const x5_wide*>(help.c_str()); f.help_count=help.size();
    formField(popup,f);
}

void showDetailsForm(ButtonPopupTypes kind, bool passwordOnly) {
    auto ctor=x5info::symbol<void(*)(CvPopupInfo*,ButtonPopupTypes,int,int,int,int,bool,bool)>(
        module,base,"_ZN11CvPopupInfoC1E16ButtonPopupTypesiiiibb");
    auto *info=static_cast<CvPopupInfo*>(::operator new(sizeof(CvPopupInfo)));
    try { ctor(info,kind,-1,-1,-1,0,passwordOnly,false); }
    catch (...) { ::operator delete(info); throw; }
    enqueue(info,NO_PLAYER,true,false);
}
