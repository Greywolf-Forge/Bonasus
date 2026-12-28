#include "CvRhyes.h"
static void saved_map_fields(x5_map_schema *out, const x5world::Session& sdk) {
    out->check_version = 1;
    out->max_version = 0;
    out->plot_version = 0;
    out->axis_words = 2;
    out->culture_bytes = sizeof(short) + 2 * sizeof(int);
    out->wall_bytes = 1;
    out->ownership_bytes = sizeof(int) + 2 * sizeof(char);
    out->bonus_bytes = sizeof(short);
    out->culture_rows = NUM_TOTAL_CIVILIZATIONS;
    out->civ_rows = NUM_CIVS;
    out->faith_rows = NUM_RELIGIONS;
    out->region_bytes = 1;
}
