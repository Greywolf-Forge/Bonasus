#pragma once
#include "xml_context.hpp"
#include "globals/menu_stages.inc"

namespace x5xml {
template<class F> void gameReset(F reset) {
#ifdef X5_RETAINED_XML_LOADER
    ReadContext context(Contract::PostMenu);
    reset();
    context.check();
#else
    reset();
#endif
}
}
