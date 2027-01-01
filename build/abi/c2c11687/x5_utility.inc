CvDLLEntityIFaceBase* getEntityIFace() override { return entities(); }
CvDLLInterfaceIFaceBase* getInterfaceIFace() override { return &feedback_; }
CvDLLEngineIFaceBase* getEngineIFace() override { return engine(); }
CvDLLIniParserIFaceBase* getIniParserIFace() override { unsupported("getIniParserIFace"); }
CvDLLSymbolIFaceBase* getSymbolIFace() override { return &plotVisuals_; }
CvDLLFeatureIFaceBase* getFeatureIFace() override { return &plotVisuals_; }
CvDLLRouteIFaceBase* getRouteIFace() override { return &plotVisuals_; }
CvDLLPlotBuilderIFaceBase* getPlotBuilderIFace() override { return x5_plotbuilder_iface(entities()); }
CvDLLRiverIFaceBase* getRiverIFace() override { return &plotVisuals_; }
CvDLLFAStarIFaceBase* getFAStarIFace() override { return finders(); }
CvDLLXmlIFaceBase* getXMLIFace() override { return xmlInterface(); }
CvDLLFlagEntityIFaceBase* getFlagEntityIFace() override { plotVisuals_.delegate_ = entities(); return &plotVisuals_; }
CvDLLPythonIFaceBase* getPythonIFace() override { return pythonInterface(); }
void delMem(void *p) override { std::free(p); }
void* newMem(size_t size) override { return allocate(size); }
void delMem(void *p, const char* pcFile, int iLine) override { std::free(p); }
void* newMem(size_t size, const char* pcFile, int iLine) override { return allocate(size); }
void delMemArray(void *p, const char* pcFile, int iLine) override { std::free(p); }
void* newMemArray(size_t size, const char* pcFile, int iLine) override { return allocate(size); }
void* reallocMem(void* a, unsigned int uiBytes, const char* pcFile, int iLine) override { return resize(a, uiBytes); }
unsigned int memSize(void* a) override { return allocation_size(a); }
void clearVector(std::vector<int>& vec) override { unsupported("clearVector"); }
void clearVector(std::vector<uint8_t>& vec) override { unsupported("clearVector"); }
void clearVector(std::vector<float>& vec) override { unsupported("clearVector"); }
int getAssignedNetworkID(int iPlayerID) override { return x5_assigned_network_id(module_,base_,iPlayerID); }
bool isConnected(int iNetID) override { unsupported("isConnected"); }
bool isGameActive() override { x5abi::HostCallback host;return x5_sp_game_active(services_)!=0; }
int GetLocalNetworkID() override { unsupported("GetLocalNetworkID"); }
int GetSyncOOS(int iNetID) override { unsupported("GetSyncOOS"); }
int GetOptionsOOS(int iNetID) override { unsupported("GetOptionsOOS"); }
int GetLastPing(int iNetID) override { unsupported("GetLastPing"); }
bool IsModem() override { x5abi::HostCallback host; return x5_host_modem(services_,0,0)!=0; }
void SetModem(bool bModem) override { x5abi::HostCallback host; x5_host_modem(services_,1,bModem?1:0); }
void AcceptBuddy(const char * szName, int iRequestID) override { unsupported("AcceptBuddy"); }
void RejectBuddy(const char * szName, int iRequestID) override { unsupported("RejectBuddy"); }
void messageControlLog(char* s) override { message("MPLog", s, false); }
int getChtLvl() override { x5abi::HostCallback host;return x5_effective_level_v1(services_,module_,base_); }
void setChtLvl(int iLevel) override { x5abi::HostCallback host;x5_set_level_v1(services_,module_,base_,iLevel); }
bool GetWorldBuilderMode() override { return playerHost(X5_WB_MODE); }
int getCurrentLanguage() const override { return language(); }
void setCurrentLanguage(int iNewLanguage) override { x5abi::HostCallback host;x5_text_set_language(services_,iNewLanguage); }
bool isModularXMLLoading() const override { return modular(); }
bool IsPitbossHost() const override { return playerHost(X5_PITBOSS); }
CvString GetPitbossSmtpHost() const override { unsupported("GetPitbossSmtpHost"); }
CvWString GetPitbossSmtpLogin() const override { unsupported("GetPitbossSmtpLogin"); }
CvWString GetPitbossSmtpPassword() const override { unsupported("GetPitbossSmtpPassword"); }
CvString GetPitbossEmail() const override { unsupported("GetPitbossEmail"); }
void sendMessageData(CvMessageData* pData) override { x5_sp_send(services_,module_,base_,pData); }
void sendPlayerInfo(PlayerTypes eActivePlayer) override { x5abi::HostCallback host;x5_send_player_info_v1(services_,eActivePlayer); }
void sendGameInfo(const CvWString& szGameName, const CvWString& szAdminPassword) override { sendLocalGameInfo(szGameName,szAdminPassword); }
void sendPlayerOption(PlayerOptionTypes eOption, bool bValue) override { x5abi::HostCallback host;x5_option_service(services_,eOption,1,bValue); }
void sendChat(const CvWString& szChatString, ChatTargetTypes eTarget) override { unsupported("sendChat"); }
void sendPause(int iPauseID = -1) override { unsupported("sendPause"); }
void sendMPRetire() override { unsupported("sendMPRetire"); }
void sendToggleTradeMessage(PlayerTypes eWho, TradeableItems eItemType, int iData, int iOtherWho, bool bAIOffer, bool bSendToAll = false) override { unsupported("sendToggleTradeMessage"); }
void sendClearTableMessage(PlayerTypes eWhoTradingWith) override { unsupported("sendClearTableMessage"); }
void sendImplementDealMessage(PlayerTypes eOtherWho, CLinkList<TradeData>* pOurList, CLinkList<TradeData>* pTheirList) override { x5abi::HostCallback host;x5_send_offer_v1(services_,eOtherWho,pOurList,pTheirList); }
void sendContactCiv(NetContactTypes eContactType, PlayerTypes eWho) override { unsupported("sendContactCiv"); }
void sendOffer() override { unsupported("sendOffer"); }
void sendDiploEvent(PlayerTypes eWhoTradingWith, DiploEventTypes eDiploEvent, int iData1, int iData2) override { unsupported("sendDiploEvent"); }
void sendRenegotiate(PlayerTypes eWhoTradingWith) override { unsupported("sendRenegotiate"); }
void sendRenegotiateThisItem(PlayerTypes ePlayer2, TradeableItems eItemType, int iData) override { unsupported("sendRenegotiateThisItem"); }
void sendExitTrade() override { unsupported("sendExitTrade"); }
void sendKillDeal(int iDealID, bool bFromDiplomacy) override { x5abi::HostCallback host;x5_send_cancel_v1(services_,iDealID,bFromDiplomacy); }
void sendDiplomacy(PlayerTypes ePlayer, CvDiploParameters* pParams) override { unsupported("sendDiplomacy"); }
void sendPopup(PlayerTypes ePlayer, CvPopupInfo* pInfo) override { unsupported("sendPopup"); }
int getMillisecsPerTurn() override { x5abi::HostCallback host;return x5_mission_tick_ms(); }
float getSecsPerTurn() override { x5abi::HostCallback host;return x5_mission_tick_ms()/1000.0f; }
int getTurnsPerSecond() override { x5abi::HostCallback host;return 1000/x5_mission_tick_ms(); }
int getTurnsPerMinute() override { x5abi::HostCallback host;return 60000/x5_mission_tick_ms(); }
void openSlot(PlayerTypes eID) override { playerHost(X5_OPEN_SLOT,eID); }
void closeSlot(PlayerTypes eID) override { playerHost(X5_CLOSE_SLOT,eID); }
CvWString getMapScriptName() override { return mapName(); }
bool getTransferredMap() override { return false; }
bool isDescFileName(const char * szFileName) override { x5abi::HostCallback host; return x5_map_description(const_cast<char*>(szFileName)); }
bool isWBMapScript() override { unsupported("isWBMapScript"); }
bool isWBMapNoPlayers() override { unsupported("isWBMapNoPlayers"); }
bool pythonMapExists(const char * szMapName) override { x5abi::HostCallback host; return x5_map_exists(services_,const_cast<char*>(szMapName)); }
void stripSpecialCharacters(CvWString& szName) override { strip_name(szName); }
void initGlobals() override { notify(true); }
void uninitGlobals() override { notify(false); }
void callUpdater() override { x5abi::HostCallback host; x5_host_update(services_); }
bool Uncompress(uint8_t** bufIn, unsigned long* bufLenIn, unsigned long maxBufLenOut, int offset=0) override { unsupported("Uncompress"); }
bool Compress(uint8_t** bufIn, unsigned long* bufLenIn, int offset=0) override { unsupported("Compress"); }
void NiTextOut(const char* szText) override { x5abi::HostCallback host; x5_host_progress(services_,const_cast<char*>(szText)); }
void MessageBox(const char* szText, const char* szCaption) override { message(szCaption, szText, true); }
void SetDone(bool bDone) override { x5abi::HostCallback host;x5_host_set_done(services_,bDone); }
bool GetDone() override { x5abi::HostCallback host; return x5_host_done(services_); }
bool GetAutorun() override { return playerHost(X5_AUTORUN); }
void beginDiplomacy(CvDiploParameters* pDiploParams, PlayerTypes ePlayer) override { x5abi::HostCallback h;x5_diplomacy_begin(services_,pDiploParams,ePlayer); }
void endDiplomacy() override { x5abi::HostCallback h;x5_diplomacy_screen(services_,X5_DIPLO_REQUEST_CLOSE); }
bool isDiplomacy() override { x5abi::HostCallback h;return x5_diplomacy_screen(services_,X5_DIPLO_IS_OPEN)>0; }
int getDiplomacyPlayer() override { x5abi::HostCallback h;return x5_diplomacy_screen(services_,X5_DIPLO_PARTNER); }
void updateDiplomacyAttitude(bool bForce = false) override { x5abi::HostCallback host;x5_diplomacy_attitude_v1(services_,bForce); }
bool isMPDiplomacy() override { unsupported("isMPDiplomacy"); }
bool isMPDiplomacyScreenUp() override { return playerHost(X5_MP_DIPLOMACY)!=0; }
int getMPDiplomacyPlayer() override { unsupported("getMPDiplomacyPlayer"); }
void beginMPDiplomacy( PlayerTypes eWhoTalkingTo, bool bRenegotiate = false, bool bSimultaneous = true) override { unsupported("beginMPDiplomacy"); }
void endMPDiplomacy() override { x5abi::HostCallback h;if(x5_end_mp_diplomacy(services_)<0)unsupported("endMPDiplomacy owner"); }
bool getAudioDisabled() override { return audio_disabled(); }
int getAudioTagIndex(const char* szTag, int iScriptType = -1) override { return audio_tag(szTag,iScriptType); }
void DoSound( int iScriptId ) override { x5abi::HostCallback host;x5_play_general(services_,0,nullptr,iScriptId,1,0,0,0); }
void Do3DSound( int iScriptId, NiPoint3 vPosition ) override { x5abi::HostCallback host;x5_play_general(services_,0,nullptr,iScriptId,2,vPosition.x,vPosition.y,vPosition.z); }
FDataStreamBase* createFileStream() override { unsupported("createFileStream"); }
void destroyDataStream(FDataStreamBase*& stream) override { unsupported("destroyDataStream"); }
CvCacheObject* createGlobalTextCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createGlobalDefinesCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createTechInfoCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createBuildingInfoCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createUnitInfoCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createLeaderHeadInfoCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createCivilizationInfoCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createPromotionInfoCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createDiplomacyInfoCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createEventInfoCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createEventTriggerInfoCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createCivicInfoCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createHandicapInfoCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createBonusInfoCacheObject(const char* szCacheFileName) override { return nullptr; }
CvCacheObject* createImprovementInfoCacheObject(const char* szCacheFileName) override { return nullptr; }
bool cacheRead(CvCacheObject* pCache, const char* szSourceFileName=NULL) override { if (pCache) unsupported("unbound cache read"); return false; }
bool cacheWrite(CvCacheObject* pCache) override { if (pCache) unsupported("unbound cache write"); return false; }
void destroyCache(CvCacheObject*& pCache) override { if(pCache) unsupported("unbound cache destruction"); }
bool fileManagerEnabled() override { return true; }
void logMsg(const char* pLogFileName, const char* pBuf, bool bWriteToConsole=false, bool bTimeStamp=true) override { message(pLogFileName, pBuf, false); }
void logMemState(const char* msg) override { message("memstate",msg,false); }
int getSymbolID(int iID) override { x5abi::HostCallback host;return x5_font_symbol(services_,iID,0,0); }
void setSymbolID(int iID, int iValue) override { x5abi::HostCallback host;x5_font_symbol(services_,iID,1,iValue); }
std::int32_t getTextTyped(const x3textabi::Request* request) noexcept override { return x5_typed_text(services_,request); }
CvWString getObjectText(CvWString szIDTag, uint32_t uiForm, bool bNoSubs = false) override { return objectText(szIDTag,uiForm,bNoSubs); }
void addText(const char* szIDTag, const wchar_t* szString, const wchar_t* szGender = L"N", const wchar_t* szPlural = L"false") override { add_text(szIDTag,szString,szGender,szPlural); }
uint getNumForms(CvWString szIDTag) override { return forms(szIDTag); }
WorldSizeTypes getWorldSize() override { unsupported("getWorldSize"); }
uint getFrameCounter() const override { unsupported("getFrameCounter"); }
bool altKey() override { return playerHost(X5_ALT); }
bool shiftKey() override { return playerHost(X5_SHIFT); }
bool ctrlKey() override { return playerHost(X5_CTRL); }
bool scrollLock() override { unsupported("scrollLock"); }
bool capsLock() override { unsupported("capsLock"); }
bool numLock() override { unsupported("numLock"); }
void ProfilerBegin() override { unsupported("ProfilerBegin"); }
void ProfilerEnd() override { unsupported("ProfilerEnd"); }
void BeginSample(ProfileSample *pSample) override { unsupported("BeginSample"); }
void EndSample(ProfileSample *pSample) override { unsupported("EndSample"); }
bool isGameInitializing() override { x5abi::HostCallback host;return x5_host_game_initializing(services_)!=0; }
void enumerateFiles(std::vector<CvString>& files, const char* szPattern) override { enumerate(files,szPattern); }
void enumerateModuleFiles(std::vector<CvString>& aszFiles, const CvString& refcstrRootDirectory, const CvString& refcstrModularDirectory, const CvString& refcstrExtension, bool bSearchSubdirectories) override { unsupported("enumerateModuleFiles"); }
void SaveGame(SaveGameTypes eSaveGame) override { x5abi::HostCallback h;x5_request_file(services_,X5_FILE_SAVE,eSaveGame); }
void LoadGame() override { x5abi::HostCallback h;x5_request_file(services_,X5_FILE_LOAD,SAVEGAME_NORMAL); }
int loadReplays(std::vector<CvReplayInfo*>& listReplays) override { return x5_hof_scan(services_,&listReplays,modName(true)); }
void QuickSave() override { x5abi::HostCallback h;x5_request_file(services_,X5_FILE_QUICK_SAVE,SAVEGAME_QUICK); }
void QuickLoad() override { x5abi::HostCallback h;x5_request_file(services_,X5_FILE_QUICK_LOAD,SAVEGAME_QUICK); }
void sendPbemTurn(PlayerTypes ePlayer) override { unsupported("sendPbemTurn"); }
void getPassword(PlayerTypes ePlayer) override { unsupported("getPassword"); }
bool getGraphicOption(GraphicOptionTypes eGraphicOption) override { x5abi::HostCallback host;return x5_graphics_option(services_,eGraphicOption)>0; }
bool getPlayerOption(PlayerOptionTypes ePlayerOption) override { x5abi::HostCallback host;return x5_option_service(services_,ePlayerOption,0,0); }
int getMainMenu() override { unsupported("getMainMenu"); }
bool isFMPMgrHost() override { unsupported("isFMPMgrHost"); }
bool isFMPMgrPublic() override { unsupported("isFMPMgrPublic"); }
void handleRetirement(PlayerTypes ePlayer) override { unsupported("handleRetirement"); }
PlayerTypes getFirstBadConnection() override { return static_cast<PlayerTypes>(playerHost(X5_SP_BAD_CONNECTION)); }
int getConnState(PlayerTypes ePlayer) override { unsupported("getConnState"); }
bool ChangeINIKeyValue(const char* szGroupKey, const char* szKeyValue, const char* szOut) override { x5abi::HostCallback host;return x5_host_ini_set(services_,const_cast<char*>(szGroupKey),const_cast<char*>(szKeyValue),const_cast<char*>(szOut))>0; }
char* md5String(char* szString) override { return retainDigest(szString); }
const char* getModName(bool bFullPath = true) const override { return modName(bFullPath); }
bool hasSkippedSaveChecksum() const override { return playerHost(X5_SKIPPED_SAVE_CHECKSUM)!=0; }
void reportStatistics() override { x5abi::HostCallback h;x5_report_statistics(services_); }
bool x5MouseButtonHeld(int button) override { return playerHost(X5_MOUSE_DOWN,button)!=0; }
int x5ClientInput(int field) override { return playerHost(X5_CLIENT_INPUT,field); }
const char* x5ResourceDirectory(bool writable) const override { return resourceDirectory(writable); }
bool x5ReadAsset(const char* path, std::vector<uint8_t>& bytes) override { return readAsset(path,bytes); }
bool x5HasModAsset(const char* path) override { return hasModAsset(path); }
void x5ModEntries(const char* path, std::vector<std::pair<CvString, bool>>& entries) override { modEntries(path,entries); }
