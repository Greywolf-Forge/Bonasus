#include "CvRhyes.h"
static void saved_game_fields(x5_game_schema *out, const x5world::Session& sdk) {
    out->check_version = 1;
    out->max_version = 1;
    out->ai_version = 0;
    out->extra_counters = 2;
    out->extra_flags = 0;
    out->extra_options = 4;
    out->periods = NUM_CIVS;
    out->rank_arrays = 1;
    out->discovery_bytes = sizeof(char) + sizeof(int);
    out->history_types = NUM_HISTORY_TYPES;
    out->trailing_counters = 0;
}
