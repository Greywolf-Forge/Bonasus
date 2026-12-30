//go:build bts319 && linux && amd64 && cgo

#include "world_bridge.hpp"
#include "city_nodes.h"
#include "LinkedList.h"

namespace {
using List=CLinkList<IDInfo>;
using Node=CLLNode<IDInfo>;
}

extern "C" int x5_city_list_append(void** store,int32_t owner,int32_t id) {
    try {
        if (!*store) *store=new List;
        static_cast<List*>(*store)->insertAtEnd(IDInfo(PlayerTypes(owner),id));
        return 1;
    } catch (const std::bad_alloc&) { return 0; }
}
extern "C" void x5_city_list_clear(void* store) {
    if (store) static_cast<List*>(store)->clear();
}
extern "C" void x5_city_list_delete(void* store) { delete static_cast<List*>(store); }
extern "C" int x5_city_list_length(void* store) { return store ? static_cast<List*>(store)->getLength() : 0; }
extern "C" void* x5_city_list_head(void* store) { return store ? static_cast<List*>(store)->head() : nullptr; }
extern "C" void* x5_city_list_next(void* store,void* node) {
    return store && node ? static_cast<List*>(store)->next(static_cast<Node*>(node)) : nullptr;
}
extern "C" void* x5_city_list_find(void* store,int32_t owner,int32_t id) {
    if (!store) return nullptr;
    auto* list=static_cast<List*>(store);
    IDInfo key(PlayerTypes(owner),id);
    for(auto* n=list->head();n;n=list->next(n)) if(n->m_data==key) return n;
    return nullptr;
}
extern "C" void x5_city_list_remove(void* store,void* node) {
    auto *entry=static_cast<Node*>(node);
    static_cast<List*>(store)->deleteNode(entry);
}
extern "C" void x5_city_node_id(void* node,int32_t* owner,int32_t* id) {
    auto& data=static_cast<Node*>(node)->m_data;
    *owner=data.eOwner;
    *id=data.iID;
}
