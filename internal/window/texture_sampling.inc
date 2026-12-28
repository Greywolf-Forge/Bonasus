// SPDX-License-Identifier: MIT



namespace {



constexpr char sampling_footprint[] = R"GLSL(
global uniform highp vec4 x5_sampling;
highp vec4 x5_footprint(highp vec2 uv, highp vec2 size_px, highp float bias, highp float limit) {
    highp vec2 dx=dFdx(uv)*size_px;
    highp vec2 dy=dFdy(uv)*size_px;
    highp float rho=max(dot(dx,dx),dot(dy,dy));
    highp float lod=0.5*log2(max(rho,1e-20))+bias;
    if(limit<=1. || rho<=0.5){return vec4(0.,0.,1.,lod);}
    highp vec2 diag=dx*dx+dy*dy;
    highp float off=dx.x*dx.y+dy.x*dy.y;
    highp float disc=length(vec2(diag.x-diag.y,2.*off));
    highp float major2=0.5*(diag.x+diag.y+disc);
    highp float major=sqrt(major2);
    highp float minor=abs(dx.x*dy.y-dx.y*dy.x)/major;
    highp float ratio=major/max(1.,minor);
    if(ratio<=1.0001){return vec4(0.,0.,1.,lod);}
    highp float taps=min(ceil(ratio),limit);
    highp vec2 axis=diag.x>=diag.y?vec2(major2-diag.y,off):vec2(off,major2-diag.x);
    highp float pitch=major/taps;
    return vec4(normalize(axis)*pitch/size_px,taps,log2(max(minor,pitch))+bias);
}
)GLSL";



constexpr char sampling_implicit[] = R"GLSL(
vec4 x5_sample(bool keep, highp float bias, highp float last, sampler2D tex, highp vec2 uv) {
    highp float limit=x5_sampling.z;
    if(keep || limit==0.) {
        if(last<0.){return texture(tex,uv);}
        highp vec2 p=uv*vec2(textureSize(tex,0));
        highp vec2 dx=dFdx(p),dy=dFdy(p);
        highp float rho=max(dot(dx,dx),dot(dy,dy));
        return textureLod(tex,uv,min(0.5*log2(max(rho,1e-20)),last));
    }
    if(limit==1. && last<0.){return texture(tex,uv,bias);}
    highp vec4 footprint=x5_footprint(uv,vec2(textureSize(tex,0)),bias,limit);
    highp float lod=last<0.?footprint.w:min(footprint.w,last);
    if(footprint.z==1.){return textureLod(tex,uv,lod);}
    highp vec2 begin=uv-0.5*(footprint.z-1.)*footprint.xy;
    highp vec4 total=vec4(0.);
    for(int i=0;i<int(footprint.z);i++) {
        total+=textureLod(tex,begin+float(i)*footprint.xy,lod);
    }
    return total/footprint.z;
}
)GLSL";



struct sampling_call {
    std::vector<size_t> comma;
    size_t close;
};
sampling_call sampling_arguments(const std::vector<source_display_token> &tokens,size_t open) {
    sampling_call result{};
    int depth=0;
    for(size_t i=open;i<tokens.size();++i) {
        const auto &s=tokens[i].text;
        if(s=="(")++depth;
        if(s==")" && --depth==0){result.close=i;return result;}
        if(s=="," && depth==1)result.comma.push_back(i);
    }
    throw std::runtime_error("incomplete spatial texture lookup");
}

