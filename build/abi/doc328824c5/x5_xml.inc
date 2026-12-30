FXml* CreateFXml(FXmlSchemaCache* pSchemaCache=0) override { return create(pSchemaCache); }
void DestroyFXml(FXml*& xml) override { destroy(xml); }
void DestroyFXmlSchemaCache(FXmlSchemaCache*& cache) override { release_schema(cache); }
FXmlSchemaCache* CreateFXmlSchemaCache() override { return reinterpret_cast<FXmlSchemaCache*>(new Schema{this}); }
bool LoadXml(FXml* xml, const TCHAR* pszXmlFile) override { return op(xml,X5_LOAD,pszXmlFile)>0; }
bool Validate(FXml* xml, TCHAR* pszError=NULL) override { reject("unsupported SDK XML method Validate"); return {}; }
bool LocateNode(FXml* xml, const TCHAR* pszXmlNode) override { return op(xml,X5_LOCATE,pszXmlNode)>0; }
bool LocateFirstSiblingNodeByTagName(FXml* xml, TCHAR* pszTagName) override { return op(xml,X5_FIRST_BY_TAG,pszTagName)>0; }
bool LocateNextSiblingNodeByTagName(FXml* xml, TCHAR* pszTagName) override { return op(xml,X5_NEXT_BY_TAG,pszTagName)>0; }
bool NextSibling(FXml* xml) override { return op(xml,X5_NEXT)>0; }
bool PrevSibling(FXml* xml) override { return op(xml,X5_PREV)>0; }
bool SetToChild(FXml* xml) override { return op(xml,X5_CHILD)>0; }
bool SetToChildByTagName(FXml* xml, const TCHAR* szTagName) override { return op(xml,X5_CHILD_BY_TAG,szTagName)>0; }
bool SetToParent(FXml* xml) override { return op(xml,X5_PARENT)>0; }
bool AddChildNode(FXml* xml, TCHAR* pszNewNode) override { reject("unsupported SDK XML method AddChildNode"); return {}; }
bool AddSiblingNodeBefore(FXml* xml, TCHAR* pszNewNode) override { reject("unsupported SDK XML method AddSiblingNodeBefore"); return {}; }
bool AddSiblingNodeAfter(FXml* xml, TCHAR* pszNewNode) override { reject("unsupported SDK XML method AddSiblingNodeAfter"); return {}; }
bool WriteXml(FXml* xml, TCHAR* pszXmlFile) override { reject("unsupported SDK XML method WriteXml"); return {}; }
bool SetInsertedNodeAttribute(FXml* xml, TCHAR* pszAttributeName, TCHAR* pszAttributeValue) override { reject("unsupported SDK XML method SetInsertedNodeAttribute"); return {}; }
int GetLastNodeTextSize(FXml* xml) override { std::string value; return text(xml,value)?static_cast<int>(value.size()):0; }
bool GetLastNodeText(FXml* xml, TCHAR* pszText) override { return narrow(xml,X5_NODE_TEXT,pszText); }
bool GetLastNodeValue(FXml* xml, std::string& pszText) override { return text(xml,pszText); }
bool GetLastNodeValue(FXml* xml, std::wstring& pszText) override { return text(xml,pszText); }
bool GetLastNodeValue(FXml* xml, char* pszText) override { return narrow(xml,X5_TEXT,pszText); }
bool GetLastNodeValue(FXml* xml, wchar* pszText) override { reject("unsupported SDK XML method GetLastNodeValue"); return {}; }
bool GetLastNodeValue(FXml* xml, bool* pbVal) override { return number(xml,X5_BOOL,pbVal); }
bool GetLastNodeValue(FXml* xml, int* piVal) override { return number(xml,X5_INT,piVal); }
bool GetLastNodeValue(FXml* xml, float* pfVal) override { return number(xml,X5_FLOAT,pfVal); }
bool GetLastNodeValue(FXml* xml, unsigned int* puiVal) override { return number(xml,X5_UINT,puiVal); }
int GetInsertedNodeTextSize(FXml* xml) override { reject("unsupported SDK XML method GetInsertedNodeTextSize"); return {}; }
bool GetInsertedNodeText(FXml* xml, TCHAR* pszText) override { reject("unsupported SDK XML method GetInsertedNodeText"); return {}; }
bool SetInsertedNodeText(FXml* xml, TCHAR* pszText) override { reject("unsupported SDK XML method SetInsertedNodeText"); return {}; }
bool GetLastLocatedNodeType(FXml* xml, TCHAR* pszType) override { return narrow(xml,X5_DATATYPE,pszType); }
bool GetLastInsertedNodeType(FXml* xml, TCHAR* pszType) override { reject("unsupported SDK XML method GetLastInsertedNodeType"); return {}; }
bool IsLastLocatedNodeCommentNode(FXml* xml) override { return op(xml,X5_IS_COMMENT)>0; }
int NumOfElementsByTagName(FXml* xml, TCHAR* pszTagName) override { return op(xml,X5_ELEMENTS_BY_TAG,pszTagName); }
int NumOfChildrenByTagName(FXml* xml, const TCHAR* pszTagName) override { return op(xml,X5_CHILDREN_BY_TAG,pszTagName); }
int GetNumSiblings(FXml* xml) override { return op(xml,X5_SIBLING_COUNT); }
int GetNumChildren(FXml* xml) override { return op(xml,X5_CHILD_COUNT); }
bool GetLastLocatedNodeTagName(FXml* xml, TCHAR* pszTagName) override { reject("unsupported SDK XML method GetLastLocatedNodeTagName"); return {}; }
bool IsAllowXMLCaching() override { return false; }
void MapChildren(FXml* xml) override { op(xml,X5_MAP_CHILDREN); }
