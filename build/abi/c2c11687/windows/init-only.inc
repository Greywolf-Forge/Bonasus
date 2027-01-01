class InitOnlyUtility final : public CvDLLUtilityIFaceBase {
public:
  CvDLLEntityIFaceBase* getEntityIFace() override { throw std::runtime_error("getEntityIFace"); }
  CvDLLInterfaceIFaceBase* getInterfaceIFace() override { throw std::runtime_error("getInterfaceIFace"); }
  CvDLLEngineIFaceBase* getEngineIFace() override { throw std::runtime_error("getEngineIFace"); }
  CvDLLIniParserIFaceBase* getIniParserIFace() override { throw std::runtime_error("getIniParserIFace"); }
  CvDLLSymbolIFaceBase* getSymbolIFace() override { throw std::runtime_error("getSymbolIFace"); }
  CvDLLFeatureIFaceBase* getFeatureIFace() override { throw std::runtime_error("getFeatureIFace"); }
  CvDLLRouteIFaceBase* getRouteIFace() override { throw std::runtime_error("getRouteIFace"); }
  CvDLLPlotBuilderIFaceBase* getPlotBuilderIFace() override { throw std::runtime_error("getPlotBuilderIFace"); }
  CvDLLRiverIFaceBase* getRiverIFace() override { throw std::runtime_error("getRiverIFace"); }
  CvDLLFAStarIFaceBase* getFAStarIFace() override { throw std::runtime_error("getFAStarIFace"); }
  CvDLLXmlIFaceBase* getXMLIFace() override { throw std::runtime_error("getXMLIFace"); }
  CvDLLFlagEntityIFaceBase* getFlagEntityIFace() override { throw std::runtime_error("getFlagEntityIFace"); }
  CvDLLPythonIFaceBase* getPythonIFace() override { throw std::runtime_error("getPythonIFace"); }
  void delMem(void *p) override { ::operator delete(p); }
  void* newMem(size_t size) override { return ::operator new(size); }
  void delMem(void *p, const char* pcFile, int iLine) override { ::operator delete(p); }
  void* newMem(size_t size, const char* pcFile, int iLine) override { return ::operator new(size); }
  void delMemArray(void *p, const char* pcFile, int iLine) override { ::operator delete[](p); }
  void* newMemArray(size_t size, const char* pcFile, int iLine) override { return ::operator new[](size); }
  void* reallocMem(void* a, unsigned int uiBytes, const char* pcFile, int iLine) override { throw std::runtime_error("reallocMem"); }
  unsigned int memSize(void* a) override { throw std::runtime_error("memSize"); }
  void clearVector(std::vector<int>& vec) override { throw std::runtime_error("clearVector"); }
  void clearVector(std::vector<uint8_t>& vec) override { throw std::runtime_error("clearVector"); }
  void clearVector(std::vector<float>& vec) override { throw std::runtime_error("clearVector"); }
  int getAssignedNetworkID(int iPlayerID) override { throw std::runtime_error("getAssignedNetworkID"); }
  bool isConnected(int iNetID) override { throw std::runtime_error("isConnected"); }
  bool isGameActive() override { throw std::runtime_error("isGameActive"); }
  int GetLocalNetworkID() override { throw std::runtime_error("GetLocalNetworkID"); }
  int GetSyncOOS(int iNetID) override { throw std::runtime_error("GetSyncOOS"); }
  int GetOptionsOOS(int iNetID) override { throw std::runtime_error("GetOptionsOOS"); }
  int GetLastPing(int iNetID) override { throw std::runtime_error("GetLastPing"); }
  bool IsModem() override { throw std::runtime_error("IsModem"); }
  void SetModem(bool bModem) override { throw std::runtime_error("SetModem"); }
  void AcceptBuddy(const char * szName, int iRequestID) override { throw std::runtime_error("AcceptBuddy"); }
  void RejectBuddy(const char * szName, int iRequestID) override { throw std::runtime_error("RejectBuddy"); }
  void messageControlLog(char* s) override { throw std::runtime_error("messageControlLog"); }
  int getChtLvl() override { throw std::runtime_error("getChtLvl"); }
  void setChtLvl(int iLevel) override { throw std::runtime_error("setChtLvl"); }
  bool GetWorldBuilderMode() override { throw std::runtime_error("GetWorldBuilderMode"); }
  int getCurrentLanguage() const override { throw std::runtime_error("getCurrentLanguage"); }
  void setCurrentLanguage(int iNewLanguage) override { throw std::runtime_error("setCurrentLanguage"); }
  bool isModularXMLLoading() const override { throw std::runtime_error("isModularXMLLoading"); }
  bool IsPitbossHost() const override { throw std::runtime_error("IsPitbossHost"); }
  CvString GetPitbossSmtpHost() const override { throw std::runtime_error("GetPitbossSmtpHost"); }
  CvWString GetPitbossSmtpLogin() const override { throw std::runtime_error("GetPitbossSmtpLogin"); }
  CvWString GetPitbossSmtpPassword() const override { throw std::runtime_error("GetPitbossSmtpPassword"); }
  CvString GetPitbossEmail() const override { throw std::runtime_error("GetPitbossEmail"); }
  void sendMessageData(CvMessageData* pData) override { throw std::runtime_error("sendMessageData"); }
  void sendPlayerInfo(PlayerTypes eActivePlayer) override { throw std::runtime_error("sendPlayerInfo"); }
  void sendGameInfo(const CvWString& szGameName, const CvWString& szAdminPassword) override { throw std::runtime_error("sendGameInfo"); }
  void sendPlayerOption(PlayerOptionTypes eOption, bool bValue) override { throw std::runtime_error("sendPlayerOption"); }
  void sendChat(const CvWString& szChatString, ChatTargetTypes eTarget) override { throw std::runtime_error("sendChat"); }
  void sendPause(int iPauseID = -1) override { throw std::runtime_error("sendPause"); }
  void sendMPRetire() override { throw std::runtime_error("sendMPRetire"); }
  void sendToggleTradeMessage(PlayerTypes eWho, TradeableItems eItemType, int iData, int iOtherWho, bool bAIOffer, bool bSendToAll = false) override { throw std::runtime_error("sendToggleTradeMessage"); }
  void sendClearTableMessage(PlayerTypes eWhoTradingWith) override { throw std::runtime_error("sendClearTableMessage"); }
  void sendImplementDealMessage(PlayerTypes eOtherWho, CLinkList<TradeData>* pOurList, CLinkList<TradeData>* pTheirList) override { throw std::runtime_error("sendImplementDealMessage"); }
  void sendContactCiv(NetContactTypes eContactType, PlayerTypes eWho) override { throw std::runtime_error("sendContactCiv"); }
  void sendOffer() override { throw std::runtime_error("sendOffer"); }
  void sendDiploEvent(PlayerTypes eWhoTradingWith, DiploEventTypes eDiploEvent, int iData1, int iData2) override { throw std::runtime_error("sendDiploEvent"); }
  void sendRenegotiate(PlayerTypes eWhoTradingWith) override { throw std::runtime_error("sendRenegotiate"); }
  void sendRenegotiateThisItem(PlayerTypes ePlayer2, TradeableItems eItemType, int iData) override { throw std::runtime_error("sendRenegotiateThisItem"); }
  void sendExitTrade() override { throw std::runtime_error("sendExitTrade"); }
  void sendKillDeal(int iDealID, bool bFromDiplomacy) override { throw std::runtime_error("sendKillDeal"); }
  void sendDiplomacy(PlayerTypes ePlayer, CvDiploParameters* pParams) override { throw std::runtime_error("sendDiplomacy"); }
  void sendPopup(PlayerTypes ePlayer, CvPopupInfo* pInfo) override { throw std::runtime_error("sendPopup"); }
  int getMillisecsPerTurn() override { throw std::runtime_error("getMillisecsPerTurn"); }
  float getSecsPerTurn() override { throw std::runtime_error("getSecsPerTurn"); }
  int getTurnsPerSecond() override { throw std::runtime_error("getTurnsPerSecond"); }
  int getTurnsPerMinute() override { throw std::runtime_error("getTurnsPerMinute"); }
  void openSlot(PlayerTypes eID) override { throw std::runtime_error("openSlot"); }
  void closeSlot(PlayerTypes eID) override { throw std::runtime_error("closeSlot"); }
  CvWString getMapScriptName() override { throw std::runtime_error("getMapScriptName"); }
  bool getTransferredMap() override { throw std::runtime_error("getTransferredMap"); }
  bool isDescFileName(const char * szFileName) override { throw std::runtime_error("isDescFileName"); }
  bool isWBMapScript() override { throw std::runtime_error("isWBMapScript"); }
  bool isWBMapNoPlayers() override { throw std::runtime_error("isWBMapNoPlayers"); }
  bool pythonMapExists(const char * szMapName) override { throw std::runtime_error("pythonMapExists"); }
  void stripSpecialCharacters(CvWString& szName) override { throw std::runtime_error("stripSpecialCharacters"); }
  void initGlobals() override { throw std::runtime_error("initGlobals"); }
  void uninitGlobals() override { throw std::runtime_error("uninitGlobals"); }
  void callUpdater() override { throw std::runtime_error("callUpdater"); }
  bool Uncompress(uint8_t** bufIn, unsigned long* bufLenIn, unsigned long maxBufLenOut, int offset=0) override { throw std::runtime_error("Uncompress"); }
  bool Compress(uint8_t** bufIn, unsigned long* bufLenIn, int offset=0) override { throw std::runtime_error("Compress"); }
  void NiTextOut(const char* szText) override { throw std::runtime_error("NiTextOut"); }
  void MessageBox(const char* szText, const char* szCaption) override { throw std::runtime_error(szText); }
  void SetDone(bool bDone) override { throw std::runtime_error("SetDone"); }
  bool GetDone() override { throw std::runtime_error("GetDone"); }
  bool GetAutorun() override { throw std::runtime_error("GetAutorun"); }
  void beginDiplomacy(CvDiploParameters* pDiploParams, PlayerTypes ePlayer) override { throw std::runtime_error("beginDiplomacy"); }
  void endDiplomacy() override { throw std::runtime_error("endDiplomacy"); }
  bool isDiplomacy() override { throw std::runtime_error("isDiplomacy"); }
  int getDiplomacyPlayer() override { throw std::runtime_error("getDiplomacyPlayer"); }
  void updateDiplomacyAttitude(bool bForce = false) override { throw std::runtime_error("updateDiplomacyAttitude"); }
  bool isMPDiplomacy() override { throw std::runtime_error("isMPDiplomacy"); }
  bool isMPDiplomacyScreenUp() override { throw std::runtime_error("isMPDiplomacyScreenUp"); }
  int getMPDiplomacyPlayer() override { throw std::runtime_error("getMPDiplomacyPlayer"); }
  void beginMPDiplomacy( PlayerTypes eWhoTalkingTo, bool bRenegotiate = false, bool bSimultaneous = true) override { throw std::runtime_error("beginMPDiplomacy"); }
  void endMPDiplomacy() override { throw std::runtime_error("endMPDiplomacy"); }
  bool getAudioDisabled() override { throw std::runtime_error("getAudioDisabled"); }
  int getAudioTagIndex(const char* szTag, int iScriptType = -1) override { throw std::runtime_error("getAudioTagIndex"); }
  void DoSound( int iScriptId ) override { throw std::runtime_error("DoSound"); }
  void Do3DSound( int iScriptId, NiPoint3 vPosition ) override { throw std::runtime_error("Do3DSound"); }
  FDataStreamBase* createFileStream() override { throw std::runtime_error("createFileStream"); }
  void destroyDataStream(FDataStreamBase*& stream) override { throw std::runtime_error("destroyDataStream"); }
  CvCacheObject* createGlobalTextCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createGlobalTextCacheObject"); }
  CvCacheObject* createGlobalDefinesCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createGlobalDefinesCacheObject"); }
  CvCacheObject* createTechInfoCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createTechInfoCacheObject"); }
  CvCacheObject* createBuildingInfoCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createBuildingInfoCacheObject"); }
  CvCacheObject* createUnitInfoCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createUnitInfoCacheObject"); }
  CvCacheObject* createLeaderHeadInfoCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createLeaderHeadInfoCacheObject"); }
  CvCacheObject* createCivilizationInfoCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createCivilizationInfoCacheObject"); }
  CvCacheObject* createPromotionInfoCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createPromotionInfoCacheObject"); }
  CvCacheObject* createDiplomacyInfoCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createDiplomacyInfoCacheObject"); }
  CvCacheObject* createEventInfoCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createEventInfoCacheObject"); }
  CvCacheObject* createEventTriggerInfoCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createEventTriggerInfoCacheObject"); }
  CvCacheObject* createCivicInfoCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createCivicInfoCacheObject"); }
  CvCacheObject* createHandicapInfoCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createHandicapInfoCacheObject"); }
  CvCacheObject* createBonusInfoCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createBonusInfoCacheObject"); }
  CvCacheObject* createImprovementInfoCacheObject(const char* szCacheFileName) override { throw std::runtime_error("createImprovementInfoCacheObject"); }
  bool cacheRead(CvCacheObject* pCache, const char* szSourceFileName=NULL) override { throw std::runtime_error("cacheRead"); }
  bool cacheWrite(CvCacheObject* pCache) override { throw std::runtime_error("cacheWrite"); }
  void destroyCache(CvCacheObject*& pCache) override { throw std::runtime_error("destroyCache"); }
  bool fileManagerEnabled() override { throw std::runtime_error("fileManagerEnabled"); }
  void logMsg(const char* pLogFileName, const char* pBuf, bool bWriteToConsole=false, bool bTimeStamp=true) override { throw std::runtime_error("logMsg"); }
  void logMemState(const char* msg) override { throw std::runtime_error("logMemState"); }
  int getSymbolID(int iID) override { throw std::runtime_error("getSymbolID"); }
  void setSymbolID(int iID, int iValue) override { throw std::runtime_error("setSymbolID"); }
  std::int32_t getTextTyped(const x3textabi::Request* request) noexcept override { std::terminate(); }
  CvWString getObjectText(CvWString szIDTag, uint32_t uiForm, bool bNoSubs = false) override { throw std::runtime_error("getObjectText"); }
  void addText(const char* szIDTag, const wchar_t* szString, const wchar_t* szGender = L"N", const wchar_t* szPlural = L"false") override { throw std::runtime_error("addText"); }
  uint getNumForms(CvWString szIDTag) override { throw std::runtime_error("getNumForms"); }
  WorldSizeTypes getWorldSize() override { throw std::runtime_error("getWorldSize"); }
  uint getFrameCounter() const override { throw std::runtime_error("getFrameCounter"); }
  bool altKey() override { throw std::runtime_error("altKey"); }
  bool shiftKey() override { throw std::runtime_error("shiftKey"); }
  bool ctrlKey() override { throw std::runtime_error("ctrlKey"); }
  bool scrollLock() override { throw std::runtime_error("scrollLock"); }
  bool capsLock() override { throw std::runtime_error("capsLock"); }
  bool numLock() override { throw std::runtime_error("numLock"); }
  void ProfilerBegin() override { throw std::runtime_error("ProfilerBegin"); }
  void ProfilerEnd() override { throw std::runtime_error("ProfilerEnd"); }
  void BeginSample(ProfileSample *pSample) override { throw std::runtime_error("BeginSample"); }
  void EndSample(ProfileSample *pSample) override { throw std::runtime_error("EndSample"); }
  bool isGameInitializing() override { throw std::runtime_error("isGameInitializing"); }
  void enumerateFiles(std::vector<CvString>& files, const char* szPattern) override { throw std::runtime_error("enumerateFiles"); }
  void enumerateModuleFiles(std::vector<CvString>& aszFiles, const CvString& refcstrRootDirectory, const CvString& refcstrModularDirectory, const CvString& refcstrExtension, bool bSearchSubdirectories) override { throw std::runtime_error("enumerateModuleFiles"); }
  void SaveGame(SaveGameTypes eSaveGame) override { throw std::runtime_error("SaveGame"); }
  void LoadGame() override { throw std::runtime_error("LoadGame"); }
  int loadReplays(std::vector<CvReplayInfo*>& listReplays) override { throw std::runtime_error("loadReplays"); }
  void QuickSave() override { throw std::runtime_error("QuickSave"); }
  void QuickLoad() override { throw std::runtime_error("QuickLoad"); }
  void sendPbemTurn(PlayerTypes ePlayer) override { throw std::runtime_error("sendPbemTurn"); }
  void getPassword(PlayerTypes ePlayer) override { throw std::runtime_error("getPassword"); }
  bool getGraphicOption(GraphicOptionTypes eGraphicOption) override { throw std::runtime_error("getGraphicOption"); }
  bool getPlayerOption(PlayerOptionTypes ePlayerOption) override { throw std::runtime_error("getPlayerOption"); }
  int getMainMenu() override { throw std::runtime_error("getMainMenu"); }
  bool isFMPMgrHost() override { throw std::runtime_error("isFMPMgrHost"); }
  bool isFMPMgrPublic() override { throw std::runtime_error("isFMPMgrPublic"); }
  void handleRetirement(PlayerTypes ePlayer) override { throw std::runtime_error("handleRetirement"); }
  PlayerTypes getFirstBadConnection() override { throw std::runtime_error("getFirstBadConnection"); }
  int getConnState(PlayerTypes ePlayer) override { throw std::runtime_error("getConnState"); }
  bool ChangeINIKeyValue(const char* szGroupKey, const char* szKeyValue, const char* szOut) override { throw std::runtime_error("ChangeINIKeyValue"); }
  char* md5String(char* szString) override { throw std::runtime_error("md5String"); }
  const char* getModName(bool bFullPath = true) const override { throw std::runtime_error("getModName"); }
  bool hasSkippedSaveChecksum() const override { throw std::runtime_error("hasSkippedSaveChecksum"); }
  void reportStatistics() override { throw std::runtime_error("reportStatistics"); }
  bool x5MouseButtonHeld(int button) override { throw std::runtime_error("x5MouseButtonHeld"); }
  int x5ClientInput(int field) override { throw std::runtime_error("x5ClientInput"); }
  const char* x5ResourceDirectory(bool writable) const override { throw std::runtime_error("x5ResourceDirectory"); }
  bool x5ReadAsset(const char* path, std::vector<uint8_t>& bytes) override { throw std::runtime_error("x5ReadAsset"); }
  bool x5HasModAsset(const char* path) override { throw std::runtime_error("x5HasModAsset"); }
  void x5ModEntries(const char* path, std::vector<std::pair<CvString, bool>>& entries) override { throw std::runtime_error("x5ModEntries"); }
};
