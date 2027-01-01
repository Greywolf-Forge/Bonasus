//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"

#include "finders.h"
#include "CvDLLFAStarIFaceBase.h"
#include "FAStarNode.h"
#include <array>
#include <memory>
#include <unordered_map>
using namespace x5world;

namespace {
struct Finder {
  int w{}, h{}, sx{}, sy{}, dx{}, dy{}, info{};
  bool wrapX{}, wrapY{}, active{}, configured{}, global{}, sdkLifetime{};
  FAPointFunc destination{};
  FAHeuristic heuristic{};
  FAStarFunc cost{}, valid{}, child{}, list{};
  const void *data{};
  int last{-1};
  bool pathReady{}, resetRequested{}, previousCardinal{};
  std::vector<int> touched;
  std::vector<FAStarNode> nodes;
  FAStar *id() { return reinterpret_cast<FAStar *>(this); }
};
class Finders final : public CvDLLFAStarIFaceBase {
  using Setter = void (*)(CvGlobals *, FAStar *);
  uintptr_t owner;
  CvGlobals *gc{};
  FAStarFunc areaValid{}, joinArea{}, groupValid{}, countGroup{};
  std::array<Setter, 7> setters{};
  std::array<FAStar *, 7> published{};
  std::unordered_map<FAStar *, std::unique_ptr<Finder>> owned;
  Finder &at(FAStar *id) {
    const auto pos = owned.find(id);
    if (pos == owned.end())
      throw std::runtime_error("unknown SDK pathfinder");
    return *pos->second;
  }

public:
  explicit Finders(uintptr_t token) : owner(token) {}
  void globalsReady() {

    for (auto &item : owned) item.second->sdkLifetime = true;
  }
  void attach(void *mod, void *base) {
    if (gc)
      throw std::runtime_error("pathfinders already attached");
    Session s(mod, base);
    constexpr std::array<const char *, 7> names = {
        "_ZN9CvGlobals13setPathFinderEP6FAStar",
        "_ZN9CvGlobals22setInterfacePathFinderEP6FAStar",
        "_ZN9CvGlobals13setStepFinderEP6FAStar",
        "_ZN9CvGlobals14setRouteFinderEP6FAStar",
        "_ZN9CvGlobals15setBorderFinderEP6FAStar",
        "_ZN9CvGlobals13setAreaFinderEP6FAStar",
        "_ZN9CvGlobals18setPlotGroupFinderEP6FAStar"};
    for (size_t i = 0; i < names.size(); ++i)
      setters[i] = s.get<Setter>(names[i]);
    areaValid = s.get<FAStarFunc>("_Z9areaValidP10FAStarNodeS0_iPKvP6FAStar");
    joinArea = s.get<FAStarFunc>("_Z8joinAreaP10FAStarNodeS0_iPKvP6FAStar");
    groupValid=s.get<FAStarFunc>("_Z14plotGroupValidP10FAStarNodeS0_iPKvP6FAStar");
    countGroup=s.get<FAStarFunc>("_Z14countPlotGroupP10FAStarNodeS0_iPKvP6FAStar");
    for (auto &id : published) {
      id = create();
      at(id).global = true;
    }
    gc = s.gc;
    for (size_t i = 0; i < published.size(); ++i)
      setters[i](gc, published[i]);
  }
  void endWorld() {


    size_t transient = 0;
    for (const auto& item : owned) {
      if (!item.second->sdkLifetime) ++transient;
      if (item.second->active)
        throw std::runtime_error("SDK menu reset during pathfinding");
    }
    if (!gc || transient != published.size())
      throw std::runtime_error("SDK menu reset found unbalanced pathfinder ownership");
    for (auto *id : published) {
      auto &finder = at(id);
      if (!finder.global || finder.active)
        throw std::runtime_error("SDK menu reset during pathfinding");
    }
    detach(true);
  }
  void detach(bool menu = false) {
    if (gc)
      for (auto set : setters)
        set(gc, nullptr);
    gc = nullptr;
    {x5abi::HostCallback host; for (const auto& item: owned) x5_go_path_release(owner,item.first);}
    if (menu) {
      for (auto* id : published) owned.erase(id);
      for (auto& item : owned) {
        *item.second = Finder{};
        item.second->sdkLifetime = true;
      }
    } else {
      owned.clear();
    }
    published.fill(nullptr);
  }
  FAStar *create() override {
    auto h = std::make_unique<Finder>();
    auto *id = h->id();
    owned.emplace(id, std::move(h));
    return id;
  }
  void destroy(FAStar *&id, bool safe) override {
    if (!id)
      return;
    auto &v = at(id);
    if (v.active || v.global)
      throw std::runtime_error("destroying active or global pathfinder");
    {x5abi::HostCallback host; x5_go_path_release(owner,id);}
    owned.erase(id);
    if (safe)
      id = nullptr;
  }
  void Initialize(FAStar *id, int w, int h, bool wx, bool wy, FAPointFunc dest,
                  FAHeuristic heuristic, FAStarFunc cost, FAStarFunc valid,
                  FAStarFunc child, FAStarFunc list, void *data) override {
    auto &v = at(id);
    if (v.active || w < 1 || h < 1 || w > INT32_MAX / h)
      throw std::runtime_error("invalid SDK finder dimensions or lifetime");
    v.nodes.clear();v.touched.clear();v.pathReady=false;v.last=-1;
    v.w = w;
    v.h = h;
    v.wrapX = wx;
    v.wrapY = wy;
    v.configured = true;
    v.destination = dest;
    v.heuristic = heuristic;
    v.cost = cost;
    v.valid = valid;
    v.child = child;
    v.list = list;
    v.data = data;
  }
  void SetData(FAStar *id, const void *data) override {
    auto &v = at(id);
    if (v.active)
      throw std::runtime_error("changing active search data");



    v.data = data;
  }
  bool GeneratePath(FAStar *id, int sx, int sy, int dx, int dy, bool cardinal,
                    int info, bool reuse) override {
    auto &v = at(id);




    const bool ordered=!v.list;
    const bool flood=v.list && !v.child && !v.cost && !v.destination && !v.heuristic && dx==-1 && dy==-1 && !reuse;


    const bool component=flood && v.valid==areaValid && v.list==joinArea;
    const bool group=flood && v.valid==groupValid && v.list==countGroup && v.data && info>=0 && !cardinal;


    const bool keep=v.pathReady && reuse && v.sx==sx && v.sy==sy && v.info==info && v.previousCardinal==cardinal;
    if(!v.configured || v.active || (!ordered && !component && !group && (!flood || cardinal)))throw std::runtime_error("unimplemented SDK path search contract");
    v.last=-1;
    if(sx<0 || sy<0 || sx>=v.w || sy>=v.h || (ordered && (dx<0 || dy<0 || dx>=v.w || dy>=v.h)))return false;
    v.active = true;
    v.sx = sx;
    v.sy = sy;
    v.dx = dx;
    v.dy = dy;
    v.info = info;
    struct Done {
      Finder &v;
      ~Done() { v.active = false; }
    } done{v};
    if(flood && !component && !group){
      v.nodes.assign(size_t(v.w)*v.h,FAStarNode{});
      x5abi::HostCallback host;return x5_go_list_flood(owner,&v,v.w,v.h,sy*v.w+sx,v.wrapX,v.wrapY)!=0;
    }
    if(ordered){
      v.nodes.resize(size_t(v.w)*v.h);
      if(!keep){for(int index:v.touched)v.nodes[index].clear();v.touched.clear();}
      v.previousCardinal=cardinal;
      v.resetRequested=false;
      const int start=sy*v.w+sx,target=dy*v.w+dx;
      int result;
      {x5abi::HostCallback host; result=x5_go_ordered(owner,&v,v.w,v.h,start,target,v.wrapX,v.wrapY,cardinal,keep);}
      v.pathReady=result>=0 && !v.resetRequested;
      if(result<0)throw std::runtime_error("SDK ordered path failed");
      if(result)v.last=target;
      return result!=0;
    }
    x5abi::HostCallback host;
    return x5_go_flood(owner,&v,v.w,v.h,sx,sy,v.wrapX,v.wrapY,cardinal)!=0;
  }
  int GetInfo(FAStar *id) override {
    auto &v = at(id);
    if (!v.active)
      throw std::runtime_error("finder info outside a search");
    return v.info;
  }
  int GetStartX(FAStar *id) override { return at(id).sx; }
  int GetStartY(FAStar *id) override { return at(id).sy; }
  int GetDestX(FAStar *id) override { return at(id).dx; }
  int GetDestY(FAStar *id) override { return at(id).dy; }
  bool IsPathStart(FAStar *id, int x, int y) override {
    return GetStartX(id) == x && GetStartY(id) == y;
  }
  bool IsPathDest(FAStar *id, int x, int y) override {
    return GetDestX(id) == x && GetDestY(id) == y;
  }
  FAStarNode *GetLastNode(FAStar *id) override {
    auto &v=at(id);return v.last<0?nullptr:&v.nodes[v.last];
  }
  void ForceReset(FAStar *id) override {



    auto &v=at(id);
    v.pathReady=false;
    v.resetRequested=true;
  }
};
}
CvDLLFAStarIFaceBase *x5_finders_new(uintptr_t owner) {
  return new Finders(owner);
}
void x5_finders_delete(CvDLLFAStarIFaceBase *obj) {
  delete static_cast<Finders *>(obj);
}
void x5_finders_globals_ready(CvDLLFAStarIFaceBase *obj) {
  static_cast<Finders *>(obj)->globalsReady();
}
void x5_finders_attach(CvDLLFAStarIFaceBase *obj, void *mod, void *base) {
  static_cast<Finders *>(obj)->attach(mod, base);
}
void x5_finders_end_world(CvDLLFAStarIFaceBase *obj) {
  static_cast<Finders *>(obj)->endWorld();
}
void x5_finders_detach(CvDLLFAStarIFaceBase *obj) {
  static_cast<Finders *>(obj)->detach();
}


