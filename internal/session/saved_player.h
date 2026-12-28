#pragma once
#include "bridge.h"
#ifdef __cplusplus
int x5_assigned_network_id(void *module,void *base,int slot);
extern "C" {
#endif
typedef struct {
    int32_t players,teams,yields,commerce,domains,feats,
            options,cityplots,unitais,contacts,memories,freeindexmask,
            xybytes,idbytes,missionbytes,tradebytes,orderbytes,bonuses,
            improvements,buildings,features,unitclasses,buildingclasses,hurries,
            specialbuildings,civicoptions,religions,corps,upkeeps,specialists,
            techs,votesources,projects,units,unitcombats,promotions,
            terrains,emphasizes,eventtriggers,traderoutes;
    int32_t check_version,max_version,ai_version,city_version,unit_version;
    int32_t player_words,player_flags,descriptions,birth_words,player_enums;
    int32_t modifier_words,separate_history,ai_words,unit_words;
    int32_t choice_state,specialist_commerce,building_changes,plot_names,inflation_version,player_tail;
    int32_t consumption_rows,city_plot_list,removed_ai_words,target_version,income_version;
    int32_t attitude_arrays,civ_players,unit_weights,unit_target,obstacle_word,unit_feature_arrays;
    int32_t city_words,city_flags,city_enums,city_modifiers,city_cultures,city_owners;
    int32_t city_plot_words,city_improvements,city_unit_flags,city_bonus_yields,city_changes;
    int32_t city_buildings,converter_list,metric_history,metrics,city_effects,city_tail;
    int32_t city_ai_version,emphasize_words,construction_values;
    int64_t catalog_words,catalog_flags,city_catalog_words,ai_tail;
    int32_t sdk_extent;
} x5_player_schema;
typedef struct {int32_t id,alive,human,team,cities,units,gold,population,network;} x5_loaded_player;
int x5_saved_player_schema_v1(void *module,void *base,x5_player_schema *out,x5_failure *e);
int x5_saved_consumption_rows_v1(void *module,void *base,int32_t *rows,int32_t buildings,x5_failure *e);
int x5_read_saved_player_v1(void *module,void *base,int32_t slot,uintptr_t token,x5_loaded_player *out,x5_failure *e);
#ifdef __cplusplus
}
#endif