void apply_spatial_sampling(std::string &code) {
    if(code.find("_mipmap")==std::string::npos && code.find("x5_footprint(")==std::string::npos)return;
    std::vector<source_display_token> t;
    require(source_display_tokens(code,t) && source_display_match(t,0,{"shader_type","spatial",";"}),
            "unsupported generated texture program");
    struct sampler {size_t family;bool marked;};
    std::unordered_map<std::string,sampler> samplers;
    std::unordered_map<std::string,size_t> families;
    bool decal=false,marked=false,preview=false;
    for(size_t i=3;i<t.size();++i) {
        if(source_display_match(t,i,{"const","bool","x5_ui_decal","=","true",";"}))decal=true;
        if(source_display_match(t,i,{"const","bool","x5_ui_preview","=","true",";"}))preview=true;
        if(!source_display_match(t,i,{"uniform","sampler2D"}) || i+2>=t.size())continue;
        const auto &name=t[i+2].text;


        std::string hints;
        bool mipped=false;
        for(size_t j=i+3;j<t.size() && t[j].text!=";";++j) {
            hints+=t[j].text;
            if(t[j].text=="filter_linear_mipmap" || t[j].text=="filter_nearest_mipmap")
                mipped=true;
        }
        if(mipped){
            auto family=families.emplace(hints,families.size()).first->second;
            samplers.emplace(name,sampler{family,false});
        }
    }
    for(auto &s:samplers) {
        const std::string tag="x5_color_"+s.first;
        for(size_t i=3;i<t.size();++i) {
            if(source_display_match(t,i,{"const","vec4",tag.c_str(),"=","vec4","("})) {
                marked=s.second.marked=true;
                break;
            }
        }
    }
    std::string bias=decal?"x5_sampling.y":"x5_sampling.x";
    if(preview)bias="(x5_preview_extent==x5_preview_target.xy?x5_sampling.y:x5_sampling.x)";
    std::vector<bool> used(families.size());
    bool implicit=false;

    for(size_t i=t.size();i-- > 3;) {
        if(!(t[i].text=="texture" || t[i].text=="textureLod") ||
                i+3>=t.size() || t[i+1].text!="(" || t[i+3].text!=",")continue;
        const auto &name=t[i+2].text;
        auto found=samplers.find(name);
        if(found==samplers.end())continue;
        std::string last="-1.";
        auto args=sampling_arguments(t,i+1);
        if(t[i].text=="textureLod") {
            if(args.comma.size()!=2 || !source_display_match(t,args.comma[1]+1,{"terrain_lod","("}))
                continue;
            auto lod=sampling_arguments(t,args.comma[1]+2);
            require(lod.comma.size()==1 && lod.close+1==args.close,"invalid authored terrain mip range");
            auto start=t[lod.comma[0]+1].begin;
            last=code.substr(start,t[lod.close].begin-start);
            code.erase(t[args.comma[1]].begin,t[args.close].begin-t[args.comma[1]].begin);
        } else {
            require(args.comma.size()==1,"unexpected spatial sampler arguments");
        }
        auto keep=found->second.marked?"(x5_sampling.w==0. && x5_color_"+name+"==x5_detail_marker)":"false";
        size_t family=found->second.family;
        used[family]=true;
        code.replace(t[i].begin,t[i+2].begin-t[i].begin,
                "x5_sample"+std::to_string(family)+"("+keep+","+bias+","+last+",");
        implicit=true;
    }
    if(!implicit && code.find("x5_footprint(")==std::string::npos)return;
    size_t at=3;
    while(at<t.size() && t[at].text=="render_mode"){
        while(at<t.size() && t[at].text!=";")++at;
        ++at;
    }
    require(at<t.size(),"spatial texture program has no declarations");
    std::string helpers=sampling_footprint;
    if(preview)helpers+="global uniform highp vec4 x5_preview_target;\n"
                        "uniform highp vec2 x5_preview_extent=vec2(-1.);\n";
    if(code.find("x5_sample_bias()")!=std::string::npos)
        helpers+="highp float x5_sample_bias(){return "+bias+";}\n";
    if(marked)helpers+="global uniform highp vec4 x5_detail_marker;\n";
    for(size_t i=0;i<used.size();++i)if(used[i]){
        std::string function=sampling_implicit;
        function.insert(function.find('('),std::to_string(i));
        helpers+=function;
    }
    code.insert(t[at].begin,helpers);
}
}