extern "C" int x5_flood_step(void *context, int parent, int current,
                             int32_t *candidates, int n, uint8_t *valid,
                             x5_failure *f) {
  try {
    x5abi::SDKScope fp;
    auto &v = *static_cast<Finder *>(context);
    if (!v.active || n < 0 || n > 8)
      throw std::runtime_error("invalid area expansion");
    FAStarNode from, node, next;
    auto point = [&](FAStarNode &p, int i) {
      p.m_iX = i % v.w;
      p.m_iY = i / v.w;
    };
    if (parent >= 0)
      point(from, parent);
    point(node, current);
    node.m_pParent = parent >= 0 ? &from : nullptr;
    if (!v.list(node.m_pParent, &node, ASNL_ADDCLOSED, v.data, v.id()))
      throw std::runtime_error("SDK rejected area close");
    for (int i = 0; i < n; ++i) {
      point(next, candidates[i]);
      if (v.valid(&node, &next, 0, v.data, v.id()))
        *valid |= uint8_t(1u << i);
    }
    return 1;
  } catch (const std::exception &e) {
    std::snprintf(f->text, sizeof(f->text), "%s", e.what());
    return 0;
  }
}



extern "C" int x5_path_call(void *finder,int op,int parent,int index,int change,int known,int heuristic,int *result,x5_failure *f){
  try {
    x5abi::SDKScope fp;
    auto& v=*static_cast<Finder*>(finder);
    if(!v.active || index <0 || size_t(index)>=v.nodes.size() || parent < -1 ||
       (parent>=0 && size_t(parent)>=v.nodes.size())) throw std::runtime_error("invalid SDK path node");
    auto& n=v.nodes[index];
    n.m_iX=index%v.w;n.m_iY=index/v.w;
    auto* p=parent<0?nullptr:&v.nodes[parent];
    *result=0;
    switch(op){
    case X5_PATH_DEST: *result=!v.destination || v.destination(v.dx,v.dy,v.data,v.id());break;
    case X5_PATH_ESTIMATE: *result=v.heuristic?v.heuristic(n.m_iX,n.m_iY,v.dx,v.dy):0;break;
    case X5_PATH_EDGE:
    case X5_PATH_PROPAGATE:
      if(!p)throw std::runtime_error("missing SDK path parent");
      if(op==X5_PATH_EDGE && v.valid && !v.valid(p,&n,0,v.data,v.id())){*result=-1;break;}
      *result=v.cost?v.cost(p,&n,0,v.data,v.id()):1;
      if(*result<=0)throw std::runtime_error("non-positive SDK movement cost");
      if(op==X5_PATH_EDGE){
        if(p->m_iNumChildren>=8)throw std::runtime_error("SDK path adjacency overflow");
        p->m_apChildren[p->m_iNumChildren++]=&n;
      }
      break;
    case X5_PATH_LINK:
      if(change==ASNC_INITIALADD || change==ASNC_NEWADD){
        n.m_eFAStarListType=FASTARLIST_OPEN;v.touched.push_back(index);
      }
      n.m_pParent=p;n.m_iKnownCost=known;n.m_iHeuristicCost=heuristic;n.m_iTotalCost=known+heuristic;

      if(v.child)v.child(p,&n,change,v.data,v.id());
      break;
    case X5_PATH_CLOSE:n.m_eFAStarListType=FASTARLIST_CLOSED;break;
    default:throw std::runtime_error("invalid SDK path operation");
    }
    return 1;
  }catch(const std::exception& e){std::snprintf(f->text,sizeof(f->text),"%s",e.what());return 0;}
}


