void cameraLookAt(NiPoint3 lookingPoint) override { x5_look_at_point(token,sdk.module,sdk.base,lookingPoint,false); }
bool isCameraLocked() override { x5abi::HostCallback host;int locked=x5_engine_camera_locked_v1(token);if(locked<0)throw std::runtime_error("engine camera lock unavailable");return locked!=0; }
void SetObeyEntityVisibleFlags(bool bObeyHide) override { unsupported("SetObeyEntityVisibleFlags"); }
void AutoSave(bool bInitial = false) override { return autosave(bInitial); }
void SaveReplay(PlayerTypes ePlayer = NO_PLAYER) override { x5abi::HostCallback host;if(!x5_engine_replay(token,ePlayer))throw std::runtime_error("engine replay save failed"); }
void SaveGame(CvString& szFilename, SaveGameTypes eType = SAVEGAME_NORMAL) override { x5abi::HostCallback host;if(!x5_engine_save_as_v1(token,szFilename.data(),szFilename.size(),eType)) throw std::runtime_error("engine SaveGame failed"); }
void DoTurn() override { return finishTurn(); }
void ClearMinimap() override { unsupported("ClearMinimap"); }
uint8_t GetLandscapePlotTerrainData(uint uiX, uint uiY, uint uiPointX, uint uiPointY) override { unsupported("GetLandscapePlotTerrainData"); }
uint8_t GetLandscapePlotHeightData(uint uiX, uint uiY, uint uiPointX, uint uiPointY) override { unsupported("GetLandscapePlotHeightData"); }
LoadType getLoadType() override { unsupported("getLoadType"); }
void ClampToWorldCoords(NiPoint3* pPt3, float fOffset = 0.0f) override { unsupported("ClampToWorldCoords"); }
void SetCameraZoom(float zoom) override { unsupported("SetCameraZoom"); }
float GetUpdateRate() override { unsupported("GetUpdateRate"); }
bool SetUpdateRate(float fUpdateRate) override { unsupported("SetUpdateRate"); }
void toggleGlobeview() override { x5abi::HostCallback host;if(!x5_toggle_globe(token))throw std::runtime_error("globe camera update failed"); }
bool isGlobeviewUp() override { x5abi::HostCallback host;return x5_globe_up(token)!=0; }
void toggleResourceLayer() override { x5abi::HostCallback host;if(!x5_map_resources(token,-1))throw std::runtime_error("resource layer update failed"); }
void toggleUnitLayer() override { x5abi::HostCallback host;if(!x5_map_unit_layer(token))throw std::runtime_error("unit layer update failed"); }
void setResourceLayer(bool bOn) override { x5abi::HostCallback host;if(!x5_map_resources(token,bOn?1:0))throw std::runtime_error("set resource layer failed"); }
void MoveBaseTurnRight(float increment = 45) override { x5abi::HostCallback host;if(!x5_camera_turn_v1(token,0,increment))throw std::runtime_error("camera right turn failed"); }
void MoveBaseTurnLeft(float increment = 45) override { x5abi::HostCallback host;if(!x5_camera_turn_v1(token,1,increment))throw std::runtime_error("camera left turn failed"); }
void SetFlying(bool value) override { x5abi::HostCallback host;int result=x5_camera_control_v1(token,X5_CAM_FLY,value);if(result<0)throw std::runtime_error("camera control failed"); }
void CycleFlyingMode(int displacement) override { x5abi::HostCallback host;int result=x5_camera_control_v1(token,X5_CAM_CYCLE_FLY,displacement);if(result<0)throw std::runtime_error("camera control failed"); }
void SetMouseFlying(bool value) override { x5abi::HostCallback host;int result=x5_camera_control_v1(token,X5_CAM_MOUSE_FLY,value);if(result<0)throw std::runtime_error("camera control failed"); }
void SetSatelliteMode(bool value) override { x5abi::HostCallback host;int result=x5_camera_control_v1(token,X5_CAM_SATELLITE,value);if(result<0)throw std::runtime_error("camera control failed"); }
void SetOrthoCamera(bool value) override { x5abi::HostCallback host;int result=x5_camera_control_v1(token,X5_CAM_ORTHO,value);if(result<0)throw std::runtime_error("camera control failed"); }
bool GetFlying() override { x5abi::HostCallback host;int result=x5_camera_control_v1(token,X5_CAM_FLY,-1);if(result<0)throw std::runtime_error("camera control failed");return result!=0; }
bool GetMouseFlying() override { x5abi::HostCallback host;int result=x5_camera_control_v1(token,X5_CAM_MOUSE_FLY,-1);if(result<0)throw std::runtime_error("camera control failed");return result!=0; }
bool GetSatelliteMode() override { x5abi::HostCallback host;int result=x5_camera_control_v1(token,X5_CAM_SATELLITE,-1);if(result<0)throw std::runtime_error("camera control failed");return result!=0; }
bool GetOrthoCamera() override { x5abi::HostCallback host;int result=x5_camera_control_v1(token,X5_CAM_ORTHO,-1);if(result<0)throw std::runtime_error("camera control failed");return result!=0; }
int InitGraphics() override { unsupported("InitGraphics"); }
void GetLandscapeDimensions(float &fWidth, float &fHeight) override { unsupported("GetLandscapeDimensions"); }
void GetLandscapeGameDimensions(float &fWidth, float &fHeight) override { dimensions(fWidth,fHeight); }
uint GetGameCellSizeX() override { unsupported("GetGameCellSizeX"); }
uint GetGameCellSizeY() override { unsupported("GetGameCellSizeY"); }
float GetPointZSpacing() override { unsupported("GetPointZSpacing"); }
float GetPointXYSpacing() override { unsupported("GetPointXYSpacing"); }
float GetPointXSpacing() override { unsupported("GetPointXSpacing"); }
float GetPointYSpacing() override { unsupported("GetPointYSpacing"); }
float GetHeightmapZ(const NiPoint3 &pt3, bool bClampAboveWater = true) override { return height(pt3,bClampAboveWater); }
void LightenVisibility(uint index) override { x5abi::HostCallback host;if(!x5_fog_source(token,index,2)) throw std::runtime_error("invalid light visibility"); }
void DarkenVisibility(uint index) override { x5abi::HostCallback host;if(!x5_fog_source(token,index,1)) throw std::runtime_error("invalid dark visibility"); }
void BlackenVisibility(uint index) override { x5abi::HostCallback host;if(!x5_fog_source(token,index,0)) throw std::runtime_error("invalid black visibility"); }
void RebuildAllPlots() override { x5abi::HostCallback host;if(!x5_rebuild_region(token,0,0,1,1,1))throw std::runtime_error("world rebuild failed"); }
void RebuildPlot(int plotX, int plotY, bool bRebuildHeights, bool bRebuildTextures) override { x5abi::HostCallback host;if(!x5_rebuild_region(token,plotX,plotY,bRebuildHeights,bRebuildTextures,0))throw std::runtime_error("plot rebuild failed"); }
void RebuildRiverPlotTile(int plotX, int plotY, bool bRebuildHeights, bool bRebuildTextures) override { x5abi::HostCallback host;if(!x5_river_rebuild(token,plotX,plotY,bRebuildHeights,bRebuildTextures))throw std::runtime_error("river relief rebuild failed"); }
void RebuildTileArt(int plotX, int plotY) override { x5abi::HostCallback host;if(!x5_rebuild_tile(token,plotX,plotY))throw std::runtime_error("tile artwork could not be rebuilt"); }
void ForceTreeOffsets(int plotX, int plotY) override { x5abi::HostCallback host;if(!x5_force_trees(token,plotX,plotY))throw std::runtime_error("tree offset invalidation failed"); }
bool GetGridMode() override { x5abi::HostCallback host;int value=x5_map_grid(token,-1);if(value<0) throw std::runtime_error("grid state unavailable");return value!=0; }
void SetGridMode(bool bVal) override { x5abi::HostCallback host;if(x5_map_grid(token,bVal?1:0)<0) throw std::runtime_error("terrain grid update failed"); }
void addColoredPlot(int plotX, int plotY, const NiColorA &color, PlotStyles plotStyle, PlotLandscapeLayers layer) override { mark(X5_MARK_ADD,layer,plotX,plotY,plotStyle,&color); }
void clearColoredPlots(PlotLandscapeLayers layer) override { mark(X5_MARK_CLEAR,layer); }
void fillAreaBorderPlot(int plotX, int plotY, const NiColorA &color, AreaBorderLayers layer) override { mark(X5_BORDER_FILL,layer,plotX,plotY,0,&color); }
void clearAreaBorderPlots(AreaBorderLayers layer) override { mark(X5_BORDER_CLEAR,layer); }
void updateFoundingBorder() override { x5abi::HostCallback host;if(!x5_update_founding(token))throw std::runtime_error("founding border update failed"); }
void addLandmark(CvPlot *plot, const wchar_t* caption) override { x5_sign_landmark(token,sdk.module,sdk.base,plot,caption); }
void TriggerEffect(int iEffect, NiPoint3 pt3Point, float rotation = 0.0f) override { x5_trigger(token,sdk.module,sdk.base,iEffect,pt3Point,rotation); }
void printProfileText() override { unsupported("printProfileText"); }
void clearSigns() override { x5abi::HostCallback host;if(!x5_engine_clear_signs(token))throw std::runtime_error("Sign clear outside Engine lifetime"); }
CvPlot* pickPlot(int x, int y, NiPoint3& worldPoint) override { return x5_ground_pick(token,sdk.module,sdk.base,x,y,worldPoint); }
void SetDirty(EngineDirtyBits eBit, bool bNewValue) override { dirty(eBit,true,bNewValue); }
bool IsDirty(EngineDirtyBits eBit) override { return dirty(eBit,false,false); }
void PushFogOfWar(FogOfWarModeTypes eNewMode) override { x5abi::HostCallback host;if(!x5_fog_stack(token,X5_FOG_PUSH,static_cast<int>(eNewMode),nullptr)) throw std::runtime_error("PushFogOfWar failed"); }
FogOfWarModeTypes PopFogOfWar() override { x5abi::HostCallback host;int mode=FOGOFWARMODE_UNEXPLORED;if(!x5_fog_stack(token,X5_FOG_POP,0,&mode)) throw std::runtime_error("PopFogOfWar failed");return static_cast<FogOfWarModeTypes>(mode); }
void setFogOfWarFromStack() override { x5abi::HostCallback host;if(!x5_fog_stack(token,X5_FOG_APPLY,0,nullptr)) throw std::runtime_error("setFogOfWarFromStack failed"); }
void MarkBridgesDirty() override { x5abi::HostCallback host;x5_bridges_dirty(token); }
void AddLaunch(PlayerTypes playerType) override { x5abi::HostCallback host;if(!x5_add_launch_v1(token,playerType))throw std::runtime_error("world launch capture failed"); }
void AddGreatWall(CvCity *city) override { x5_wall_change(token,sdk.module,sdk.base,city,true); }
void RemoveGreatWall(CvCity *city) override { x5_wall_change(token,sdk.module,sdk.base,city,false); }
void MarkPlotTextureAsDirty(int plotX, int plotY) override { x5abi::HostCallback host;if(!x5_mark_plot_texture(token,plotX,plotY))throw std::runtime_error("plot texture invalidation failed"); }
