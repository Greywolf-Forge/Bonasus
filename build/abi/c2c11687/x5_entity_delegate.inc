CvDLLEntityIFaceBase* delegate_{};
void removeEntity(CvEntity* a0)  override { return delegate_->removeEntity(a0); }
void addEntity(CvEntity* a0, uint32_t a1)  override { return delegate_->addEntity(a0, a1); }
void setup(CvEntity* a0)  override { return delegate_->setup(a0); }
void setVisible(CvEntity* a0, bool a1)  override { return delegate_->setVisible(a0, a1); }
void createCityEntity(CvCity* a0)  override { return delegate_->createCityEntity(a0); }
void createUnitEntity(CvUnit* a0)  override { return delegate_->createUnitEntity(a0); }
void destroyEntity(CvEntity*& a0, bool a1)  override { return delegate_->destroyEntity(a0, a1); }
void updatePosition(CvEntity* a0)  override { return delegate_->updatePosition(a0); }
void setupFloodPlains(CvRiver* a0)  override { return delegate_->setupFloodPlains(a0); }
bool IsSelected(const CvEntity* a0) const override { return delegate_->IsSelected(a0); }
void PlayAnimation(CvEntity* a0, AnimationTypes a1, float a2, bool a3, int a4, float a5, float a6)  override { return delegate_->PlayAnimation(a0, a1, a2, a3, a4, a5, a6); }
void StopAnimation(CvEntity* a0, AnimationTypes a1)  override { return delegate_->StopAnimation(a0, a1); }
void StopAnimation(CvEntity* a0)  override { return delegate_->StopAnimation(a0); }
void NotifyEntity(CvUnitEntity* a0, MissionTypes a1)  override { return delegate_->NotifyEntity(a0, a1); }
void MoveTo(CvUnitEntity* a0, const CvPlot* a1)  override { return delegate_->MoveTo(a0, a1); }
void QueueMove(CvUnitEntity* a0, const CvPlot* a1)  override { return delegate_->QueueMove(a0, a1); }
void ExecuteMove(CvUnitEntity* a0, float a1, bool a2)  override { return delegate_->ExecuteMove(a0, a1, a2); }
void SetPosition(CvUnitEntity* a0, const CvPlot* a1)  override { return delegate_->SetPosition(a0, a1); }
void AddMission(const CvMissionDefinition* a0)  override { return delegate_->AddMission(a0); }
void RemoveUnitFromBattle(CvUnit* a0)  override { return delegate_->RemoveUnitFromBattle(a0); }
void showPromotionGlow(CvUnitEntity* a0, bool a1)  override { return delegate_->showPromotionGlow(a0, a1); }
void updateEnemyGlow(CvUnitEntity* a0)  override { return delegate_->updateEnemyGlow(a0); }
void updatePromotionLayers(CvUnitEntity* a0)  override { return delegate_->updatePromotionLayers(a0); }
void updateGraphicEra(CvUnitEntity* a0, EraTypes a1)  override { return delegate_->updateGraphicEra(a0, a1); }
void SetSiegeTower(CvUnitEntity* a0, bool a1)  override { return delegate_->SetSiegeTower(a0, a1); }
bool GetSiegeTower(CvUnitEntity* a0)  override { return delegate_->GetSiegeTower(a0); }