extern "C" int x5_list_call(void *context,int op,int parent,int index,int previous,int next,int depth,int *result,x5_failure *f){
  try {
    x5abi::SDKScope fp;
    auto& v=*static_cast<Finder*>(context);
    auto node=[&](int id)->FAStarNode* {
      if(id==-1)return nullptr;
      if(id<0 || size_t(id)>=v.nodes.size())throw std::runtime_error("invalid SDK flood index");
      auto* ptr=&v.nodes[id];ptr->m_iX=id%v.w;ptr->m_iY=id/v.w;return ptr;
    };
    if(!v.active || !v.list)throw std::runtime_error("inactive SDK list flood");
    auto *n=node(index),*p=node(parent),*before=node(previous),*after=node(next);
    if(!n)throw std::runtime_error("missing SDK flood node");
    auto notify=[&](FAStarNode *other,int change){
      if(!v.list(other,n,change,v.data,v.id()))throw std::runtime_error("SDK rejected list change");
    };
    *result=1;
    switch(op){
    case X5_LIST_INSERT:
      n->m_pParent=p;n->m_iKnownCost=n->m_iTotalCost=depth;
      n->m_eFAStarListType=FASTARLIST_OPEN;n->m_pPrev=before;n->m_pNext=after;
      if(after)after->m_pPrev=n;
      if(before){before->m_pNext=n;notify(before,ASNL_ADDOPEN);}else notify(after,ASNL_STARTOPEN);
      break;
    case X5_LIST_POP:
      if(n->m_pNext)n->m_pNext->m_pPrev=nullptr;
      notify(nullptr,ASNL_DELETEOPEN);
      n->m_eFAStarListType=FASTARLIST_CLOSED;n->m_pNext=after;
      if(after)after->m_pPrev=n;
      notify(nullptr,ASNL_ADDCLOSED);
      break;
    case X5_LIST_EDGE:
      if(!p)throw std::runtime_error("missing flood parent");
      *result=!v.valid || v.valid(p,n,0,v.data,v.id())!=0;
      if(*result){if(p->m_iNumChildren>=8)throw std::runtime_error("SDK flood adjacency overflow");p->m_apChildren[p->m_iNumChildren++]=n;}
      break;
    default:throw std::runtime_error("unknown list flood operation");
    }
    return 1;
  }catch(const std::exception& e){std::snprintf(f->text,sizeof(f->text),"%s",e.what());return 0;}
}
