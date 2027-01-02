void lookAtSelectionPlot(bool bRelease = false) override { x5_look_at_selection(owner,module,base,selectionPlot(),bRelease); }
bool canHandleAction(int iAction, CvPlot* pPlot = NULL, bool bTestVisible = false) override { return actionAllowed(iAction,pPlot,bTestVisible); }
bool canDoInterfaceMode(InterfaceModeTypes eInterfaceMode, CvSelectionGroup* pSelectionGroup) override { return modeAllowed(eInterfaceMode,pSelectionGroup); }
CvPlot* getLookAtPlot() override { return x5_current_look_at_plot(owner,module,base); }
CvPlot* getSelectionPlot() override { return selectionPlot(); }
CvUnit* getInterfacePlotUnit(const CvPlot* pPlot, int iIndex) override { return plotUnit(pPlot,iIndex); }
CvUnit* getSelectionUnit(int iIndex) override { return reinterpret_cast<CvUnit*>(selection(X5_S_AT,nullptr,iIndex)); }
CvUnit* getHeadSelectedUnit() override { return selectedUnit(); }
void selectUnit(CvUnit* pUnit, bool bClear, bool bToggle = false, bool bSound = false) override { selection(X5_S_SELECT,pUnit,(bClear?X5_SF_CLEAR:0)|(bToggle?X5_SF_TOGGLE:0)|(bSound?X5_SF_SOUND:0)); }
void selectGroup(CvUnit* pUnit, bool bShift, bool bCtrl, bool bAlt) override { selectSDKGroup(pUnit,bShift,bCtrl,bAlt); }
void selectAll(CvPlot* pPlot) override { selectSDKPlot(pPlot); }
bool removeFromSelectionList(CvUnit* pUnit) override { return selection(X5_S_REMOVE,pUnit); }
void makeSelectionListDirty() override { selection(X5_S_DIRTY); }
bool mirrorsSelectionGroup() override { return selection(X5_S_MIRRORS); }
bool canSelectionListFound() override { return selection(X5_S_FOUND)!=0; }
void bringToTop(CvPopup *pPopup) override { unsupported("bringToTop"); }
bool isPopupUp() override { return playerHost(X5_POPUP_UP,0); }
bool isPopupQueued() override { return playerHost(X5_POPUP_QUEUED,0); }
bool isDiploOrPopupWaiting() override { return waitingForPlayerDecision(); }
CvUnit* getLastSelectedUnit() override { return reinterpret_cast<CvUnit*>(selection(X5_S_LAST_GET)); }
void setLastSelectedUnit(CvUnit* pUnit) override { selection(X5_S_LAST_SET,pUnit); }
void changePlotListColumn(int iChange) override { plotColumn(X5_PLOT_CHANGE,iChange); }
CvPlot* getGotoPlot() override { x5abi::HostCallback host;return static_cast<CvPlot*>(x5_goto_plot(owner,0)); }
CvPlot* getSingleMoveGotoPlot() override { x5abi::HostCallback host;return static_cast<CvPlot*>(x5_goto_plot(owner,1)); }
CvPlot* getOriginalPlot() override { x5abi::HostCallback host;return static_cast<CvPlot*>(x5_original_plot(owner,nullptr)); }
void playGeneralSound(const char* pszSound, NiPoint3 vPos = NiPoint3(-1.0f, -1.0f, -1.0f)) override { x5abi::HostCallback h;x5_play_general(owner,1,const_cast<char*>(pszSound),0,0,vPos.x,vPos.y,vPos.z); }
void playGeneralSound(int iSoundId, int iSoundType = 1, NiPoint3 vPos = NiPoint3(-1.0f, -1.0f, -1.0f)) override { x5abi::HostCallback h;x5_play_general(owner,0,nullptr,iSoundId,iSoundType,vPos.x,vPos.y,vPos.z); }
void clearQueuedPopups() override { hudControl(X5_HUD_CLEAR_POPUPS); }
CvSelectionGroup* getSelectionList() override { return reinterpret_cast<CvSelectionGroup*>(selection(X5_S_LIST)); }
void clearSelectionList() override { selection(X5_S_CLEAR); }
void insertIntoSelectionList(CvUnit* pUnit, bool bClear, bool bToggle, bool bGroup = false, bool bSound = false, bool bMinimalChange = false) override { selection(X5_S_INSERT,pUnit,(bClear?X5_SF_CLEAR:0)|(bToggle?X5_SF_TOGGLE:0)|(bGroup?X5_SF_GROUP:0)|(bSound?X5_SF_SOUND:0)|(bMinimalChange?X5_SF_MINIMAL:0)); }
void selectionListPostChange() override { selection(X5_S_POST); }
void selectionListPreChange() override { selection(X5_S_PRE); }
int getSymbolID(int iSymbol) override { x5abi::HostCallback host;return x5_font_symbol(owner,iSymbol,0,0); }
CLLNode<IDInfo>* deleteSelectionListNode(CLLNode<IDInfo>* pNode) override { unsupported("deleteSelectionListNode"); }
CLLNode<IDInfo>* nextSelectionListNode(CLLNode<IDInfo>* pNode) override { return reinterpret_cast<CLLNode<IDInfo>*>(selection(X5_S_NEXT,pNode)); }
int getLengthSelectionList() override { return playerHost(X5_SELECTION_LENGTH,0); }
CLLNode<IDInfo>* headSelectionListNode() override { return reinterpret_cast<CLLNode<IDInfo>*>(selection(X5_S_HEAD)); }
void selectCity(CvCity* pNewValue, bool bTestProduction = false) override { citySelection(X5_CITY_OPEN,pNewValue,bTestProduction); }
void selectLookAtCity(bool bAdd = false) override { citySelection(X5_CITY_LOOK_AT,nullptr,bAdd); }
void addSelectedCity(CvCity* pNewValue, bool bToggle = false) override { citySelection(X5_CITY_APPEND,pNewValue,bToggle); }
void clearSelectedCities() override { citySelection(X5_CITY_CLEAR); }
bool isCitySelected(CvCity *pCity) override { return hasCity(pCity); }
CvCity* getHeadSelectedCity() override { return selectedCity(); }
bool isCitySelection() override { return selectedCity()!=nullptr; }
CLLNode<IDInfo>* nextSelectedCitiesNode(CLLNode<IDInfo>* pNode) override { if(!pNode)return nullptr;x5abi::HostCallback host;return static_cast<CLLNode<IDInfo>*>(x5_selected_city_node(owner,pNode)); }
CLLNode<IDInfo>* headSelectedCitiesNode() override { x5abi::HostCallback host;return static_cast<CLLNode<IDInfo>*>(x5_selected_city_node(owner,nullptr)); }
void addMessage(PlayerTypes ePlayer, bool bForce, int iLength, CvWString szString, const char* pszSound = NULL, InterfaceMessageTypes eType = MESSAGE_TYPE_INFO, LPCSTR pszIcon = NULL, ColorTypes eFlashColor = NO_COLOR, int iFlashX = -1, int iFlashY = -1, bool bShowOffScreenArrows = false, bool bShowOnScreenArrows = false) override { x5_add_head(owner,module,base,ePlayer,bForce,iLength,szString,pszSound,eType,pszIcon,eFlashColor,iFlashX,iFlashY,bShowOffScreenArrows,bShowOnScreenArrows); }
void addCombatMessage(PlayerTypes ePlayer, CvWString szString) override { x5_add_log_head(owner,module,base,ePlayer,szString,MESSAGE_TYPE_COMBAT_MESSAGE,0); }
void addQuestMessage(PlayerTypes ePlayer, CvWString szString, int iQuestId) override { x5_add_log_head(owner,module,base,ePlayer,szString,MESSAGE_TYPE_QUEST,iQuestId); }
void showMessage(CvTalkingHeadMessage& msg) override { x5_show_head(owner,module,base,msg); }
void flushTalkingHeadMessages() override { hudControl(X5_HUD_FLUSH); }
void clearEventMessages() override { hudControl(X5_HUD_CLEAR_EVENTS); }
void addPopup(CvPopupInfo* pInfo, PlayerTypes ePlayer = NO_PLAYER, bool bImmediate = false, bool bFront = false) override { enqueue(pInfo,ePlayer,bImmediate,bFront); }
void getDisplayedButtonPopups(CvPopupQueue& infos) override { displayedPopups(infos); }
int getCycleSelectionCounter() override { return playerHost(X5_CYCLE_GET,0); }
void setCycleSelectionCounter(int iNewValue) override { playerHost(X5_CYCLE_SELECTION,iNewValue); }
void changeCycleSelectionCounter(int iChange) override { playerHost(X5_CYCLE_CHANGE,iChange); }
int getEndTurnCounter() override { return playerHost(X5_END_COUNTER_GET,0); }
void setEndTurnCounter(int iNewValue) override { playerHost(X5_END_COUNTER_SET,iNewValue); }
void changeEndTurnCounter(int iChange) override { playerHost(X5_END_COUNTER_CHANGE,iChange); }
bool isCombatFocus() override { return focus(X5_COMBAT_GET); }
void setCombatFocus(bool bNewValue) override { focus(X5_COMBAT_SET,bNewValue); }
void setDiploQueue(CvDiploParameters* pDiploParams, PlayerTypes ePlayer = NO_PLAYER) override { x5abi::HostCallback host;x5_diplomacy_begin(owner,pDiploParams,ePlayer); }
bool isDirty(InterfaceDirtyBits eDirtyItem) override { return dirty(eDirtyItem,false,false); }
void setDirty(InterfaceDirtyBits eDirtyItem, bool bNewValue) override { dirty(eDirtyItem,true,bNewValue); }
void makeInterfaceDirty() override { unsupported("makeInterfaceDirty"); }
bool updateCursorType() override { return playerHost(X5_CURSOR_UPDATE,0); }
void updatePythonScreens() override { playerHost(X5_UPDATE_SCREENS,0); }
void lookAt(NiPoint3 pt3Target, CameraLookAtTypes type, NiPoint3 attackDirection = NiPoint3(0, 1, 0)) override { if(type!=CAMERALOOKAT_NORMAL && type!=CAMERALOOKAT_IMMEDIATE && type!=CAMERALOOKAT_BATTLE && type!=CAMERALOOKAT_BATTLE_ZOOM_IN)unsupported("lookAt camera mode");x5_look_at_point(owner,module,base,pt3Target,type==CAMERALOOKAT_IMMEDIATE,(type==CAMERALOOKAT_BATTLE || type==CAMERALOOKAT_BATTLE_ZOOM_IN)?&attackDirection:nullptr,type==CAMERALOOKAT_BATTLE_ZOOM_IN); }
void centerCamera(CvUnit* unit) override { x5_center_unit_camera(owner,module,base,unit); }
void releaseLockedCamera() override { x5abi::HostCallback host;x5_release_battle_camera(owner); }
bool isFocusedWidget() override { return focus(X5_WIDGET_FOCUS); }
bool isFocused() override { return focus(X5_FOCUS); }
bool isBareMapMode() override { return playerHost(X5_BARE_MAP,0); }
void toggleBareMapMode() override { playerHost(X5_TOGGLE_BARE_MAP,0); }
bool isShowYields() override { return playerHost(X5_SHOW_YIELDS,0) || selection(X5_S_FOUND); }
void toggleYieldVisibleMode() override { playerHost(X5_TOGGLE_YIELDS,0); }
bool isScoresVisible() override { return playerHost(X5_SCORE_VISIBLE,0); }
void toggleScoresVisible() override { playerHost(X5_SCORE_TOGGLE_VISIBLE,0); }
bool isScoresMinimized() override { return playerHost(X5_SCORE_MINIMIZED,0); }
void toggleScoresMinimized() override { playerHost(X5_SCORE_TOGGLE_MIN,0); }
bool isNetStatsVisible() override { unsupported("isNetStatsVisible"); }
int getOriginalPlotCount() override { x5abi::HostCallback host;int i;x5_original_plot(owner,&i);return i; }
bool isCityScreenUp() override { return focus(X5_CITY_SCREEN); }
bool isEndTurnMessage() override { return playerHost(X5_END_MESSAGE_GET,0); }
void setInterfaceMode(InterfaceModeTypes eNewValue) override { playerHost(X5_MODE_SET,eNewValue); }
InterfaceModeTypes getInterfaceMode() override { return static_cast<InterfaceModeTypes>(playerHost(X5_MODE_GET,0)); }
InterfaceVisibility getShowInterface() override { return static_cast<InterfaceVisibility>(playerHost(X5_SHOW_INTERFACE,0)); }
CvPlot* getMouseOverPlot() override { x5abi::HostCallback host;return static_cast<CvPlot*>(x5_hover_plot(owner)); }
void setFlashing(PlayerTypes eWho, bool bFlashing = true) override { playerHost(bFlashing?X5_SCORE_FLASH_ON:X5_SCORE_FLASH_OFF,eWho); }
bool isFlashing(PlayerTypes eWho) override { return playerHost(X5_SCORE_FLASH,eWho); }
void setDiplomacyLocked(bool bLocked) override { unsupported("setDiplomacyLocked"); }
bool isDiplomacyLocked() override { unsupported("isDiplomacyLocked"); }
void setMinimapColor(MinimapModeTypes eMinimapMode, int iX, int iY, ColorTypes eColor, float fAlpha) override { minimapColor(eMinimapMode,iX,iY,eColor,fAlpha); }
uint8_t* getMinimapBaseTexture() const override { return x5_replay_pixels(owner); }
void setEndTurnMessage(bool bNewValue) override { playerHost(X5_END_MESSAGE_SET,bNewValue); }
bool isHasMovedUnit() override { return playerHost(X5_HAS_MOVED_GET,0); }
void setHasMovedUnit(bool bNewValue) override { playerHost(X5_HAS_MOVED_SET,bNewValue); }
bool isForcePopup() override { return hudControl(X5_HUD_FORCE_READ); }
void setForcePopup(bool bNewValue) override { hudControl(X5_HUD_FORCE_WRITE,bNewValue); }
void lookAtCityOffset(int iCity) override { NiPoint3 pt;if(!x5_city_offset(module,base,iCity,pt))return;if(isCombatFocus())setCombatFocus(false);if(isCitySelection())clearSelectedCities();x5_look_at_point(owner,module,base,pt,false); }
void toggleTurnLog() override { hudControl(X5_HUD_TOGGLE_LOG); }
void showTurnLog(ChatTargetTypes eTarget = NO_CHATTARGET) override { hudControl(X5_HUD_SHOW_LOG,eTarget); }
void dirtyTurnLog(PlayerTypes ePlayer) override { hudControl(X5_HUD_DIRTY_LOG,ePlayer); }
int getPlotListColumn() override { return plotColumn(X5_PLOT_READ); }
void verifyPlotListColumn() override { plotColumn(X5_PLOT_VERIFY); }
int getPlotListOffset() override { return plotColumn(X5_PLOT_OFFSET); }
void unlockPopupHelp() override { unsupported("unlockPopupHelp"); }
void showDetails(bool bPasswordOnly = false) override { showDetailsForm(BUTTONPOPUP_DETAILS,bPasswordOnly); }
void showAdminDetails() override { showDetailsForm(BUTTONPOPUP_ADMIN,false); }
void toggleClockAlarm(bool bValue, int iHour = 0, int iMin = 0) override { unsupported("toggleClockAlarm"); }
bool isClockAlarmOn() override { unsupported("isClockAlarmOn"); }
void setScreenDying(int iPythonFileID, bool bDying) override { unsupported("setScreenDying"); }
bool isExitingToMainMenu() override { x5abi::HostCallback host;return x5_host_return_menu(owner,0,nullptr); }
void exitingToMainMenu(const char* szLoadFile=NULL) override { x5abi::HostCallback host;x5_host_return_menu(owner,1,const_cast<char*>(szLoadFile)); }
void setWorldBuilder(bool bTurnOn) override { x5abi::HostCallback host;if(!x5_builder(owner,X5_WB_TOGGLE,bTurnOn))throw std::runtime_error("WorldBuilder transition failed"); }
int getFontLeftJustify() override { unsupported("getFontLeftJustify"); }
int getFontRightJustify() override { unsupported("getFontRightJustify"); }
int getFontCenterJustify() override { unsupported("getFontCenterJustify"); }
int getFontCenterVertically() override { unsupported("getFontCenterVertically"); }
int getFontAdditive() override { unsupported("getFontAdditive"); }
void popupSetHeaderString( CvPopup* pPopup, CvWString szText, uint uiFlags = DLL_FONT_CENTER_JUSTIFY ) override { formText(pPopup,X5_FORM_HEADER,szText,uiFlags); }
void popupSetBodyString( CvPopup* pPopup, CvWString szText, uint uiFlags = DLL_FONT_LEFT_JUSTIFY, char *szName = NULL, CvWString szHelpText = CvWString()) override { formText(pPopup,X5_FORM_BODY,szText,uiFlags,szName,&szHelpText); }
void popupLaunch( CvPopup* pPopup, bool bCreateOkButton = true, PopupStates bState = POPUPSTATE_QUEUED, int iNumPixelScroll = 0 ) override { formValue(pPopup,X5_FORM_LAUNCH,bState,nullptr,iNumPixelScroll,bCreateOkButton); }
void popupSetPopupType(CvPopup* pPopup, PopupEventTypes ePopupType, const char* szArtFileName = NULL) override { formValue(pPopup,X5_FORM_TYPE,ePopupType,szArtFileName); }
void popupSetStyle( CvPopup* pPopup, const char* styleId ) override { formValue(pPopup,X5_FORM_STYLE,0,styleId); }
void popupAddDDS( CvPopup* pPopup, const char* szIconFilename, int iWidth = 0, int iHeight = 0, CvWString szHelpText = CvWString()) override { formImage(pPopup,szIconFilename,iWidth,iHeight,szHelpText); }
void popupAddSeparator( CvPopup* pPopup, int iSpace = 0) override { formValue(pPopup,X5_FORM_SEPARATOR,iSpace); }
void popupAddGenericButton( CvPopup* pPopup, CvWString szText, const char* szIcon = 0, int iButtonId = -1, WidgetTypes eWidgetType = WIDGET_GENERAL, int iData1 = MAX_INT, int iData2 = MAX_INT, bool bOption = true, PopupControlLayout ctrlLayout = POPUP_LAYOUT_CENTER, unsigned int textJustifcation = DLL_FONT_LEFT_JUSTIFY ) override { formButton(pPopup,szText,szIcon,iButtonId,eWidgetType,iData1,iData2,bOption,ctrlLayout,textJustifcation); }
void popupCreateEditBox( CvPopup* pPopup, CvWString szDefaultString = CvWString(), WidgetTypes eWidgetType = WIDGET_GENERAL, CvWString szHelpText = CvWString(), int iGroup = 0, PopupControlLayout ctrlLayout = POPUP_LAYOUT_STRETCH, unsigned int preferredCharWidth = 0, unsigned int maxCharCount = 256 ) override { formEdit(pPopup,szDefaultString,szHelpText,iGroup,eWidgetType,ctrlLayout,preferredCharWidth,maxCharCount); }
void popupEnableEditBox( CvPopup* pPopup, int iGroup = 0, bool bEnable = false ) override { unsupported("popupEnableEditBox"); }
void popupCreateRadioButtons( CvPopup * pPopup, int iNumButtons, int iGroup = 0, WidgetTypes eWidgetType = WIDGET_GENERAL, PopupControlLayout ctrlLayout = POPUP_LAYOUT_CENTER ) override { unsupported("popupCreateRadioButtons"); }
void popupSetRadioButtonText( CvPopup * pPopup, int iRadioButtonID, CvWString szText, int iGroup = 0, CvWString szHelpText = CvWString()) override { unsupported("popupSetRadioButtonText"); }
void popupCreateCheckBoxes( CvPopup* pPopup, int iNumBoxes, int iGroup = 0, WidgetTypes eWidgetType = WIDGET_GENERAL, PopupControlLayout ctrlLayout = POPUP_LAYOUT_CENTER ) override { formChecks(pPopup,iNumBoxes,iGroup,eWidgetType,ctrlLayout); }
void popupSetCheckBoxText( CvPopup* pPopup, int iCheckBoxID, CvWString szText, int iGroup = 0, CvWString szHelpText = CvWString()) override { formCheckText(pPopup,iCheckBoxID,szText,iGroup,szHelpText); }
void popupSetCheckBoxState( CvPopup* pPopup, int iCheckBoxID, bool bChecked, int iGroup = 0 ) override { formCheckState(pPopup,iCheckBoxID,bChecked,iGroup); }
void popupSetAsCancelled(CvPopup* pPopup) override { formValue(pPopup,X5_FORM_CANCEL); }
bool popupIsDying(CvPopup* pPopup) override { return formValue(pPopup,X5_FORM_DYING)!=0; }
void setCityTabSelectionRow(CityTabTypes eTabType) override { playerHost(X5_CITY_TAB_SET,eTabType); }
bool noTechSplash() override { return playerHost(X5_NO_TECH_SPLASH,0); }
bool isInAdvancedStart() const override { return const_cast<Feedback*>(this)->playerHost(X5_ADVANCED_START,0); }
void setInAdvancedStart(bool bAdvancedStart) override { x5abi::HostCallback host;if(!x5_builder(owner,X5_WB_SET_ADVANCED,bAdvancedStart))throw std::runtime_error("Advanced Start transition failed"); }
bool isSpaceshipScreenUp() const override { return const_cast<Feedback*>(this)->playerHost(X5_SPACE_SHIP_UP,0)!=0; }
bool isDebugMenuCreated() const override { return false;
 }
void setBusy(bool bBusy) override { playerHost(X5_BUSY_SET,bBusy); }
void getInterfaceScreenIdsForInput(std::vector<int>& aIds) override { x5abi::HostCallback host;for(size_t i=0;;++i){int32_t id;int found=x5_input_screen(owner,i,&id);if(found<0)throw std::runtime_error("invalid input screen census");if(!found)break;aIds.push_back(id);} }
void doPing(int iX, int iY, PlayerTypes ePlayer) override { x5abi::HostCallback host;x5_receive_ping_v1(owner,iX,iY,ePlayer); }
