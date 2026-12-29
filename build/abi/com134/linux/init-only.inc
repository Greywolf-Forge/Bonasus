constexpr int x5_named_option_version = 2;


#include <climits>
class InitOnlyUtility final : public CvDLLUtilityIFaceBase {
public:
    CvDLLEntityIFaceBase* getEntityIFace() override { unsupported("getEntityIFace"); }
    CvDLLInterfaceIFaceBase* getInterfaceIFace() override { unsupported("getInterfaceIFace"); }
    CvDLLEngineIFaceBase* getEngineIFace() override { unsupported("getEngineIFace"); }
    CvDLLIniParserIFaceBase* getIniParserIFace() override { unsupported("getIniParserIFace"); }
    CvDLLSymbolIFaceBase* getSymbolIFace() override { unsupported("getSymbolIFace"); }
    CvDLLFeatureIFaceBase* getFeatureIFace() override { unsupported("getFeatureIFace"); }
    CvDLLRouteIFaceBase* getRouteIFace() override { unsupported("getRouteIFace"); }
    CvDLLPlotBuilderIFaceBase* getPlotBuilderIFace() override { unsupported("getPlotBuilderIFace"); }
    CvDLLRiverIFaceBase* getRiverIFace() override { unsupported("getRiverIFace"); }
    CvDLLFAStarIFaceBase* getFAStarIFace() override { unsupported("getFAStarIFace"); }
    CvDLLXmlIFaceBase* getXMLIFace() override { unsupported("getXMLIFace"); }
    CvDLLFlagEntityIFaceBase* getFlagEntityIFace() override { unsupported("getFlagEntityIFace"); }
    CvDLLPythonIFaceBase* getPythonIFace() override { unsupported("getPythonIFace"); }
    void delMem(void *p) override { ++free_calls; std::free(p); }
    void* newMem(size_t size) override { ++alloc_calls; return allocate(size); }
    void delMem(void *p, const char* pcFile, int iLine) override { ++free_calls; std::free(p); }
    void* newMem(size_t size, const char* pcFile, int iLine) override { ++alloc_calls; return allocate(size); }
    void delMemArray(void *p, const char* pcFile, int iLine) override { ++free_calls; std::free(p); }
    void* newMemArray(size_t size, const char* pcFile, int iLine) override { ++alloc_calls; return allocate(size); }
    void* reallocMem(void* a, unsigned int uiBytes, const char* pcFile, int iLine) override { ++realloc_calls; void* p = std::realloc(a, uiBytes); if (!p && uiBytes) std::abort(); return p; }
    unsigned int memSize(void* a) override { ++size_calls; const std::size_t size = a ? malloc_usable_size(a) : 0u; if (size > UINT_MAX) std::abort(); return static_cast<unsigned int>(size); }
    void clearVector(std::vector<int>& vec) override { unsupported("clearVector"); }
    void clearVector(std::vector<byte>& vec) override { unsupported("clearVector"); }
    void clearVector(std::vector<float>& vec) override { unsupported("clearVector"); }
    int getAssignedNetworkID(int iPlayerID) override { unsupported("getAssignedNetworkID"); }
    bool isConnected(int iNetID) override { unsupported("isConnected"); }
    bool isGameActive() override { unsupported("isGameActive"); }
    int GetLocalNetworkID() override { unsupported("GetLocalNetworkID"); }
    int GetSyncOOS(int iNetID) override { unsupported("GetSyncOOS"); }
    int GetOptionsOOS(int iNetID) override { unsupported("GetOptionsOOS"); }
    int GetLastPing(int iNetID) override { unsupported("GetLastPing"); }
    bool IsModem() override { unsupported("IsModem"); }
    void SetModem(bool bModem) override { unsupported("SetModem"); }
    void AcceptBuddy(const char * szName, int iRequestID) override { unsupported("AcceptBuddy"); }
    void RejectBuddy(const char * szName, int iRequestID) override { unsupported("RejectBuddy"); }
    void messageControlLog(char* s) override { unsupported("messageControlLog"); }
    int getChtLvl() override { unsupported("getChtLvl"); }
    void setChtLvl(int iLevel) override { unsupported("setChtLvl"); }
    bool GetWorldBuilderMode() override { unsupported("GetWorldBuilderMode"); }
    int getCurrentLanguage() const override { unsupported("getCurrentLanguage"); }
    void setCurrentLanguage(int iNewLanguage) override { unsupported("setCurrentLanguage"); }
    bool isModularXMLLoading() const override { unsupported("isModularXMLLoading"); }
    bool IsPitbossHost() const override { unsupported("IsPitbossHost"); }
    CvString GetPitbossSmtpHost() const override { unsupported("GetPitbossSmtpHost"); }
    CvWString GetPitbossSmtpLogin() const override { unsupported("GetPitbossSmtpLogin"); }
    CvWString GetPitbossSmtpPassword() const override { unsupported("GetPitbossSmtpPassword"); }
    CvString GetPitbossEmail() const override { unsupported("GetPitbossEmail"); }
    void sendMessageData(CvMessageData* pData) override { unsupported("sendMessageData"); }
    void sendPlayerInfo(PlayerTypes eActivePlayer) override { unsupported("sendPlayerInfo"); }
    void sendGameInfo(const CvWString& szGameName, const CvWString& szAdminPassword) override { unsupported("sendGameInfo"); }
    void sendPlayerOption(PlayerOptionTypes eOption, bool bValue) override { unsupported("sendPlayerOption"); }
    void sendChat(const CvWString& szChatString, ChatTargetTypes eTarget) override { unsupported("sendChat"); }
    void sendPause(int iPauseID = -1) override { unsupported("sendPause"); }
    void sendMPRetire() override { unsupported("sendMPRetire"); }
    void sendToggleTradeMessage(PlayerTypes eWho, TradeableItems eItemType, int iData, int iOtherWho, bool bAIOffer, bool bSendToAll = false) override { unsupported("sendToggleTradeMessage"); }
    void sendClearTableMessage(PlayerTypes eWhoTradingWith) override { unsupported("sendClearTableMessage"); }
    void sendImplementDealMessage(PlayerTypes eOtherWho, CLinkList<TradeData>* pOurList, CLinkList<TradeData>* pTheirList) override { unsupported("sendImplementDealMessage"); }
    void sendContactCiv(NetContactTypes eContactType, PlayerTypes eWho) override { unsupported("sendContactCiv"); }
    void sendOffer() override { unsupported("sendOffer"); }
    void sendDiploEvent(PlayerTypes eWhoTradingWith, DiploEventTypes eDiploEvent, int iData1, int iData2) override { unsupported("sendDiploEvent"); }
    void sendRenegotiate(PlayerTypes eWhoTradingWith) override { unsupported("sendRenegotiate"); }
    void sendRenegotiateThisItem(PlayerTypes ePlayer2, TradeableItems eItemType, int iData) override { unsupported("sendRenegotiateThisItem"); }
    void sendExitTrade() override { unsupported("sendExitTrade"); }
    void sendKillDeal(int iDealID, bool bFromDiplomacy) override { unsupported("sendKillDeal"); }
    void sendDiplomacy(PlayerTypes ePlayer, CvDiploParameters* pParams) override { unsupported("sendDiplomacy"); }
    void sendPopup(PlayerTypes ePlayer, CvPopupInfo* pInfo) override { unsupported("sendPopup"); }
    int getMillisecsPerTurn() override { unsupported("getMillisecsPerTurn"); }
    float getSecsPerTurn() override { unsupported("getSecsPerTurn"); }
    int getTurnsPerSecond() override { unsupported("getTurnsPerSecond"); }
    int getTurnsPerMinute() override { unsupported("getTurnsPerMinute"); }
    void openSlot(PlayerTypes eID) override { unsupported("openSlot"); }
    void closeSlot(PlayerTypes eID) override { unsupported("closeSlot"); }
    CvWString getMapScriptName() override { unsupported("getMapScriptName"); }
    bool getTransferredMap() override { unsupported("getTransferredMap"); }
    bool isDescFileName(const char * szFileName) override { unsupported("isDescFileName"); }
    bool isWBMapScript() override { unsupported("isWBMapScript"); }
    bool isWBMapNoPlayers() override { unsupported("isWBMapNoPlayers"); }
    bool pythonMapExists(const char * szMapName) override { unsupported("pythonMapExists"); }
    void stripSpecialCharacters(CvWString& szName) override { unsupported("stripSpecialCharacters"); }
    void initGlobals() override { if (phase_active) unsupported("duplicate initGlobals"); phase_active = true; ++init_calls; std::fputs("host initGlobals: init-only; EXE services unsupported\n", stderr); }

    void uninitGlobals() override {  if (!phase_active) unsupported("unpaired uninitGlobals"); phase_active = false; ++uninit_calls; std::fputs("host uninitGlobals: init-only\n", stderr); }
    void callUpdater() override { unsupported("callUpdater"); }
    bool Uncompress(byte** bufIn, unsigned long* bufLenIn, unsigned long maxBufLenOut, int offset=0) override { unsupported("Uncompress"); }
    bool Compress(byte** bufIn, unsigned long* bufLenIn, int offset=0) override { unsupported("Compress"); }
    void NiTextOut(const TCHAR* szText) override { unsupported("NiTextOut"); }
    void MessageBox(const TCHAR* szText, const TCHAR* szCaption) override { unsupported("MessageBox"); }
    void SetDone(bool bDone) override { unsupported("SetDone"); }
    bool GetDone() override { return false; }
    bool GetAutorun() override { unsupported("GetAutorun"); }
    void beginDiplomacy(CvDiploParameters* pDiploParams, PlayerTypes ePlayer) override { unsupported("beginDiplomacy"); }
    void endDiplomacy() override { unsupported("endDiplomacy"); }
    bool isDiplomacy() override { unsupported("isDiplomacy"); }
    int getDiplomacyPlayer() override { unsupported("getDiplomacyPlayer"); }
    void updateDiplomacyAttitude(bool bForce = false) override { unsupported("updateDiplomacyAttitude"); }
    bool isMPDiplomacy() override { unsupported("isMPDiplomacy"); }
    bool isMPDiplomacyScreenUp() override { unsupported("isMPDiplomacyScreenUp"); }
    int getMPDiplomacyPlayer() override { unsupported("getMPDiplomacyPlayer"); }
    void beginMPDiplomacy( PlayerTypes eWhoTalkingTo, bool bRenegotiate = false, bool bSimultaneous = true) override { unsupported("beginMPDiplomacy"); }
    void endMPDiplomacy() override { unsupported("endMPDiplomacy"); }
    bool getAudioDisabled() override { unsupported("getAudioDisabled"); }
    int getAudioTagIndex(const TCHAR* szTag, int iScriptType = -1) override { unsupported("getAudioTagIndex"); }
    void DoSound( int iScriptId ) override { unsupported("DoSound"); }
    void Do3DSound( int iScriptId, NiPoint3 vPosition ) override { unsupported("Do3DSound"); }
    FDataStreamBase* createFileStream() override { unsupported("createFileStream"); }
    void destroyDataStream(FDataStreamBase*& stream) override { unsupported("destroyDataStream"); }
    CvCacheObject* createGlobalTextCacheObject(const TCHAR* szCacheFileName) override { unsupported("createGlobalTextCacheObject"); }
    CvCacheObject* createGlobalDefinesCacheObject(const TCHAR* szCacheFileName) override { unsupported("createGlobalDefinesCacheObject"); }
    CvCacheObject* createTechInfoCacheObject(const TCHAR* szCacheFileName) override { unsupported("createTechInfoCacheObject"); }
    CvCacheObject* createBuildingInfoCacheObject(const TCHAR* szCacheFileName) override { unsupported("createBuildingInfoCacheObject"); }
    CvCacheObject* createUnitInfoCacheObject(const TCHAR* szCacheFileName) override { unsupported("createUnitInfoCacheObject"); }
    CvCacheObject* createLeaderHeadInfoCacheObject(const TCHAR* szCacheFileName) override { unsupported("createLeaderHeadInfoCacheObject"); }
    CvCacheObject* createCivilizationInfoCacheObject(const TCHAR* szCacheFileName) override { unsupported("createCivilizationInfoCacheObject"); }
    CvCacheObject* createPromotionInfoCacheObject(const TCHAR* szCacheFileName) override { unsupported("createPromotionInfoCacheObject"); }
    CvCacheObject* createDiplomacyInfoCacheObject(const TCHAR* szCacheFileName) override { unsupported("createDiplomacyInfoCacheObject"); }
    CvCacheObject* createEventInfoCacheObject(const TCHAR* szCacheFileName) override { unsupported("createEventInfoCacheObject"); }
    CvCacheObject* createEventTriggerInfoCacheObject(const TCHAR* szCacheFileName) override { unsupported("createEventTriggerInfoCacheObject"); }
    CvCacheObject* createCivicInfoCacheObject(const TCHAR* szCacheFileName) override { unsupported("createCivicInfoCacheObject"); }
    CvCacheObject* createHandicapInfoCacheObject(const TCHAR* szCacheFileName) override { unsupported("createHandicapInfoCacheObject"); }
    CvCacheObject* createBonusInfoCacheObject(const TCHAR* szCacheFileName) override { unsupported("createBonusInfoCacheObject"); }
    CvCacheObject* createImprovementInfoCacheObject(const TCHAR* szCacheFileName) override { unsupported("createImprovementInfoCacheObject"); }
    bool cacheRead(CvCacheObject* pCache, const TCHAR* szSourceFileName=NULL) override { unsupported("cacheRead"); }
    bool cacheWrite(CvCacheObject* pCache) override { unsupported("cacheWrite"); }
    void destroyCache(CvCacheObject*& pCache) override { unsupported("destroyCache"); }
    bool fileManagerEnabled() override { unsupported("fileManagerEnabled"); }
    void logMsg(const TCHAR* pLogFileName, const TCHAR* pBuf, bool bWriteToConsole=false, bool bTimeStamp=true) override { unsupported("logMsg"); }
    void logMemState(const char* msg) override { unsupported("logMemState"); }
    int getSymbolID(int iID) override { unsupported("getSymbolID"); }
    void setSymbolID(int iID, int iValue) override { unsupported("setSymbolID"); }
    std::int32_t getTextTyped(const x3textabi::Request* request) noexcept override { unsupported("getText"); }
    CvWString getObjectText(CvWString szIDTag, uint uiForm, bool bNoSubs = false) override { unsupported("getObjectText"); }
    void addText(const TCHAR* szIDTag, const wchar* szString, const wchar* szGender = L"N", const wchar* szPlural = L"false") override { unsupported("addText"); }
    uint getNumForms(CvWString szIDTag) override { unsupported("getNumForms"); }
    WorldSizeTypes getWorldSize() override { unsupported("getWorldSize"); }
    uint getFrameCounter() const override { unsupported("getFrameCounter"); }
    bool altKey() override { unsupported("altKey"); }
    bool shiftKey() override { unsupported("shiftKey"); }
    bool ctrlKey() override { unsupported("ctrlKey"); }
    bool scrollLock() override { unsupported("scrollLock"); }
    bool capsLock() override { unsupported("capsLock"); }
    bool numLock() override { unsupported("numLock"); }
    void ProfilerBegin() override { unsupported("ProfilerBegin"); }
    void ProfilerEnd() override { unsupported("ProfilerEnd"); }
    void BeginSample(ProfileSample *pSample) override { unsupported("BeginSample"); }
    void EndSample(ProfileSample *pSample) override { unsupported("EndSample"); }
    bool isGameInitializing() override { unsupported("isGameInitializing"); }
    void enumerateFiles(std::vector<CvString>& files, const char* szPattern) override { unsupported("enumerateFiles"); }
    void enumerateModuleFiles(std::vector<CvString>& aszFiles, const CvString& refcstrRootDirectory, const CvString& refcstrModularDirectory, const CvString& refcstrExtension, bool bSearchSubdirectories) override { unsupported("enumerateModuleFiles"); }
    void SaveGame(SaveGameTypes eSaveGame) override { unsupported("SaveGame"); }
    void LoadGame() override { unsupported("LoadGame"); }
    int loadReplays(std::vector<CvReplayInfo*>& listReplays) override { unsupported("loadReplays"); }
    void QuickSave() override { unsupported("QuickSave"); }
    void QuickLoad() override { unsupported("QuickLoad"); }
    void sendPbemTurn(PlayerTypes ePlayer) override { unsupported("sendPbemTurn"); }
    void getPassword(PlayerTypes ePlayer) override { unsupported("getPassword"); }
    bool getGraphicOption(GraphicOptionTypes eGraphicOption) override { unsupported("getGraphicOption"); }
    bool getPlayerOption(PlayerOptionTypes ePlayerOption) override { unsupported("getPlayerOption"); }
    int getMainMenu() override { unsupported("getMainMenu"); }
    bool isFMPMgrHost() override { unsupported("isFMPMgrHost"); }
    bool isFMPMgrPublic() override { unsupported("isFMPMgrPublic"); }
    void handleRetirement(PlayerTypes ePlayer) override { unsupported("handleRetirement"); }
    PlayerTypes getFirstBadConnection() override { unsupported("getFirstBadConnection"); }
    int getConnState(PlayerTypes ePlayer) override { unsupported("getConnState"); }
    bool ChangeINIKeyValue(const char* szGroupKey, const char* szKeyValue, const char* szOut) override { unsupported("ChangeINIKeyValue"); }
    char* md5String(char* szString) override { unsupported("md5String"); }
    const char* getModName(bool bFullPath = true) const override { unsupported("getModName"); }
    bool hasSkippedSaveChecksum() const override { unsupported("hasSkippedSaveChecksum"); }
    void reportStatistics() override { unsupported("reportStatistics"); }
    unsigned init_calls = 0, uninit_calls = 0;
    unsigned alloc_calls = 0, free_calls = 0, realloc_calls = 0, size_calls = 0;
    bool phase_active = false;
private:
    static void* allocate(std::size_t size) { void* p = std::malloc(size ? size : 1); if (!p) std::abort(); return p; }
    [[noreturn]] static void unsupported(const char* name) { std::fprintf(stderr, "unsupported CvDLLUtilityIFaceBase::%s\n", name); throw std::runtime_error(name); }
};
